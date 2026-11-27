package gui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type updateCheckResult struct {
	Current     string `json:"current"`
	Latest      string `json:"latest"`
	Available   bool   `json:"available"`
	URL         string `json:"url,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
	Name        string `json:"name,omitempty"`
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/ct-jyjntc/ClashNode/releases/latest", nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ClashNode/"+s.version)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Errorf("检查更新失败: %w", err))
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		writeError(w, http.StatusBadGateway, fmt.Errorf("检查更新失败: HTTP %d", res.StatusCode))
		return
	}
	var release struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
		Draft       bool   `json:"draft"`
		Prerelease  bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(res.Body).Decode(&release); err != nil {
		writeError(w, http.StatusBadGateway, fmt.Errorf("解析更新信息失败: %w", err))
		return
	}
	latest := strings.TrimPrefix(strings.TrimSpace(release.TagName), "v")
	if latest == "" || release.Draft || release.Prerelease {
		writeError(w, http.StatusBadGateway, errors.New("没有可用的正式版本"))
		return
	}
	writeJSON(w, updateCheckResult{
		Current:     s.version,
		Latest:      latest,
		Available:   compareVersions(latest, s.version) > 0,
		URL:         release.HTMLURL,
		PublishedAt: release.PublishedAt,
		Name:        release.Name,
	})
}

func compareVersions(left, right string) int {
	parse := func(value string) []int {
		value = strings.TrimPrefix(strings.TrimSpace(value), "v")
		base := strings.SplitN(value, "-", 2)[0]
		parts := strings.Split(base, ".")
		out := make([]int, len(parts))
		for index, part := range parts {
			number, _ := strconv.Atoi(part)
			out[index] = number
		}
		return out
	}
	a := parse(left)
	b := parse(right)
	length := len(a)
	if len(b) > length {
		length = len(b)
	}
	for index := 0; index < length; index++ {
		var av, bv int
		if index < len(a) {
			av = a[index]
		}
		if index < len(b) {
			bv = b[index]
		}
		if av > bv {
			return 1
		}
		if av < bv {
			return -1
		}
	}
	return 0
}
