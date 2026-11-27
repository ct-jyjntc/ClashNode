//go:build windows

package system

import (
	"encoding/base64"
	"fmt"
	"os/exec"
	"strings"
	"unicode/utf16"
)

func EnableProxy(port int, bypass []string) error {
	bypass = safeBypass(bypass)
	script := fmt.Sprintf(`
$path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings'
Set-ItemProperty -Path $path -Name ProxyEnable -Type DWord -Value 1
Set-ItemProperty -Path $path -Name ProxyServer -Value '127.0.0.1:%d'
Set-ItemProperty -Path $path -Name ProxyOverride -Value '%s'
`, port, strings.ReplaceAll(strings.Join(bypass, ";"), "'", "''"))
	if err := runPowerShell(script); err != nil {
		return err
	}
	_ = exec.Command("netsh", "winhttp", "set", "proxy", fmt.Sprintf("proxy-server=127.0.0.1:%d", port)).Run()
	return nil
}

func DisableProxy() error {
	script := `
$path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings'
Set-ItemProperty -Path $path -Name ProxyEnable -Type DWord -Value 0
`
	_ = runPowerShell(script)
	_ = exec.Command("netsh", "winhttp", "reset", "proxy").Run()
	return nil
}

func TunAuthorized(string) bool {
	return false
}

func AuthorizeTun(string) error {
	return fmt.Errorf("Windows TUN 服务尚未完成迁移")
}

func runPowerShell(script string) error {
	encoded := utf16.Encode([]rune(script))
	raw := make([]byte, len(encoded)*2)
	for i, r := range encoded {
		raw[i*2] = byte(r)
		raw[i*2+1] = byte(r >> 8)
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", base64.StdEncoding.EncodeToString(raw))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("系统代理失败: %s", strings.TrimSpace(string(output)))
	}
	return nil
}
