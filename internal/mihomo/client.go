package mihomo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	Controller string
	Secret     string
	http       *http.Client
}

func NewClient(controller, secret string) *Client {
	return &Client{
		Controller: controller,
		Secret:     secret,
		http:       &http.Client{},
	}
}

func (c *Client) BaseURL() string {
	controller := c.Controller
	if !strings.HasPrefix(controller, "http://") && !strings.HasPrefix(controller, "https://") {
		controller = "http://" + controller
	}
	return strings.TrimRight(controller, "/")
}

func (c *Client) WebsocketURL(path string) string {
	base := c.BaseURL()
	base = strings.Replace(base, "https://", "wss://", 1)
	base = strings.Replace(base, "http://", "ws://", 1)
	return base + path
}

func (c *Client) Version(ctx context.Context) (string, error) {
	data, err := c.Do(ctx, http.MethodGet, "/version", nil)
	if err != nil {
		return "", err
	}
	var result struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", err
	}
	return result.Version, nil
}

func (c *Client) Proxies(ctx context.Context) ([]byte, error) {
	return c.Do(ctx, http.MethodGet, "/proxies", nil)
}

func (c *Client) SelectProxy(ctx context.Context, group, name string) error {
	_, err := c.Do(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), map[string]any{"name": name})
	return err
}

func (c *Client) Delay(ctx context.Context, name, testURL string, timeout time.Duration) ([]byte, error) {
	if testURL == "" {
		testURL = "https://www.gstatic.com/generate_204"
	}
	q := url.Values{}
	q.Set("url", testURL)
	q.Set("timeout", fmt.Sprintf("%d", timeout.Milliseconds()))
	return c.Do(ctx, http.MethodGet, "/proxies/"+url.PathEscape(name)+"/delay?"+q.Encode(), nil)
}

func (c *Client) Connections(ctx context.Context) ([]byte, error) {
	return c.Do(ctx, http.MethodGet, "/connections", nil)
}

func (c *Client) CloseConnection(ctx context.Context, id string) error {
	_, err := c.Do(ctx, http.MethodDelete, "/connections/"+url.PathEscape(id), nil)
	return err
}

func (c *Client) CloseAllConnections(ctx context.Context) error {
	_, err := c.Do(ctx, http.MethodDelete, "/connections", nil)
	return err
}

func (c *Client) Rules(ctx context.Context) ([]byte, error) {
	return c.Do(ctx, http.MethodGet, "/rules", nil)
}

func (c *Client) RuntimeConfig(ctx context.Context) ([]byte, error) {
	return c.Do(ctx, http.MethodGet, "/configs", nil)
}

func (c *Client) Providers(ctx context.Context) ([]byte, error) {
	return c.Do(ctx, http.MethodGet, "/providers/proxies", nil)
}

func (c *Client) RuleProviders(ctx context.Context) ([]byte, error) {
	return c.Do(ctx, http.MethodGet, "/providers/rules", nil)
}

func (c *Client) UpdateProvider(ctx context.Context, name string) error {
	_, err := c.Do(ctx, http.MethodPut, "/providers/proxies/"+url.PathEscape(name), nil)
	return err
}

func (c *Client) HealthcheckProvider(ctx context.Context, name string) error {
	_, err := c.Do(ctx, http.MethodGet, "/providers/proxies/"+url.PathEscape(name)+"/healthcheck", nil)
	return err
}

func (c *Client) UpdateRuleProvider(ctx context.Context, name string) error {
	_, err := c.Do(ctx, http.MethodPut, "/providers/rules/"+url.PathEscape(name), nil)
	return err
}

func (c *Client) PatchConfigs(ctx context.Context, body map[string]any) error {
	_, err := c.Do(ctx, http.MethodPatch, "/configs", body)
	return err
}

func (c *Client) PutConfigs(ctx context.Context, configPath string) error {
	_, err := c.Do(ctx, http.MethodPut, "/configs?force=true", map[string]any{"path": configPath})
	return err
}

func (c *Client) SetMode(ctx context.Context, mode string) error {
	return c.PatchConfigs(ctx, map[string]any{"mode": mode})
}

func (c *Client) FlushFakeIP(ctx context.Context) error {
	_, err := c.Do(ctx, http.MethodPost, "/cache/fakeip/flush", nil)
	return err
}

func (c *Client) FlushDNS(ctx context.Context) error {
	_, err := c.Do(ctx, http.MethodPost, "/cache/dns/flush", nil)
	return err
}

func (c *Client) UpgradeGeo(ctx context.Context) error {
	_, err := c.Do(ctx, http.MethodPost, "/upgrade/geo", nil)
	return err
}

func (c *Client) Do(ctx context.Context, method, apiPath string, body any) ([]byte, error) {
	if c.Controller == "" {
		return nil, errors.New("mihomo 控制器未配置")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL()+apiPath, reader)
	if err != nil {
		return nil, err
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		message := strings.TrimSpace(string(data))
		if len(message) > 500 {
			message = message[:500]
		}
		if message == "" {
			message = http.StatusText(res.StatusCode)
		}
		return nil, fmt.Errorf("%s %s: HTTP %d: %s", method, apiPath, res.StatusCode, message)
	}
	return data, nil
}

func WaitForAPI(ctx context.Context, client *Client, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		reqCtx, cancel := context.WithTimeout(ctx, 700*time.Millisecond)
		version, err := client.Version(reqCtx)
		cancel()
		if err == nil {
			return version, nil
		}
		last = err
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(220 * time.Millisecond):
		}
	}
	if last == nil {
		last = errors.New("mihomo API did not answer")
	}
	return "", fmt.Errorf("mihomo API 未就绪: %w", last)
}
