package appname

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

type Labels struct {
	Default          string
	Localized        map[string]string
	Package, Version string
}

var labelLine = regexp.MustCompile(`^application-label(?:-([^:]+))?:'(.*)'$`)
var identity = regexp.MustCompile(`^package: name='([^']+)' versionCode='([^']+)'`)

func ParseBadging(s string) (Labels, error) {
	v := Labels{Localized: map[string]string{}}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if m := identity.FindStringSubmatch(line); m != nil {
			v.Package = m[1]
			v.Version = m[2]
		}
		m := labelLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		label := strings.ReplaceAll(m[2], `\'`, `'`)
		if len(label) > 4096 {
			return v, fmt.Errorf("名稱超出限制")
		}
		if m[1] == "" {
			v.Default = label
		} else {
			v.Localized[strings.ReplaceAll(m[1], "_", "-")] = label
		}
	}
	if !adb.Package(v.Package) {
		return v, fmt.Errorf("未取得可靠套件身分")
	}
	return v, nil
}
func (v Labels) Preferred() string {
	for _, k := range []string{"zh-TW", "zh-rTW", "zh-Hant-TW", "zh-Hant", "zh-HK", "zh-rHK"} {
		if n := v.Localized[k]; n != "" {
			return n
		}
	}
	return v.Default
}

type AAPT2 struct {
	Path     string
	Runner   adb.Runner
	MaxBytes int64
}

func (a AAPT2) Version(ctx context.Context) (string, error) {
	r := a.Runner
	if r == nil {
		r = adb.Exec{}
	}
	ctx, c := context.WithTimeout(ctx, 5*time.Second)
	defer c()
	b, e := r.Run(ctx, a.Path, []string{"version"}, nil, 4096)
	if e != nil {
		return "", e
	}
	if !strings.Contains(string(b), "Android Asset Packaging Tool") {
		return "", fmt.Errorf("不是有效 AAPT2")
	}
	return strings.TrimSpace(string(b)), nil
}
func (a AAPT2) Read(ctx context.Context, path, expectedPackage string) (Labels, error) {
	var zero Labels
	f, e := os.Stat(path)
	if e != nil {
		return zero, e
	}
	limit := a.MaxBytes
	if limit == 0 {
		limit = 512 << 20
	}
	if !f.Mode().IsRegular() || f.Size() > limit {
		return zero, fmt.Errorf("APK 檔案過大或不是一般檔案")
	}
	z, e := zip.OpenReader(path)
	if e != nil {
		return zero, e
	}
	defer z.Close()
	if len(z.File) > 50000 {
		return zero, fmt.Errorf("APK 項目過多")
	}
	var total uint64
	for _, entry := range z.File {
		if entry.UncompressedSize64 > 128<<20 {
			return zero, fmt.Errorf("APK 解壓項目超限")
		}
		total += entry.UncompressedSize64
		if total > 2<<30 {
			return zero, fmt.Errorf("APK 總解壓量超限")
		}
		if entry.Name == "resources.arsc" && entry.UncompressedSize64 > 32<<20 {
			return zero, fmt.Errorf("資源表超限")
		}
	}
	r := a.Runner
	if r == nil {
		r = adb.Exec{}
	}
	ctx, c := context.WithTimeout(ctx, 10*time.Second)
	defer c()
	b, e := r.Run(ctx, a.Path, []string{"dump", "badging", path}, nil, 2<<20)
	if e != nil {
		return zero, e
	}
	v, e := ParseBadging(string(b))
	if e != nil {
		return zero, e
	}
	if expectedPackage != "" && v.Package != expectedPackage {
		return zero, fmt.Errorf("APK 套件身分不同")
	}
	return v, nil
}

// ResourceValue reads a bounded AAPT2 dump, not APK binary structures.
// Split labels must match the exact manifest label resource ID from the base APK.
var resourceID = regexp.MustCompile(`^\s*resource (0x[0-9a-fA-F]+) `)
var stringValue = regexp.MustCompile(`^\s*\(([^)]*)\)\s+"(.*)"\s*$`)

func SplitLabels(dump, id string) map[string]string {
	out := map[string]string{}
	active := false
	for _, line := range strings.Split(dump, "\n") {
		if m := resourceID.FindStringSubmatch(line); m != nil {
			active = strings.EqualFold(m[1], id)
			continue
		}
		if active {
			m := stringValue.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
			if m != nil && len(m[2]) <= 4096 {
				out[m[1]] = m[2]
			}
		}
	}
	return out
}
