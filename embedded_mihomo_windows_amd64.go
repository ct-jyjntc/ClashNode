//go:build windows && amd64

package main

import _ "embed"

//go:embed resources/bin/mihomo-windows-amd64.exe
var embeddedMihomo []byte
