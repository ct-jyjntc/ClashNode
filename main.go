package main

import (
	"log"

	"github.com/ct-jyjntc/clashnode/internal/gui"
)

var version = "dev"

func main() {
	if err := gui.Run(gui.RunOptions{
		Version:  version,
		Mihomo:   embeddedMihomo,
		TrayIcon: trayIcon,
		AppIcon:  appIcon,
	}); err != nil {
		log.Fatal(err)
	}
}
