//go:build !darwin

package system

func ConfigureTunDNS(string, []string) error { return nil }
func RestoreTunDNS(string) error             { return nil }
