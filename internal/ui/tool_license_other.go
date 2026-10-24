//go:build !windows

package ui

import "fmt"

func openToolLicense() error { return fmt.Errorf("請手動開啟官方工具條款網址") }

func openPlayPackage(pkg string) error {
	return fmt.Errorf("請手動開啟 https://play.google.com/store/apps/details?id=%s", pkg)
}
