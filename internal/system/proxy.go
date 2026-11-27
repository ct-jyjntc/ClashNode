package system

var defaultBypass = []string{
	"127.0.0.1",
	"192.168.0.0/16",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"localhost",
	"*.local",
}

func safeBypass(values []string) []string {
	if len(values) == 0 {
		return append([]string(nil), defaultBypass...)
	}
	return values
}
