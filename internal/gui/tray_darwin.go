//go:build darwin

package gui

/*
#include <stdlib.h>

void clashnode_tray_create(void);
void clashnode_tray_destroy(void);
void clashnode_tray_set_image(const unsigned char *bytes, int length);
void clashnode_tray_set_title(int tag, const char *title);
void clashnode_tray_set_checked(int tag, int checked);
void clashnode_tray_set_enabled(int tag, int enabled);
void clashnode_tray_set_tooltip(const char *tooltip);
void clashnode_tray_set_groups(const unsigned char *bytes, int length);
*/
import "C"

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ct-jyjntc/clashnode/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	trayActionShow = iota + 1
	trayActionCore
	trayActionSpeed
	trayActionModeRule
	trayActionModeGlobal
	trayActionModeDirect
	trayActionTun
	trayActionProxy
	trayActionAutostart
	trayActionCopyEnv
	trayActionQuit
	trayActionDynamic = 1000
)

var (
	nativeTrayDesktop    *desktop
	nativeTrayImageKey   string
	nativeTrayMenuKey    string
	nativeTrayGroupsMu   sync.Mutex
	nativeTrayUpdateMu   sync.Mutex
	nativeTrayGroupKey   string
	nativeTraySelections = map[int]traySelection{}
	nativeTrayNextTag    = trayActionDynamic
	nativeTrayGroupAt    time.Time
	nativeTrayFetching   atomic.Bool
)

type traySelection struct {
	Group string
	Name  string
}

type trayGroupPayload struct {
	Name    string   `json:"name"`
	Members []string `json:"members"`
	Tags    []int    `json:"tags"`
	Now     string   `json:"now"`
}

//export clashnode_tray_action
func clashnode_tray_action(action C.int) {
	if nativeTrayDesktop != nil {
		nativeTrayDesktop.handleNativeTrayAction(int(action))
	}
}

//export clashnode_tray_ready
func clashnode_tray_ready() {
	if nativeTrayDesktop != nil {
		nativeTrayDesktop.updatePlatformTray(nativeTrayDesktop.core.State(), nativeTrayDesktop.settings.Get())
	}
}

func (d *desktop) setupPlatformTray(_ []byte) {
	nativeTrayDesktop = d
	nativeTrayImageKey = ""
	nativeTrayMenuKey = ""
	nativeTrayGroupKey = ""
	nativeTraySelections = map[int]traySelection{}
	nativeTrayNextTag = trayActionDynamic
	C.clashnode_tray_create()
}

func (d *desktop) updatePlatformTray(state model.CoreState, settings model.Settings) {
	nativeTrayUpdateMu.Lock()
	defer nativeTrayUpdateMu.Unlock()
	label := "启动"
	switch state.Status {
	case model.CoreRunning:
		label = "停止"
	case model.CoreStarting:
		label = "正在启动…"
	case model.CoreStopping:
		label = "正在停止…"
	}
	busy := state.Status == model.CoreStarting || state.Status == model.CoreStopping
	menuKey := fmt.Sprintf("%s|%t|%t|%t|%s|%t",
		label,
		settings.ShowTrayTitle,
		settings.SystemProxy,
		settings.Tun,
		settings.Mode,
		settings.StartOnLaunch,
	)
	if menuKey != nativeTrayMenuKey {
		nativeTrayMenuKey = menuKey
		setNativeTrayTitle(trayActionCore, label)
		setNativeTrayTitle(trayActionShow, "显示")
		setNativeTrayTitle(trayActionSpeed, "网速统计")
		setNativeTrayTitle(trayActionModeRule, "规则")
		setNativeTrayTitle(trayActionModeGlobal, "全局")
		setNativeTrayTitle(trayActionModeDirect, "直连")
		setNativeTrayTitle(trayActionTun, "TUN")
		setNativeTrayTitle(trayActionProxy, "系统代理")
		setNativeTrayTitle(trayActionAutostart, "开机启动")
		setNativeTrayTitle(trayActionCopyEnv, "复制环境变量")
		setNativeTrayTitle(trayActionQuit, "退出")
		setNativeTrayEnabled(trayActionCore, !busy)
		setNativeTrayEnabled(trayActionTun, !busy)
		setNativeTrayEnabled(trayActionProxy, !busy)
		setNativeTrayChecked(trayActionSpeed, settings.ShowTrayTitle)
		setNativeTrayChecked(trayActionProxy, settings.SystemProxy)
		setNativeTrayChecked(trayActionTun, settings.Tun)
		setNativeTrayChecked(trayActionAutostart, settings.StartOnLaunch)
		setNativeTrayChecked(trayActionModeRule, settings.Mode == model.ModeRule)
		setNativeTrayChecked(trayActionModeGlobal, settings.Mode == model.ModeGlobal)
		setNativeTrayChecked(trayActionModeDirect, settings.Mode == model.ModeDirect)
	}

	traffic := d.core.Traffic()
	upText, downText := traySpeedLines(traffic.Up, traffic.Down)
	key := fmt.Sprintf("%t|%t|%t|%s|%s|%d",
		state.Status == model.CoreRunning,
		state.Tun,
		settings.ShowTrayTitle,
		upText,
		downText,
		state.MixedPort,
	)
	if key != nativeTrayImageKey {
		nativeTrayImageKey = key
		imageBytes := renderTrayImage(
			state.Status == model.CoreRunning,
			state.Tun,
			settings.ShowTrayTitle,
			upText,
			downText,
		)
		if len(imageBytes) > 0 {
			C.clashnode_tray_set_image((*C.uchar)(unsafe.Pointer(&imageBytes[0])), C.int(len(imageBytes)))
		}
		if state.Status == model.CoreRunning {
			setNativeTrayTooltip(fmt.Sprintf("ClashNode\n↑ %s\n↓ %s\n:%d", upText, downText, state.MixedPort))
		} else {
			setNativeTrayTooltip("ClashNode · " + label)
		}
	}
	d.refreshNativeTrayGroups(state.Status == model.CoreRunning, false)
}

func (d *desktop) handleNativeTrayAction(action int) {
	if action >= trayActionDynamic {
		selection, ok := nativeTraySelection(action)
		if ok {
			go d.selectNativeTrayProxy(selection.Group, selection.Name)
		}
		return
	}
	switch action {
	case trayActionShow:
		application.InvokeSync(d.showMain)
	case trayActionCore:
		d.trayToggleCore()
	case trayActionSpeed:
		d.trayToggleSpeedTitle()
		d.updatePlatformTray(d.core.State(), d.settings.Get())
	case trayActionModeRule:
		go d.applyTrayMode(model.ModeRule)
	case trayActionModeGlobal:
		go d.applyTrayMode(model.ModeGlobal)
	case trayActionModeDirect:
		go d.applyTrayMode(model.ModeDirect)
	case trayActionTun:
		go func() {
			d.trayToggleTun()
			d.updatePlatformTray(d.core.State(), d.settings.Get())
		}()
	case trayActionProxy:
		go func() {
			d.trayToggleSystemProxy()
			d.updatePlatformTray(d.core.State(), d.settings.Get())
		}()
	case trayActionAutostart:
		go func() {
			d.trayToggleAutostart()
			d.updatePlatformTray(d.core.State(), d.settings.Get())
		}()
	case trayActionCopyEnv:
		d.copyProxyEnvironment()
	case trayActionQuit:
		d.trayQuit()
	}
}

func (d *desktop) shutdownPlatformTray() {
	C.clashnode_tray_destroy()
	nativeTrayDesktop = nil
	nativeTrayImageKey = ""
	nativeTrayMenuKey = ""
	nativeTrayGroupsMu.Lock()
	nativeTrayGroupKey = ""
	nativeTraySelections = map[int]traySelection{}
	nativeTrayNextTag = trayActionDynamic
	nativeTrayGroupAt = time.Time{}
	nativeTrayGroupsMu.Unlock()
}

func (d *desktop) applyTrayMode(mode model.ProxyMode) {
	d.traySetMode(mode)
	d.updatePlatformTray(d.core.State(), d.settings.Get())
}

func nativeTraySelection(tag int) (traySelection, bool) {
	nativeTrayGroupsMu.Lock()
	defer nativeTrayGroupsMu.Unlock()
	selection, ok := nativeTraySelections[tag]
	return selection, ok
}

func (d *desktop) selectNativeTrayProxy(group, name string) {
	client, err := d.core.Client()
	if err != nil {
		d.core.AppendLog("warning", "[tray] "+err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := client.SelectProxy(ctx, group, name); err != nil {
		d.core.AppendLog("warning", "[tray] 切换节点失败: "+err.Error())
		return
	}
	if profiles := d.profiles.Get(); profiles.CurrentID != "" {
		if err := d.profiles.SetSelectedProxy(profiles.CurrentID, group, name); err != nil {
			d.core.AppendLog("warning", "[tray] 保存节点选择失败: "+err.Error())
		}
	}
	d.refreshNativeTrayGroups(true, true)
}

func (d *desktop) refreshNativeTrayGroups(running, force bool) {
	if !running {
		nativeTrayGroupsMu.Lock()
		if nativeTrayGroupKey != "" {
			nativeTrayGroupKey = ""
			nativeTraySelections = map[int]traySelection{}
			empty := []byte("[]")
			C.clashnode_tray_set_groups((*C.uchar)(unsafe.Pointer(&empty[0])), C.int(len(empty)))
		}
		nativeTrayGroupAt = time.Time{}
		nativeTrayGroupsMu.Unlock()
		return
	}
	if !force {
		nativeTrayGroupsMu.Lock()
		recent := time.Since(nativeTrayGroupAt) < 3*time.Second
		nativeTrayGroupsMu.Unlock()
		if recent {
			return
		}
	}
	if !nativeTrayFetching.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer nativeTrayFetching.Store(false)
		d.loadNativeTrayGroups()
	}()
}

func (d *desktop) loadNativeTrayGroups() {
	client, err := d.core.Client()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	raw, err := client.Proxies(ctx)
	if err != nil {
		return
	}
	var response struct {
		Proxies map[string]struct {
			Type   string   `json:"type"`
			Now    string   `json:"now"`
			All    []string `json:"all"`
			Hidden bool     `json:"hidden"`
		} `json:"proxies"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return
	}
	names := make([]string, 0, len(response.Proxies))
	for name, proxy := range response.Proxies {
		if name == "GLOBAL" || proxy.Hidden || len(proxy.All) == 0 {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > 12 {
		names = names[:12]
	}
	nativeTrayGroupsMu.Lock()
	tag := nativeTrayNextTag
	nativeTrayNextTag += 1000
	nativeTrayGroupsMu.Unlock()
	groups := make([]trayGroupPayload, 0, len(names))
	selections := make(map[int]traySelection)
	for _, name := range names {
		proxy := response.Proxies[name]
		members := proxy.All
		if len(members) > 40 {
			members = members[:40]
		}
		tags := make([]int, 0, len(members))
		for _, member := range members {
			tags = append(tags, tag)
			selections[tag] = traySelection{Group: name, Name: member}
			tag++
		}
		groups = append(groups, trayGroupPayload{
			Name:    name,
			Members: members,
			Tags:    tags,
			Now:     proxy.Now,
		})
	}
	encoded, err := json.Marshal(groups)
	if err != nil {
		return
	}
	key := string(encoded)
	nativeTrayGroupsMu.Lock()
	defer nativeTrayGroupsMu.Unlock()
	nativeTrayGroupAt = time.Now()
	if key == nativeTrayGroupKey {
		return
	}
	nativeTrayGroupKey = key
	nativeTraySelections = selections
	C.clashnode_tray_set_groups((*C.uchar)(unsafe.Pointer(&encoded[0])), C.int(len(encoded)))
}

func setNativeTrayTitle(tag int, value string) {
	cValue := C.CString(value)
	defer C.free(unsafe.Pointer(cValue))
	C.clashnode_tray_set_title(C.int(tag), cValue)
}

func setNativeTrayChecked(tag int, checked bool) {
	value := 0
	if checked {
		value = 1
	}
	C.clashnode_tray_set_checked(C.int(tag), C.int(value))
}

func setNativeTrayEnabled(tag int, enabled bool) {
	value := 0
	if enabled {
		value = 1
	}
	C.clashnode_tray_set_enabled(C.int(tag), C.int(value))
}

func setNativeTrayTooltip(value string) {
	cValue := C.CString(value)
	defer C.free(unsafe.Pointer(cValue))
	C.clashnode_tray_set_tooltip(cValue)
}

const (
	trayScale       = 2
	trayHeight      = 22 * trayScale
	trayPadX        = 2 * trayScale
	trayCircleR     = 5 * trayScale
	trayGap         = 4 * trayScale
	trayFontScale   = 2
	trayGlyphWidth  = 5
	trayGlyphHeight = 7
	trayGlyphGap    = 1
	trayRightPad    = 3 * trayScale
)

var trayFont = map[rune][]string{
	'0': {" ### ", "#   #", "#  ##", "# # #", "##  #", "#   #", " ### "},
	'1': {"  #  ", " ##  ", "  #  ", "  #  ", "  #  ", "  #  ", "#####"},
	'2': {" ### ", "#   #", "    #", "  ## ", " #   ", "#    ", "#####"},
	'3': {" ### ", "#   #", "    #", "  ## ", "    #", "#   #", " ### "},
	'4': {"   # ", "  ## ", " # # ", "#  # ", "#####", "   # ", "   # "},
	'5': {"#####", "#    ", "#### ", "    #", "    #", "#   #", " ### "},
	'6': {"  ## ", " #   ", "#    ", "#### ", "#   #", "#   #", " ### "},
	'7': {"#####", "    #", "   # ", "  #  ", " #   ", " #   ", " #   "},
	'8': {" ### ", "#   #", "#   #", " ### ", "#   #", "#   #", " ### "},
	'9': {" ### ", "#   #", "#   #", " ####", "    #", "   # ", " ##  "},
	'B': {"#### ", "#   #", "#   #", "#### ", "#   #", "#   #", "#### "},
	'K': {"#   #", "#  # ", "# #  ", "##   ", "# #  ", "#  # ", "#   #"},
	'M': {"#   #", "## ##", "# # #", "#   #", "#   #", "#   #", "#   #"},
	'G': {" ### ", "#   #", "#    ", "# ###", "#   #", "#   #", " ####"},
	'T': {"#####", "  #  ", "  #  ", "  #  ", "  #  ", "  #  ", "  #  "},
	's': {"     ", "     ", " ### ", "#    ", " ### ", "    #", " ####"},
	'/': {"    #", "   # ", "  #  ", "  #  ", " #   ", "#    ", "#    "},
	' ': {"     ", "     ", "     ", "     ", "     ", "     ", "     "},
	'.': {"     ", "     ", "     ", "     ", "     ", "  #  ", "  #  "},
}

func traySpeedLines(up, down int64) (string, string) {
	return shortTraffic(up) + "/s", shortTraffic(down) + "/s"
}

func shortTraffic(value int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	size := math.Max(0, float64(value))
	unit := 0
	for size >= 1024 && unit < len(units)-1 {
		size /= 1024
		unit++
	}
	return fmt.Sprintf("%d %s", int64(math.Round(size)), units[unit])
}

func measureTrayText(text string, scale int) int {
	if len(text) == 0 {
		return 0
	}
	return len(text)*trayGlyphWidth*scale + (len(text)-1)*trayGlyphGap*scale
}

func renderTrayImage(running, tun, showSpeed bool, upText, downText string) []byte {
	width := trayPadX*2 + trayCircleR*2
	if showSpeed {
		width = trayPadX + trayCircleR*2 + trayGap + measureTrayText(strings.Repeat("0", len("1023 GB/s")), trayFontScale) + trayRightPad
	}
	img := image.NewRGBA(image.Rect(0, 0, width, trayHeight))
	centerX := trayPadX + trayCircleR
	centerY := trayHeight / 2
	radius := float64(trayCircleR)
	if running {
		radius += float64(trayScale) / 2
	}
	switch {
	case !running:
		fillTrayCircle(img, centerX, centerY, radius, radius-2.2*float64(trayScale))
	case tun:
		fillTrayCircle(img, centerX, centerY, radius-1.5*float64(trayScale), 0)
		fillTrayCircle(img, centerX, centerY, radius+0.5*float64(trayScale), radius-0.2*float64(trayScale))
	default:
		fillTrayCircle(img, centerX, centerY, radius, 0)
	}
	if showSpeed {
		lineHeight := trayGlyphHeight * trayFontScale
		blockHeight := lineHeight*2 + 2*trayScale
		textTop := (trayHeight - blockHeight) / 2
		slotLeft := centerX + trayCircleR + trayGap
		slotRight := slotLeft + measureTrayText(strings.Repeat("0", len("1023 GB/s")), trayFontScale)
		drawTrayText(img, slotRight-measureTrayText(upText, trayFontScale), textTop, upText, trayFontScale)
		drawTrayText(img, slotRight-measureTrayText(downText, trayFontScale), textTop+lineHeight+2*trayScale, downText, trayFontScale)
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		return nil
	}
	return buffer.Bytes()
}

func fillTrayCircle(img *image.RGBA, centerX, centerY int, radius, innerRadius float64) {
	radiusSquared := radius * radius
	innerSquared := innerRadius * innerRadius
	bound := int(math.Ceil(radius)) + 1
	for y := centerY - bound; y <= centerY+bound; y++ {
		for x := centerX - bound; x <= centerX+bound; x++ {
			dx := float64(x) + 0.5 - float64(centerX)
			dy := float64(y) + 0.5 - float64(centerY)
			distance := dx*dx + dy*dy
			if distance > radiusSquared {
				continue
			}
			if innerRadius > 0 && distance < innerSquared {
				continue
			}
			img.SetRGBA(x, y, color.RGBA{A: 255})
		}
	}
}

func drawTrayText(img *image.RGBA, x, y int, text string, scale int) {
	step := (trayGlyphWidth + trayGlyphGap) * scale
	for _, char := range text {
		drawTrayGlyph(img, x, y, char, scale)
		x += step
	}
}

func drawTrayGlyph(img *image.RGBA, x, y int, char rune, scale int) {
	glyph, ok := trayFont[char]
	if !ok {
		glyph = trayFont[' ']
	}
	for row, pixels := range glyph {
		for column, pixel := range pixels {
			if pixel != '#' {
				continue
			}
			for offsetY := 0; offsetY < scale; offsetY++ {
				for offsetX := 0; offsetX < scale; offsetX++ {
					img.SetRGBA(x+column*scale+offsetX, y+row*scale+offsetY, color.RGBA{A: 255})
				}
			}
		}
	}
}
