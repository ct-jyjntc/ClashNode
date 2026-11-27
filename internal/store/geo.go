package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ct-jyjntc/clashnode/internal/model"
)

var geoFiles = []string{"geoip.metadb", "GeoIP.dat", "GeoSite.dat", "ASN.mmdb", "country.mmdb"}
var criticalGeoFiles = []string{"geoip.metadb", "GeoSite.dat", "country.mmdb"}

var geoMinimum = map[string]int64{
	"geoip.metadb": 100_000,
	"GeoIP.dat":    100_000,
	"GeoSite.dat":  100_000,
	"ASN.mmdb":     1_000_000,
	"country.mmdb": 1_000_000,
}

var geoDownloads = map[string][]string{
	"geoip.metadb": {
		"https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/geoip.metadb",
		"https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb",
	},
	"GeoIP.dat": {
		"https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/geoip.dat",
		"https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.dat",
	},
	"GeoSite.dat": {
		"https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/geosite.dat",
		"https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geosite.dat",
	},
	"ASN.mmdb": {
		"https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/GeoLite2-ASN.mmdb",
		"https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/GeoLite2-ASN.mmdb",
	},
	"country.mmdb": {
		"https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/country.mmdb",
		"https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/country.mmdb",
	},
}

func ListGeo(paths Paths) []model.GeoFile {
	out := make([]model.GeoFile, 0, len(geoFiles))
	for _, name := range geoFiles {
		path := filepath.Join(paths.Home, name)
		item := model.GeoFile{Name: name, Path: path}
		if info, err := os.Stat(path); err == nil {
			item.Exists = true
			item.Size = info.Size()
			item.Mtime = info.ModTime().UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	return out
}

// CriticalGeoMissing reports the data files mihomo normally needs before it
// can validate a configuration containing GEOIP or GEOSITE rules.
func CriticalGeoMissing(paths Paths) []string {
	missing := make([]string, 0, len(criticalGeoFiles))
	for _, name := range criticalGeoFiles {
		info, err := os.Stat(filepath.Join(paths.Home, name))
		if err != nil || info.Size() < geoMinimum[name] {
			missing = append(missing, name)
		}
	}
	return missing
}

// EnsureCriticalGeo downloads missing rule data in parallel. A failed
// download is reported to the caller but does not remove an existing file.
func EnsureCriticalGeo(ctx context.Context, paths Paths) error {
	missing := CriticalGeoMissing(paths)
	if len(missing) == 0 {
		return nil
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	for _, name := range missing {
		name := name
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := DownloadGeo(ctx, paths, name); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

func DownloadGeo(ctx context.Context, paths Paths, name string) (model.GeoFile, error) {
	urls, ok := geoDownloads[name]
	if !ok {
		return model.GeoFile{}, fmt.Errorf("未知资源: %s", name)
	}
	dest := filepath.Join(paths.Home, name)
	var lastErr error
	client := &http.Client{Timeout: 2 * time.Minute}
	for _, downloadURL := range urls {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
		if err != nil {
			lastErr = err
			continue
		}
		request.Header.Set("User-Agent", "ClashNode/0.2")
		response, err := client.Do(request)
		if err != nil {
			lastErr = err
			continue
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			lastErr = fmt.Errorf("HTTP %d", response.StatusCode)
			_ = response.Body.Close()
			continue
		}
		tmp := dest + ".download"
		file, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			_ = response.Body.Close()
			lastErr = err
			continue
		}
		_, copyErr := io.Copy(file, response.Body)
		closeErr := file.Close()
		_ = response.Body.Close()
		if copyErr != nil {
			_ = os.Remove(tmp)
			lastErr = copyErr
			continue
		}
		if closeErr != nil {
			lastErr = closeErr
			continue
		}
		info, err := os.Stat(tmp)
		if err != nil || info.Size() < geoMinimum[name] {
			_ = os.Remove(tmp)
			lastErr = errors.New("下载文件不完整")
			continue
		}
		if err := os.Rename(tmp, dest); err != nil {
			_ = os.Remove(tmp)
			lastErr = err
			continue
		}
		for _, item := range ListGeo(paths) {
			if item.Name == name {
				return item, nil
			}
		}
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用下载地址")
	}
	return model.GeoFile{}, fmt.Errorf("%s 下载失败: %w", name, lastErr)
}

func DownloadAllGeo(ctx context.Context, paths Paths) []model.GeoFile {
	for _, name := range geoFiles {
		if ctx.Err() != nil {
			break
		}
		_, _ = DownloadGeo(ctx, paths, name)
	}
	return ListGeo(paths)
}
