package device

import (
	"context"
	"fmt"
	"strconv"
)

// InstalledCatalog lists only the current Android user; non-running packages
// remain present. Classification failure never silently means non-system.
func (a *Android) InstalledCatalog(ctx context.Context) ([]Installed, map[string]bool, error) {
	if err := a.Verify(ctx); err != nil {
		return nil, nil, err
	}
	all, err := a.Installed(ctx)
	if err != nil {
		return nil, nil, err
	}
	b, err := a.Client.Shell(ctx, a.Serial, "pm", "list", "packages", "-s", "-U", "--user", strconv.Itoa(a.Identity.User))
	if err != nil {
		return nil, nil, err
	}
	system, err := ParseInstalled(string(b), a.Identity.User)
	if err != nil {
		return nil, nil, err
	}
	known := map[string]int{}
	for _, p := range all {
		known[p.Package] = p.UID
	}
	m := map[string]bool{}
	for _, p := range system {
		uid, ok := known[p.Package]
		if !ok || uid != p.UID {
			return nil, nil, fmt.Errorf("套件分類期間清單已改變，請重試")
		}
		m[p.Package] = true
	}
	if err := a.Verify(ctx); err != nil {
		return nil, nil, err
	}
	return all, m, nil
}

// DisabledPackages is a display hint, never authorization to change a package.
func (a *Android) DisabledPackages(ctx context.Context, installed []Installed) (map[string]bool, error) {
	if err := a.Verify(ctx); err != nil {
		return nil, err
	}
	b, err := a.Client.Shell(ctx, a.Serial, "pm", "list", "packages", "-d", "-U", "--user", strconv.Itoa(a.Identity.User))
	if err != nil {
		return nil, err
	}
	items, err := ParseInstalled(string(b), a.Identity.User)
	if err != nil {
		return nil, err
	}
	known := map[string]int{}
	for _, p := range installed {
		known[p.Package] = p.UID
	}
	disabled := map[string]bool{}
	for _, p := range items {
		if uid, ok := known[p.Package]; !ok || uid != p.UID {
			return nil, fmt.Errorf("停用狀態核對期間清單已改變")
		}
		disabled[p.Package] = true
	}
	if err := a.Verify(ctx); err != nil {
		return nil, err
	}
	return disabled, nil
}
