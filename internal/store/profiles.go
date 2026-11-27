package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ct-jyjntc/clashnode/internal/model"
	"gopkg.in/yaml.v3"
)

const maxSubscriptionBytes = 24 << 20

var emptyShellPattern = regexp.MustCompile(`(?i)proxies:\s*\[\s*\]`)
var proxyTypePattern = regexp.MustCompile(`(?i)type:\s*(ss|ssr|vmess|vless|trojan|hysteria|anytls|tuic|wireguard|http|socks)`)
var platformSuffixPattern = regexp.MustCompile(`(?i)Platform/`)

type ProfilesStore struct {
	mu    sync.Mutex
	paths Paths
	state model.ProfilesState
}

type profileOverridesDocument struct {
	PrependRules   []string                  `yaml:"prepend-rules"`
	AppendRules    []string                  `yaml:"append-rules"`
	Proxies        []map[string]any          `yaml:"proxies"`
	ProxyGroups    []map[string]any          `yaml:"proxy-groups"`
	ProxyProviders map[string]map[string]any `yaml:"proxy-providers"`
}

func NewProfilesStore(paths Paths) (*ProfilesStore, error) {
	state := model.ProfilesState{ProfilesVersion: 1, Items: []model.Profile{}}
	if err := ReadJSON(paths.ProfilesJSON, &state); err != nil && !errors.Is(err, os.ErrNotExist) {
		state = model.ProfilesState{ProfilesVersion: 1, Items: []model.Profile{}}
	}
	if state.Items == nil {
		state.Items = []model.Profile{}
	}
	state.ProfilesVersion = 1
	return &ProfilesStore{paths: paths, state: state}, nil
}

func (s *ProfilesStore) Get() model.ProfilesState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneProfiles(s.state)
}

func (s *ProfilesStore) Reload() error {
	state := model.ProfilesState{ProfilesVersion: 1, Items: []model.Profile{}}
	if err := ReadJSON(s.paths.ProfilesJSON, &state); err != nil {
		return err
	}
	if state.Items == nil {
		state.Items = []model.Profile{}
	}
	state.ProfilesVersion = 1
	s.mu.Lock()
	s.state = state
	s.mu.Unlock()
	return nil
}

func (s *ProfilesStore) AddURL(ctx context.Context, rawURL, name, userAgent string) (model.Profile, error) {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return model.Profile{}, errors.New("订阅地址无效")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return model.Profile{}, errors.New("订阅地址只支持 HTTP 或 HTTPS")
	}
	sub, err := downloadSubscription(ctx, rawURL, userAgent)
	if err != nil {
		return model.Profile{}, err
	}
	id := newID()
	if err := WriteFileAtomic(s.paths.ProfileYAML(id), []byte(sub.text), 0o600); err != nil {
		return model.Profile{}, err
	}
	display := strings.TrimSpace(name)
	if display == "" {
		display = sub.label
	}
	if display == "" {
		display = parsed.Hostname()
	}
	now := time.Now().UTC().Format(time.RFC3339)
	profile := model.Profile{
		ID:               id,
		Name:             display,
		Type:             "url",
		URL:              rawURL,
		AutoUpdate:       true,
		LastUpdated:      now,
		CreatedAt:        now,
		SubscriptionInfo: sub.subscriptionInfo,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Items = append([]model.Profile{profile}, s.state.Items...)
	s.state.CurrentID = id
	if err := s.saveLocked(); err != nil {
		return model.Profile{}, err
	}
	return profile, nil
}

func (s *ProfilesStore) AddFile(filePath, name string) (model.Profile, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return model.Profile{}, err
	}
	if !info.Mode().IsRegular() {
		return model.Profile{}, errors.New("不是普通文件")
	}
	if info.Size() > maxSubscriptionBytes {
		return model.Profile{}, errors.New("配置文件超过 24 MB")
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return model.Profile{}, err
	}
	text := string(data)
	if err := validateConfig(text); err != nil {
		return model.Profile{}, err
	}
	id := newID()
	if err := WriteFileAtomic(s.paths.ProfileYAML(id), data, 0o600); err != nil {
		return model.Profile{}, err
	}
	display := strings.TrimSpace(name)
	if display == "" {
		display = strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	}
	now := time.Now().UTC().Format(time.RFC3339)
	profile := model.Profile{
		ID:          id,
		Name:        display,
		Type:        "file",
		FilePath:    filePath,
		AutoUpdate:  false,
		LastUpdated: now,
		CreatedAt:   now,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Items = append([]model.Profile{profile}, s.state.Items...)
	s.state.CurrentID = id
	if err := s.saveLocked(); err != nil {
		return model.Profile{}, err
	}
	return profile, nil
}

func (s *ProfilesStore) AddContent(content, name string) (model.Profile, error) {
	if strings.TrimSpace(content) == "" {
		return model.Profile{}, errors.New("配置内容为空")
	}
	if len(content) > maxSubscriptionBytes {
		return model.Profile{}, errors.New("配置内容超过 24 MB")
	}
	content = maybeDecodeSubscription(content)
	if err := validateConfig(content); err != nil {
		return model.Profile{}, err
	}
	display := strings.TrimSpace(name)
	if display == "" {
		display = "剪贴板配置"
	}
	id := newID()
	if err := WriteFileAtomic(s.paths.ProfileYAML(id), []byte(content), 0o600); err != nil {
		return model.Profile{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	profile := model.Profile{
		ID:          id,
		Name:        display,
		Type:        "file",
		AutoUpdate:  false,
		LastUpdated: now,
		CreatedAt:   now,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Items = append([]model.Profile{profile}, s.state.Items...)
	s.state.CurrentID = id
	if err := s.saveLocked(); err != nil {
		return model.Profile{}, err
	}
	return profile, nil
}

func (s *ProfilesStore) Duplicate(id string) (model.Profile, error) {
	if !validProfileID(id) {
		return model.Profile{}, errors.New("订阅 ID 无效")
	}
	content, err := s.Content(id)
	if err != nil {
		return model.Profile{}, err
	}
	s.mu.Lock()
	var source model.Profile
	found := false
	for _, item := range s.state.Items {
		if item.ID == id {
			source = item
			found = true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		return model.Profile{}, errors.New("订阅不存在")
	}
	newProfileID := newID()
	if err := WriteFileAtomic(s.paths.ProfileYAML(newProfileID), []byte(content), 0o600); err != nil {
		return model.Profile{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	duplicate := source
	duplicate.ID = newProfileID
	duplicate.Name = strings.TrimSpace(source.Name + " 副本")
	duplicate.CreatedAt = now
	duplicate.LastUpdated = now
	duplicate.Error = ""
	duplicate.FilePath = ""
	duplicate.SelectedMap = cloneProfileMap(source.SelectedMap)
	s.mu.Lock()
	defer s.mu.Unlock()
	insertAt := len(s.state.Items)
	for index := range s.state.Items {
		if s.state.Items[index].ID == id {
			insertAt = index + 1
			break
		}
	}
	s.state.Items = append(s.state.Items, model.Profile{})
	copy(s.state.Items[insertAt+1:], s.state.Items[insertAt:])
	s.state.Items[insertAt] = duplicate
	if err := s.saveLocked(); err != nil {
		return model.Profile{}, err
	}
	return duplicate, nil
}

func (s *ProfilesStore) Reorder(ids []string) (model.ProfilesState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(ids) != len(s.state.Items) {
		return model.ProfilesState{}, errors.New("订阅排序列表不完整")
	}
	items := make(map[string]model.Profile, len(s.state.Items))
	for _, item := range s.state.Items {
		items[item.ID] = item
	}
	next := make([]model.Profile, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		item, ok := items[id]
		if !ok || seen[id] {
			return model.ProfilesState{}, errors.New("订阅排序列表无效")
		}
		seen[id] = true
		next = append(next, item)
	}
	s.state.Items = next
	if err := s.saveLocked(); err != nil {
		return model.ProfilesState{}, err
	}
	return cloneProfiles(s.state), nil
}

func cloneProfileMap(source map[string]string) map[string]string {
	if len(source) == 0 {
		return nil
	}
	out := make(map[string]string, len(source))
	for key, value := range source {
		out[key] = value
	}
	return out
}

func (s *ProfilesStore) Update(ctx context.Context, id, userAgent string) (model.Profile, error) {
	if !validProfileID(id) {
		return model.Profile{}, errors.New("订阅 ID 无效")
	}
	s.mu.Lock()
	var profile model.Profile
	found := false
	for _, item := range s.state.Items {
		if item.ID == id {
			profile = item
			found = true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		return model.Profile{}, errors.New("订阅不存在")
	}
	if profile.Type != "url" || profile.URL == "" {
		return model.Profile{}, errors.New("只有 URL 订阅可以更新")
	}
	sub, err := downloadSubscription(ctx, profile.URL, userAgent)
	if err != nil {
		s.mu.Lock()
		for i := range s.state.Items {
			if s.state.Items[i].ID == id {
				s.state.Items[i].Error = err.Error()
				break
			}
		}
		_ = s.saveLocked()
		s.mu.Unlock()
		return model.Profile{}, err
	}
	if err := WriteFileAtomic(s.paths.ProfileYAML(id), []byte(sub.text), 0o600); err != nil {
		return model.Profile{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Items {
		if s.state.Items[i].ID != id {
			continue
		}
		item := &s.state.Items[i]
		item.LastUpdated = now
		item.Error = ""
		item.SubscriptionInfo = sub.subscriptionInfo
		profile = *item
		break
	}
	if err := s.saveLocked(); err != nil {
		return model.Profile{}, err
	}
	return profile, nil
}

func (s *ProfilesStore) Delete(id string) (model.ProfilesState, error) {
	if !validProfileID(id) {
		return model.ProfilesState{}, errors.New("订阅 ID 无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]model.Profile, 0, len(s.state.Items))
	for _, item := range s.state.Items {
		if item.ID != id {
			items = append(items, item)
		}
	}
	s.state.Items = items
	if s.state.CurrentID == id {
		s.state.CurrentID = ""
		if len(items) > 0 {
			s.state.CurrentID = items[0].ID
		}
	}
	if err := s.saveLocked(); err != nil {
		return model.ProfilesState{}, err
	}
	_ = os.Remove(s.paths.ProfileYAML(id))
	return cloneProfiles(s.state), nil
}

func (s *ProfilesStore) SetCurrent(id string) (model.ProfilesState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != "" {
		found := false
		for _, item := range s.state.Items {
			if item.ID == id {
				found = true
				break
			}
		}
		if !found {
			return model.ProfilesState{}, errors.New("订阅不存在")
		}
	}
	s.state.CurrentID = id
	if err := s.saveLocked(); err != nil {
		return model.ProfilesState{}, err
	}
	return cloneProfiles(s.state), nil
}

func (s *ProfilesStore) Edit(id, name, rawURL string, autoUpdate *bool) (model.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Items {
		item := &s.state.Items[i]
		if item.ID != id {
			continue
		}
		if strings.TrimSpace(name) != "" {
			item.Name = strings.TrimSpace(name)
		}
		if strings.TrimSpace(rawURL) != "" {
			parsed, err := url.Parse(strings.TrimSpace(rawURL))
			if err != nil || parsed.Scheme == "" || parsed.Host == "" {
				return model.Profile{}, errors.New("订阅地址无效")
			}
			if parsed.Scheme != "http" && parsed.Scheme != "https" {
				return model.Profile{}, errors.New("订阅地址只支持 HTTP 或 HTTPS")
			}
			item.URL = strings.TrimSpace(rawURL)
			item.Type = "url"
			item.FilePath = ""
		}
		if autoUpdate != nil {
			item.AutoUpdate = *autoUpdate
		}
		if err := s.saveLocked(); err != nil {
			return model.Profile{}, err
		}
		return *item, nil
	}
	return model.Profile{}, errors.New("订阅不存在")
}

func (s *ProfilesStore) Content(id string) (string, error) {
	if !validProfileID(id) {
		return "", errors.New("订阅 ID 无效")
	}
	data, err := os.ReadFile(s.paths.ProfileYAML(id))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s *ProfilesStore) SaveContent(id, content string) (model.Profile, error) {
	if !validProfileID(id) {
		return model.Profile{}, errors.New("订阅 ID 无效")
	}
	if err := validateConfig(content); err != nil {
		return model.Profile{}, err
	}
	if err := WriteFileAtomic(s.paths.ProfileYAML(id), []byte(content), 0o600); err != nil {
		return model.Profile{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Items {
		if s.state.Items[i].ID != id {
			continue
		}
		s.state.Items[i].LastUpdated = time.Now().UTC().Format(time.RFC3339)
		s.state.Items[i].Error = ""
		if err := s.saveLocked(); err != nil {
			return model.Profile{}, err
		}
		return s.state.Items[i], nil
	}
	return model.Profile{}, errors.New("订阅不存在")
}

func (s *ProfilesStore) Overrides(id string) (string, error) {
	if !validProfileID(id) {
		return "", errors.New("订阅 ID 无效")
	}
	s.mu.Lock()
	var profile model.Profile
	found := false
	for _, item := range s.state.Items {
		if item.ID == id {
			profile = item
			found = true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		return "", errors.New("订阅不存在")
	}
	prepend := profile.CustomRules
	if len(prepend) == 0 {
		prepend = profile.PrependRules
	}
	doc := profileOverridesDocument{
		PrependRules:   append([]string(nil), prepend...),
		AppendRules:    append([]string(nil), profile.AppendRules...),
		Proxies:        cloneMapSlice(profile.CustomProxies),
		ProxyGroups:    cloneMapSlice(profile.CustomProxyGroups),
		ProxyProviders: cloneProviderMap(profile.CustomProxyProviders),
	}
	data, err := yaml.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s *ProfilesStore) SaveOverrides(id, content string) (model.Profile, error) {
	if !validProfileID(id) {
		return model.Profile{}, errors.New("订阅 ID 无效")
	}
	if len(content) > 2<<20 {
		return model.Profile{}, errors.New("扩展配置超过 2 MB")
	}
	var doc profileOverridesDocument
	if strings.TrimSpace(content) != "" {
		if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
			return model.Profile{}, fmt.Errorf("扩展配置 YAML 无效: %w", err)
		}
	}
	rules := func(values []string) []string {
		out := make([]string, 0, len(values))
		for _, value := range values {
			if value = strings.TrimSpace(value); value != "" {
				out = append(out, value)
			}
		}
		return out
	}
	for _, proxy := range doc.Proxies {
		if name, _ := proxy["name"].(string); strings.TrimSpace(name) == "" {
			return model.Profile{}, errors.New("自定义节点缺少 name")
		}
	}
	for _, group := range doc.ProxyGroups {
		if name, _ := group["name"].(string); strings.TrimSpace(name) == "" {
			return model.Profile{}, errors.New("自定义策略组缺少 name")
		}
	}
	for name := range doc.ProxyProviders {
		if strings.TrimSpace(name) == "" {
			return model.Profile{}, errors.New("自定义节点源名称不能为空")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Items {
		item := &s.state.Items[i]
		if item.ID != id {
			continue
		}
		item.CustomRules = nil
		item.PrependRules = rules(doc.PrependRules)
		item.AppendRules = rules(doc.AppendRules)
		item.CustomProxies = cloneMapSlice(doc.Proxies)
		item.CustomProxyGroups = cloneMapSlice(doc.ProxyGroups)
		item.CustomProxyProviders = cloneProviderMap(doc.ProxyProviders)
		if err := s.saveLocked(); err != nil {
			return model.Profile{}, err
		}
		return *item, nil
	}
	return model.Profile{}, errors.New("订阅不存在")
}

func cloneMapSlice(values []map[string]any) []map[string]any {
	if len(values) == 0 {
		return nil
	}
	data, _ := json.Marshal(values)
	var out []map[string]any
	_ = json.Unmarshal(data, &out)
	return out
}

func cloneProviderMap(values map[string]map[string]any) map[string]map[string]any {
	if len(values) == 0 {
		return nil
	}
	data, _ := json.Marshal(values)
	var out map[string]map[string]any
	_ = json.Unmarshal(data, &out)
	return out
}

func (s *ProfilesStore) Current() (model.Profile, string, error) {
	s.mu.Lock()
	state := cloneProfiles(s.state)
	s.mu.Unlock()
	for _, item := range state.Items {
		if item.ID == state.CurrentID {
			data, err := os.ReadFile(s.paths.ProfileYAML(item.ID))
			if err != nil {
				return item, "", err
			}
			return item, string(data), nil
		}
	}
	return model.Profile{}, "", nil
}

func (s *ProfilesStore) SetSelectedProxy(profileID, group, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Items {
		item := &s.state.Items[i]
		if item.ID != profileID {
			continue
		}
		if item.SelectedMap == nil {
			item.SelectedMap = map[string]string{}
		}
		item.SelectedMap[group] = name
		return s.saveLocked()
	}
	return errors.New("当前订阅不存在")
}

func (s *ProfilesStore) RefreshDue(ctx context.Context, hours int, userAgent string) bool {
	if hours <= 0 {
		return false
	}
	state := s.Get()
	cutoff := time.Now().Add(-time.Duration(hours) * time.Hour)
	currentUpdated := false
	for _, item := range state.Items {
		if item.Type != "url" || !item.AutoUpdate || item.URL == "" {
			continue
		}
		if item.LastUpdated != "" {
			if t, err := time.Parse(time.RFC3339, item.LastUpdated); err == nil && t.After(cutoff) {
				continue
			}
		}
		if _, err := s.Update(ctx, item.ID, userAgent); err == nil && item.ID == state.CurrentID {
			currentUpdated = true
		}
	}
	return currentUpdated
}

func (s *ProfilesStore) saveLocked() error {
	s.state.ProfilesVersion = 1
	return WriteJSONAtomic(s.paths.ProfilesJSON, s.state)
}

func cloneProfiles(v model.ProfilesState) model.ProfilesState {
	data, _ := marshalJSON(v)
	var out model.ProfilesState
	_ = unmarshalJSON(data, &out)
	if out.Items == nil {
		out.Items = []model.Profile{}
	}
	return out
}

type subscriptionDownload struct {
	text             string
	subscriptionInfo *model.SubscriptionInfo
	label            string
}

func downloadSubscription(ctx context.Context, rawURL, userAgent string) (subscriptionDownload, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return subscriptionDownload{}, err
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = model.DefaultSettings().GlobalUA
	}
	userAgent = strings.TrimSpace(userAgent)
	if !platformSuffixPattern.MatchString(userAgent) {
		userAgent += " Platform/" + platformTag()
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/yaml, text/plain, */*")
	client := &http.Client{Timeout: 45 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return subscriptionDownload{}, fmt.Errorf("订阅下载失败: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return subscriptionDownload{}, fmt.Errorf("订阅下载失败: HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxSubscriptionBytes+1))
	if err != nil {
		return subscriptionDownload{}, err
	}
	if len(body) > maxSubscriptionBytes {
		return subscriptionDownload{}, errors.New("订阅内容超过 24 MB")
	}
	text := maybeDecodeSubscription(string(body))
	if strings.TrimSpace(text) == "" {
		return subscriptionDownload{}, errors.New("订阅内容为空")
	}
	if err := validateConfig(text); err != nil {
		return subscriptionDownload{}, err
	}
	if emptyShellPattern.MatchString(text) && !proxyTypePattern.MatchString(text) {
		return subscriptionDownload{}, errors.New("订阅没有返回代理节点，可能被 User-Agent 过滤")
	}
	return subscriptionDownload{
		text:             text,
		subscriptionInfo: parseSubscriptionInfo(res.Header.Get("Subscription-Userinfo")),
		label:            filenameFromDisposition(res.Header.Get("Content-Disposition")),
	}, nil
}

func validateConfig(text string) error {
	var parsed map[string]any
	if err := yaml.Unmarshal([]byte(text), &parsed); err != nil {
		return fmt.Errorf("YAML 无效: %w", err)
	}
	ok := false
	for _, key := range []string{"proxies", "proxy-groups", "proxy-providers", "rules"} {
		if _, exists := parsed[key]; exists {
			ok = true
			break
		}
	}
	if !ok {
		return errors.New("内容不像 Clash/mihomo 配置")
	}
	return nil
}

func maybeDecodeSubscription(text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return text
	}
	yamlLike := regexp.MustCompile(`(?m)^(mixed-port|port|socks-port|proxies|proxy-groups|proxy-providers|rules|dns|mode)\s*:`)
	if yamlLike.MatchString(trimmed) {
		return text
	}
	if len(trimmed) > 64 && regexp.MustCompile(`^[A-Za-z0-9+/=_-]+$`).MatchString(compactBase64(trimmed)) {
		compact := compactBase64(trimmed)
		decoded, err := decodeBase64(compact)
		if err == nil {
			body := strings.TrimPrefix(string(decoded), "\ufeff")
			if yamlLike.MatchString(body) {
				return body
			}
			if looksLikeShareLinks(body) {
				return shareLinksToMinimalYAML(body)
			}
		}
	}
	if looksLikeShareLinks(trimmed) {
		return shareLinksToMinimalYAML(trimmed)
	}
	return text
}

func compactBase64(text string) string {
	return strings.Join(strings.Fields(text), "")
}

func decodeBase64(value string) ([]byte, error) {
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	var lastErr error
	for _, encoding := range encodings {
		decoded, err := encoding.DecodeString(value)
		if err == nil {
			return decoded, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

var shareLinkPattern = regexp.MustCompile(`(?im)^(vmess|vless|ss|ssr|trojan|hysteria2?|hy2|tuic)://`)

func looksLikeShareLinks(text string) bool {
	return shareLinkPattern.MatchString(strings.TrimSpace(text))
}

func shareLinksToMinimalYAML(body string) string {
	if converted, ok := shareLinksToMinimalYAMLObject(body); ok {
		return converted
	}
	var out strings.Builder
	out.WriteString("proxies: []\n")
	out.WriteString("proxy-groups:\n")
	out.WriteString("  - name: PROXY\n")
	out.WriteString("    type: select\n")
	out.WriteString("    proxies: [DIRECT]\n")
	out.WriteString("rules:\n")
	out.WriteString("  - MATCH,DIRECT\n")
	out.WriteString("# 该订阅返回的是分享链接，不是 Clash/mihomo YAML。\n")
	out.WriteString("# 原始内容已保留在下方，便于排查服务商返回格式：\n")
	for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
		out.WriteString("# ")
		out.WriteString(strings.TrimRight(line, "\r"))
		out.WriteByte('\n')
	}
	return out.String()
}

func parseSubscriptionInfo(header string) *model.SubscriptionInfo {
	if strings.TrimSpace(header) == "" {
		return nil
	}
	info := &model.SubscriptionInfo{}
	found := false
	for _, part := range strings.Split(header, ";") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			continue
		}
		found = true
		switch strings.TrimSpace(key) {
		case "upload":
			info.Upload = n
		case "download":
			info.Download = n
		case "total":
			info.Total = n
		case "expire":
			info.Expire = n
		}
	}
	if !found {
		return nil
	}
	return info
}

func filenameFromDisposition(header string) string {
	if header == "" {
		return ""
	}
	re := regexp.MustCompile(`(?i)filename\*?=(?:UTF-8'')?"?([^";]+)`)
	match := re.FindStringSubmatch(header)
	if len(match) < 2 {
		return ""
	}
	name, err := url.QueryUnescape(strings.TrimSpace(match[1]))
	if err != nil {
		name = strings.TrimSpace(match[1])
	}
	name = strings.TrimSuffix(name, ".yaml")
	name = strings.TrimSuffix(name, ".yml")
	name = strings.TrimSpace(name)
	if len(name) > 80 {
		name = name[:80]
	}
	return name
}

func newID() string {
	var data [8]byte
	if _, err := rand.Read(data[:]); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(data[:])
}

func platformTag() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "linux":
		return "linux"
	default:
		return "darwin"
	}
}
