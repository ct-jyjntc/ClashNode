//go:build darwin && amd64

package main

import _ "embed"

//go:embed resources/bin/mihomo-darwin-amd64
var embeddedMihomo []byte
