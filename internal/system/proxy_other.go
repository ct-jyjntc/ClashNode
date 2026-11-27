//go:build !darwin && !windows

package system

import "fmt"

func EnableProxy(int, []string) error {
	return fmt.Errorf("当前平台不支持系统代理")
}

func DisableProxy() error {
	return nil
}

func TunAuthorized(string) bool {
	return false
}

func AuthorizeTun(string) error {
	return fmt.Errorf("当前平台不支持 TUN 授权")
}
