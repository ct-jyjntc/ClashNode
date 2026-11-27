//go:build windows && arm64

package main

import _ "embed"

//go:embed resources/bin/mihomo-windows-arm64.exe
var embeddedMihomo []byte
