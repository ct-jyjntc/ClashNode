//go:build darwin && arm64

package main

import _ "embed"

//go:embed resources/bin/mihomo-darwin-arm64
var embeddedMihomo []byte
