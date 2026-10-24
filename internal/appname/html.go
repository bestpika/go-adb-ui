package appname

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"golang.org/x/net/html"
)

const ImportMaxBytes = 32 << 20
const ImportMaxEntries = 2000

type ImportedEntry struct {
	Package, Name string
	Icon          []byte
}
type ImportedDocument struct {
	Format  int
	At      time.Time
	Entries []ImportedEntry
}

// ParseHTML reads only app-item metadata and its inline PNG. No scripts, URLs,
// enabled flags or installer metadata are evaluated or used as device evidence.
func ParseHTML(r io.Reader) (ImportedDocument, error) {
	return ParseHTMLContext(context.Background(), r)
}
func ParseHTMLContext(ctx context.Context, r io.Reader) (ImportedDocument, error) {
	b, err := io.ReadAll(io.LimitReader(r, ImportMaxBytes+1))
	if err != nil {
		return ImportedDocument{}, err
	}
	if len(b) > ImportMaxBytes || !utf8.Valid(b) {
		return ImportedDocument{}, fmt.Errorf("HTML 超過 32 MiB 或不是有效 UTF-8")
	}
	z := html.NewTokenizer(bytes.NewReader(b))
	z.SetMaxBuf(ImportMaxBytes)
	d := ImportedDocument{Format: 1}
	seen := map[string]bool{}
	depth, skip, itemDepth := 0, 0, 0
	var item *ImportedEntry
	finish := func() error {
		if item == nil {
			return nil
		}
		if len(item.Icon) == 0 {
			return fmt.Errorf("%s 缺少內嵌 PNG 圖示", item.Package)
		}
		d.Entries = append(d.Entries, *item)
		item = nil
		return nil
	}
	for {
		if err := ctx.Err(); err != nil {
			return d, err
		}
		k := z.Next()
		if k == html.ErrorToken {
			if z.Err() != io.EOF {
				return d, z.Err()
			}
			break
		}
		if k != html.StartTagToken && k != html.SelfClosingTagToken && k != html.EndTagToken {
			continue
		}
		t := z.Token()
		if t.Data == "script" || t.Data == "style" || t.Data == "template" {
			if k == html.StartTagToken {
				skip++
			} else if k == html.EndTagToken && skip > 0 {
				skip--
			}
			continue
		}
		if skip > 0 {
			continue
		}
		if t.Data == "div" {
			if k == html.EndTagToken {
				if item != nil && depth == itemDepth {
					if err = finish(); err != nil {
						return d, err
					}
				}
				depth--
				if depth < 0 {
					return d, fmt.Errorf("HTML 區塊結構不完整")
				}
				continue
			}
			if k == html.StartTagToken {
				depth++
			}
		}
		if k == html.EndTagToken {
			continue
		}
		a := map[string]string{}
		for _, v := range t.Attr {
			if _, ok := a[v.Key]; ok {
				return d, fmt.Errorf("HTML 屬性重複")
			}
			a[v.Key] = v.Val
		}
		isItem := false
		for _, c := range strings.Fields(a["class"]) {
			if c == "app-item" {
				isItem = true
			}
		}
		if isItem {
			if t.Data != "div" || item != nil || k != html.StartTagToken {
				return d, fmt.Errorf("App 區塊重疊或不支援")
			}
			pkg, name := a["data-package-name"], strings.TrimSpace(a["data-app-name"])
			if (!adb.Package(pkg) && pkg != "android") || seen[pkg] || name == "" || !catalog.Text(name) {
				return d, fmt.Errorf("套件或名稱無效、重複")
			}
			if len(d.Entries) >= ImportMaxEntries {
				return d, fmt.Errorf("匯入最多 2000 個 App")
			}
			seen[pkg] = true
			if name == pkg {
				name = ""
			}
			item = &ImportedEntry{Package: pkg, Name: name}
			itemDepth = depth
		}
		if t.Data == "img" && item != nil {
			if len(item.Icon) > 0 {
				return d, fmt.Errorf("App 圖示重複")
			}
			const prefix = "data:image/png;base64,"
			if !strings.HasPrefix(a["src"], prefix) || len(a["src"]) > (1<<20)*4/3+128 {
				return d, fmt.Errorf("只支援有界內嵌 PNG，不讀取外部圖示")
			}
			raw, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(a["src"], prefix))
			if e != nil {
				return d, fmt.Errorf("PNG Base64 無效")
			}
			item.Icon, e = NormalizeIcon(raw)
			if e != nil {
				return d, e
			}
		}
	}
	if item != nil || depth != 0 || len(d.Entries) == 0 {
		return d, fmt.Errorf("HTML 不完整或沒有可匯入的 App")
	}
	sort.Slice(d.Entries, func(i, j int) bool { return d.Entries[i].Package < d.Entries[j].Package })
	return d, nil
}

func ValidateImported(d ImportedDocument) error {
	if d.Format != 1 || len(d.Entries) > ImportMaxEntries {
		return fmt.Errorf("匯入資料格式或筆數無效")
	}
	if b, e := json.Marshal(d); e != nil || len(b) > ImportMaxBytes {
		return fmt.Errorf("圖示資料超過保存上限")
	}
	seen := map[string]bool{}
	for _, v := range d.Entries {
		if (!adb.Package(v.Package) && v.Package != "android") || seen[v.Package] || !catalog.Text(v.Name) || v.Name == v.Package {
			return fmt.Errorf("匯入項目無效")
		}
		seen[v.Package] = true
		c, e := NormalizeIcon(v.Icon)
		if e != nil || len(c) == 0 {
			return fmt.Errorf("保存的圖示無效")
		}
	}
	return nil
}
