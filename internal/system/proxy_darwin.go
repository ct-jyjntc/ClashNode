//go:build darwin

package system

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const networksetupPath = "/usr/sbin/networksetup"

func EnableProxy(port int, bypass []string) error {
	services, err := listNetworkServices()
	if err != nil {
		return err
	}
	if len(services) == 0 {
		return nil
	}
	bypass = safeBypass(bypass)
	portText := fmt.Sprintf("%d", port)
	successes := 0
	var lastErr error
	for _, service := range services {
		args := [][]string{
			{"-setwebproxy", service, "127.0.0.1", portText},
			{"-setsecurewebproxy", service, "127.0.0.1", portText},
			{"-setsocksfirewallproxy", service, "127.0.0.1", portText},
			{"-setproxybypassdomains", service},
			{"-setwebproxystate", service, "on"},
			{"-setsecurewebproxystate", service, "on"},
			{"-setsocksfirewallproxystate", service, "on"},
		}
		args[3] = append(args[3], bypass...)
		if err := runNetworkSetup(args...); err != nil {
			lastErr = err
			continue
		}
		successes++
	}
	if successes == 0 {
		if lastErr != nil {
			return lastErr
		}
		return fmt.Errorf("未能配置任何网络服务")
	}
	return nil
}

func DisableProxy() error {
	services, err := listNetworkServices()
	if err != nil {
		return err
	}
	for _, service := range services {
		_ = runNetworkSetup(
			[]string{"-setwebproxystate", service, "off"},
			[]string{"-setsecurewebproxystate", service, "off"},
			[]string{"-setsocksfirewallproxystate", service, "off"},
		)
	}
	return nil
}

func listNetworkServices() ([]string, error) {
	output, err := exec.Command(networksetupPath, "-listallnetworkservices").Output()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(output), "\n")
	services := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "*") {
			continue
		}
		lower := strings.ToLower(line)
		if strings.Contains(lower, "denotes") || strings.Contains(lower, "asterisk") || strings.Contains(line, "表示") {
			continue
		}
		services = append(services, line)
	}
	return services, nil
}

func runNetworkSetup(argLists ...[]string) error {
	var script bytes.Buffer
	script.WriteString("set -e\n")
	for _, args := range argLists {
		script.WriteString(shellQuote(networksetupPath))
		for _, arg := range args {
			script.WriteByte(' ')
			script.WriteString(shellQuote(arg))
		}
		script.WriteByte('\n')
	}
	cmd := exec.Command("/bin/sh", "-c", script.String())
	output, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("networksetup: %s", message)
	}
	return nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func TunAuthorized(binary string) bool {
	info, err := os.Stat(binary)
	if err != nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == 0 && info.Mode()&os.ModeSetuid != 0
}

func AuthorizeTun(binary string) error {
	scriptPath := filepath.Join(os.TempDir(), fmt.Sprintf("clashnode-tun-%d.sh", os.Getpid()))
	script := fmt.Sprintf("#!/bin/bash\nchown root:admin %s && chmod +sx %s\n", shellQuote(binary), shellQuote(binary))
	if err := storeScript(scriptPath, script); err != nil {
		return err
	}
	defer os.Remove(scriptPath)
	asPath := strings.ReplaceAll(scriptPath, `\`, `\\`)
	asPath = strings.ReplaceAll(asPath, `"`, `\"`)
	command := fmt.Sprintf(`do shell script "/bin/bash \"%s\"" with administrator privileges`, asPath)
	cmd := exec.Command("osascript", "-e", command)
	output, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("TUN 授权失败: %s", message)
	}
	if !TunAuthorized(binary) {
		return fmt.Errorf("TUN 授权命令已完成，但 mihomo 仍不是 root 所有且带 setuid")
	}
	return nil
}

func storeScript(path, content string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(content); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}
