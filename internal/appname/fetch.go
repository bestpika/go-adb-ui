package appname

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
)

type Cache interface {
	Get(context.Context, string, string, any) error
	Put(context.Context, string, string, any) error
}
type Name struct {
	Package, Local, Play, Source, Detail, Install string
	At                                            time.Time
	Until                                         time.Time
	Failures                                      int
}

func (n Name) Display(alias string) string {
	if alias != "" {
		return alias
	}
	if n.Local != "" {
		return n.Local
	}
	if n.Play != "" {
		return n.Play
	}
	return n.Package
}

type Fetcher struct {
	Tool      AAPT2
	Directory string
	Cache     Cache
	Bytes     int64
	Timeout   time.Duration
	now       func() time.Time
}

func ParsePaths(text string) ([]string, error) {
	var paths []string
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "package:") {
			return nil, fmt.Errorf("APK 路徑格式不明")
		}
		p := strings.TrimPrefix(line, "package:")
		if !adb.APKPath(p) || seen[p] {
			return nil, fmt.Errorf("APK 路徑不可信或重複")
		}
		seen[p] = true
		paths = append(paths, p)
	}
	if len(paths) == 0 || len(paths) > 128 {
		return nil, fmt.Errorf("APK 數量超出範圍")
	}
	base := -1
	for i, p := range paths {
		if strings.HasSuffix(p, "/base.apk") {
			if base >= 0 {
				return nil, fmt.Errorf("多個 base APK")
			}
			base = i
		}
	}
	if base < 0 {
		if len(paths) != 1 {
			return nil, fmt.Errorf("缺少 base APK")
		}
		base = 0
	}
	paths[0], paths[base] = paths[base], paths[0]
	return paths, nil
}

var manifestLabel = regexp.MustCompile(`android:label\(0x01010001\)=@(0x[0-9a-fA-F]+)`)

func LabelResource(tree string) string {
	active := false
	indent := -1
	for _, line := range strings.Split(tree, "\n") {
		trim := strings.TrimLeft(line, " ")
		depth := len(line) - len(trim)
		if strings.HasPrefix(trim, "E: ") {
			if active && depth > indent {
				return ""
			}
			if active && depth <= indent {
				active = false
			}
			if strings.HasPrefix(trim, "E: application ") {
				active = true
				indent = depth
			}
		}
		if active {
			if m := manifestLabel.FindStringSubmatch(line); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

func (f Fetcher) Lookup(ctx context.Context, a *device.Android, pkg string) (Name, error) {
	now := time.Now()
	if f.now != nil {
		now = f.now()
	}
	n := Name{Package: pkg, At: now, Source: "package"}
	if !adb.Package(pkg) {
		return n, fmt.Errorf("套件名稱無效")
	}
	if e := a.Verify(ctx); e != nil {
		return n, e
	}
	p, e := a.Package(ctx, pkg)
	if e != nil {
		return n, e
	}
	if !p.Installed {
		return n, fmt.Errorf("目前使用者未安裝")
	}
	n.Install = p.Install
	key := fmt.Sprintf("%s/%d/%s/%s/zh-TW/resources-3", a.Identity.ID, a.Identity.User, pkg, p.Install)
	var previous Name
	if f.Cache != nil {
		err := f.Cache.Get(ctx, "app_name", key, &previous)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return n, fmt.Errorf("無法讀取名稱快取：%w", err)
		}
		if err == nil {
			if previous.Package != pkg || previous.Install != p.Install || previous.At.IsZero() || previous.Until.Before(previous.At) || previous.Until.Sub(previous.At) > 24*time.Hour || previous.Failures < 0 || previous.Failures > 16 || len(previous.Local) > 4096 || len(previous.Detail) > 4096 {
				return n, fmt.Errorf("名稱快取格式無效，未傳輸 APK")
			}
			if now.Before(previous.At) {
				return n, fmt.Errorf("名稱快取時間超前，請先核對系統時間")
			}
			if now.Before(previous.Until) {
				if previous.Detail != "" {
					return previous, fmt.Errorf("%s", previous.Detail)
				}
				return previous, nil
			}
		}
	}
	max := f.Bytes
	if max == 0 {
		max = 512 << 20
	}
	timeout := f.Timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if e = os.MkdirAll(f.Directory, 0700); e != nil {
		return n, e
	}
	dir, e := os.MkdirTemp(f.Directory, "apk-")
	if e != nil {
		return n, e
	}
	defer os.RemoveAll(dir)
	lookup := func() error {
		b, e := a.Client.Shell(ctx, a.Serial, "pm", "path", "--user", strconv.Itoa(a.Identity.User), pkg)
		if e != nil {
			return e
		}
		paths, e := ParsePaths(string(b))
		if e != nil {
			return e
		}
		remaining := max
		var labels Labels
		var id string
		var resources resourceGraph
		for i, path := range paths {
			if remaining <= 0 {
				return fmt.Errorf("APK 總傳輸上限已達")
			}
			local := filepath.Join(dir, fmt.Sprintf("part-%03d.apk", i))
			file, e := os.OpenFile(local, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if e != nil {
				return e
			}
			e = a.Client.PullAPK(ctx, a.Serial, path, file, remaining)
			closeErr := file.Close()
			if e != nil {
				return e
			}
			if closeErr != nil {
				return closeErr
			}
			info, e := os.Stat(local)
			if e != nil {
				return e
			}
			remaining -= info.Size()
			v, e := f.Tool.Read(ctx, local, pkg)
			if e != nil {
				return e
			}
			if i == 0 {
				labels = v
				tree, e := f.dump(ctx, []string{"dump", "xmltree", local, "--file", "AndroidManifest.xml"})
				if e != nil {
					return e
				}
				id = LabelResource(tree)
			} else if v.Version != labels.Version {
				return fmt.Errorf("split APK 版本不一致")
			}
			if id != "" {
				dump, e := f.dump(ctx, []string{"dump", "resources", local})
				if e != nil {
					return e
				}
				if e := resources.add(dump); e != nil {
					return e
				}
			}
		}
		if id != "" {
			resolved, err := resources.labels(id)
			if err != nil {
				return err
			}
			for locale, value := range resolved {
				locale = strings.ReplaceAll(strings.TrimPrefix(locale, "b+"), "+", "-")
				if locale == "" {
					labels.Default = value
				} else {
					labels.Localized[locale] = value
				}
			}
		}
		if e := a.Verify(ctx); e != nil {
			return e
		}
		after, e := a.Package(ctx, pkg)
		if e != nil {
			return e
		}
		if after.Install != p.Install {
			return fmt.Errorf("名稱讀取期間套件已更新")
		}
		n.Local = labels.Preferred()
		if n.Local == "" {
			return fmt.Errorf("未取得可用名稱，保留套件名稱")
		}
		n.Source = "APK／AAPT2"
		return nil
	}
	e = lookup()
	if errors.Is(e, context.Canceled) {
		return n, e // Preemption is not a negative name-cache result.
	}
	if e != nil {
		n.Detail = e.Error()
		n.Failures = min(previous.Failures+1, 16)
		n.Until = now.Add(min(time.Minute*time.Duration(1<<min(n.Failures-1, 6)), time.Hour))
	} else {
		n.Until = now.Add(24 * time.Hour)
	}
	if f.Cache != nil {
		if err := f.Cache.Put(ctx, "app_name", key, n); err != nil {
			return n, err
		}
	}
	return n, e
}
func (f Fetcher) dump(ctx context.Context, args []string) (string, error) {
	r := f.Tool.Runner
	if r == nil {
		r = adb.Exec{}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	b, e := r.Run(ctx, f.Tool.Path, args, nil, 8<<20)
	return string(b), e
}
