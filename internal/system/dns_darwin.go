//go:build darwin

package system

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var defaultInterfacePattern = regexp.MustCompile(`(?m)^\s*interface:\s*(\S+)`)
var serviceHeaderPattern = regexp.MustCompile(`^\(\d+\)\s*(.+)$`)
var devicePattern = regexp.MustCompile(`Device:\s*([^\)]+)`)

type tunDNSBackup struct {
	Services map[string][]string `json:"services"`
}

func ConfigureTunDNS(statePath string, servers []string) error {
	servers = publicDNSServers(servers)
	service, err := activeNetworkService()
	if err != nil {
		return err
	}
	backup, err := readTunDNSBackup(statePath)
	if errors.Is(err, os.ErrNotExist) {
		backup = tunDNSBackup{Services: map[string][]string{}}
		err = nil
	}
	if err != nil {
		return err
	}
	if _, exists := backup.Services[service]; !exists {
		original, err := getServiceDNS(service)
		if err != nil {
			return err
		}
		backup.Services[service] = original
		if err := writeTunDNSBackup(statePath, backup); err != nil {
			return err
		}
	}
	if err := setServiceDNS(service, servers); err != nil {
		_ = restoreTunDNS(statePath, backup)
		flushDNSCache()
		return err
	}
	flushDNSCache()
	return nil
}

func RestoreTunDNS(statePath string) error {
	backup, err := readTunDNSBackup(statePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := restoreTunDNS(statePath, backup); err != nil {
		return err
	}
	flushDNSCache()
	return nil
}

func restoreTunDNS(statePath string, backup tunDNSBackup) error {
	var failures []string
	for service, servers := range backup.Services {
		if err := setServiceDNS(service, servers); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", service, err))
		}
	}
	if len(failures) > 0 {
		return errors.New("恢复系统 DNS 失败: " + strings.Join(failures, "; "))
	}
	if err := os.Remove(statePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func publicDNSServers(candidates []string) []string {
	out := make([]string, 0, len(candidates))
	seen := map[string]bool{}
	for _, candidate := range candidates {
		ip := net.ParseIP(strings.TrimSpace(candidate))
		if ip == nil || ip.To4() == nil || seen[ip.String()] {
			continue
		}
		seen[ip.String()] = true
		out = append(out, ip.String())
		if len(out) == 3 {
			break
		}
	}
	if len(out) == 0 {
		return []string{"223.5.5.5", "119.29.29.29"}
	}
	return out
}

func activeNetworkService() (string, error) {
	routeOutput, err := exec.Command("/sbin/route", "-n", "get", "default").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("读取默认网络接口失败: %s", strings.TrimSpace(string(routeOutput)))
	}
	match := defaultInterfacePattern.FindStringSubmatch(string(routeOutput))
	if len(match) < 2 {
		return "", errors.New("找不到默认网络接口")
	}
	device := strings.TrimSpace(match[1])
	orderOutput, err := exec.Command(networksetupPath, "-listnetworkserviceorder").Output()
	if err != nil {
		return "", err
	}
	var currentService string
	scanner := bufio.NewScanner(strings.NewReader(string(orderOutput)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if header := serviceHeaderPattern.FindStringSubmatch(line); len(header) == 2 {
			currentService = strings.TrimSpace(header[1])
			continue
		}
		deviceMatch := devicePattern.FindStringSubmatch(line)
		if len(deviceMatch) == 2 && strings.TrimSpace(deviceMatch[1]) == device && currentService != "" {
			return currentService, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("无法将网络接口 %s 对应到网络服务", device)
}

func getServiceDNS(service string) ([]string, error) {
	output, err := exec.Command(networksetupPath, "-getdnsservers", service).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("读取 %s DNS 失败: %s", service, strings.TrimSpace(string(output)))
	}
	text := strings.TrimSpace(string(output))
	lower := strings.ToLower(text)
	if strings.Contains(lower, "there aren't any dns servers") || strings.Contains(text, "没有设置") || strings.Contains(text, "没有 DNS") {
		return nil, nil
	}
	var servers []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if net.ParseIP(line) != nil {
			servers = append(servers, line)
		}
	}
	return servers, nil
}

func setServiceDNS(service string, servers []string) error {
	args := []string{"-setdnsservers", service}
	if len(servers) == 0 {
		args = append(args, "Empty")
	} else {
		args = append(args, servers...)
	}
	output, err := exec.Command(networksetupPath, args...).CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("设置 %s DNS 失败: %s", service, message)
	}
	return nil
}

func readTunDNSBackup(path string) (tunDNSBackup, error) {
	backup := tunDNSBackup{Services: map[string][]string{}}
	data, err := os.ReadFile(path)
	if err != nil {
		return backup, err
	}
	if len(data) == 0 {
		return backup, nil
	}
	if err := json.Unmarshal(data, &backup); err != nil {
		return backup, fmt.Errorf("读取 TUN DNS 备份失败: %w", err)
	}
	if backup.Services == nil {
		backup.Services = map[string][]string{}
	}
	return backup, nil
}

func writeTunDNSBackup(path string, backup tunDNSBackup) error {
	data, err := json.MarshalIndent(backup, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".clashnode-dns-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func flushDNSCache() {
	_ = exec.Command("/usr/bin/dscacheutil", "-flushcache").Run()
	_ = exec.Command("/usr/bin/killall", "-HUP", "mDNSResponder").Run()
}
