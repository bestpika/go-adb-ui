package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

const MaxBytes = 8 << 20
const MaxEntries = 10000

type Entry struct {
	ID       string   `json:"id"`
	Locale   string   `json:"locale"`
	Name     string   `json:"name"`
	Alias    *string  `json:"alias,omitempty"`
	Variants []string `json:"variants,omitempty"`
	Source   string   `json:"source,omitempty"`
}
type Document struct {
	Format        int                 `json:"format"`
	Entries       []Entry             `json:"entries"`
	Aliases       map[string]string   `json:"aliases,omitempty"`
	LegacyAliases map[string][]string `json:"legacy_aliases,omitempty"`
}

// Clone 複製帳本及其巢狀集合，保留格式、順序與清除標記，不進行正規化。
func (d Document) Clone() Document {
	d.Entries = slices.Clone(d.Entries)
	for i := range d.Entries {
		e := &d.Entries[i]
		e.Variants = slices.Clone(e.Variants)
		if e.Alias != nil {
			alias := *e.Alias
			e.Alias = &alias
		}
	}
	d.Aliases = maps.Clone(d.Aliases)
	d.LegacyAliases = maps.Clone(d.LegacyAliases)
	for id, values := range d.LegacyAliases {
		d.LegacyAliases[id] = slices.Clone(values)
	}
	return d
}

type Conflict struct {
	ID, Locale, Local, Remote string
	Options                   []string
}

var locale = regexp.MustCompile(`^(?:und|[A-Za-z]{2,8}(?:-[A-Za-z0-9]{1,8})*)$`)

func Key(id, lang string) string { return id + "/" + lang }
func Text(s string) bool         { return len(s) <= 4096 && !strings.ContainsFunc(s, unicode.IsControl) }
func CanonicalLocale(s string) (string, error) {
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.TrimPrefix(s, "b+")
	s = strings.ReplaceAll(s, "+", "-")
	p := strings.Split(s, "-")
	if len(p) == 2 && len(p[1]) == 3 && p[1][0] == 'r' {
		p[1] = p[1][1:]
	}
	s = strings.Join(p, "-")
	if len(s) > 63 || !locale.MatchString(s) {
		return "", fmt.Errorf("語系無效")
	}
	p[0] = strings.ToLower(p[0])
	for i := 1; i < len(p); i++ {
		p[i] = strings.ToLower(p[i])
		if len(p[i]) == 2 {
			p[i] = strings.ToUpper(p[i])
		} else if len(p[i]) == 4 {
			p[i] = strings.ToUpper(p[i][:1]) + p[i][1:]
		}
	}
	return strings.Join(p, "-"), nil
}
func Normalize(d Document) (Document, error) {
	if (d.Format != 1 && d.Format != 2) || len(d.Entries) > MaxEntries || len(d.Aliases) > MaxEntries || len(d.LegacyAliases) > MaxEntries {
		return Document{}, fmt.Errorf("名稱對照格式或筆數不支援")
	}
	out := Document{Format: 2, Aliases: map[string]string{}, LegacyAliases: map[string][]string{}}
	for id, value := range d.Aliases {
		if !validID(id) || !Text(value) {
			return Document{}, fmt.Errorf("自訂名稱無效")
		}
		out.Aliases[id] = strings.TrimSpace(value)
	}
	for id, values := range d.LegacyAliases {
		if !validID(id) || len(values) > MaxEntries {
			return Document{}, fmt.Errorf("舊別名資料無效")
		}
		for _, value := range values {
			if !Text(value) {
				return Document{}, fmt.Errorf("舊別名無效")
			}
			out.LegacyAliases[id] = append(out.LegacyAliases[id], strings.TrimSpace(value))
		}
	}
	seen := map[string]bool{}
	for _, e := range d.Entries {
		lang, err := CanonicalLocale(e.Locale)
		if err != nil {
			return Document{}, err
		}
		e.Locale = lang
		if (!adb.Package(e.ID) && e.ID != "android") || !locale.MatchString(e.Locale) || !Text(e.Name) || e.Alias != nil && !Text(*e.Alias) || len(e.Variants) > 32 {
			return Document{}, fmt.Errorf("名稱對照欄位無效")
		}
		k := Key(e.ID, e.Locale)
		if seen[k] {
			return Document{}, fmt.Errorf("名稱對照有重複 ID 與語系")
		}
		seen[k] = true
		e.Variants = slices.Clone(e.Variants)
		for _, n := range e.Variants {
			if !Text(n) {
				return Document{}, fmt.Errorf("原名變體無效")
			}
		}
		if e.Alias != nil {
			out.LegacyAliases[e.ID] = append(out.LegacyAliases[e.ID], strings.TrimSpace(*e.Alias))
			e.Alias = nil
		}
		slices.Sort(e.Variants)
		e.Variants = slices.Compact(e.Variants)
		out.Entries = append(out.Entries, e)
	}
	for id, values := range out.LegacyAliases {
		if _, resolved := out.Aliases[id]; resolved {
			delete(out.LegacyAliases, id)
			continue
		}
		slices.Sort(values)
		out.LegacyAliases[id] = slices.Compact(values)
	}
	slices.SortFunc(out.Entries, func(a, b Entry) int { return strings.Compare(Key(a.ID, a.Locale), Key(b.ID, b.Locale)) })
	return out, nil
}
func Parse(b []byte) (Document, error) {
	if len(b) > MaxBytes {
		return Document{}, fmt.Errorf("名稱對照檔超過 8 MiB")
	}
	var d Document
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil {
		return Document{}, fmt.Errorf("名稱對照 JSON 無效")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return Document{}, fmt.Errorf("名稱對照有多餘內容")
	}
	for _, e := range d.Entries {
		if e.Source != "" {
			return Document{}, fmt.Errorf("遠端不可指定本機來源")
		}
	}
	if len(d.LegacyAliases) != 0 {
		return Document{}, fmt.Errorf("遠端不可指定本機待整理別名")
	}
	return Normalize(d)
}
func Wire(d Document) ([]byte, error) {
	d, e := ImportAliases(d, nil)
	if e != nil {
		return nil, e
	}
	if len(d.LegacyAliases) != 0 {
		return nil, fmt.Errorf("請先確認舊別名，再同步名稱對照")
	}
	for i := range d.Entries {
		v := &d.Entries[i]
		v.Source = ""
		names := append(slices.Clone(v.Variants), v.Name)
		slices.Sort(names)
		names = slices.Compact(names)
		names = slices.DeleteFunc(names, func(s string) bool { return s == "" })
		if len(names) > 0 {
			v.Name = names[0]
			v.Variants = names[1:]
		}
	}
	b, e := json.MarshalIndent(d, "", "  ")
	if len(b) > MaxBytes {
		return nil, fmt.Errorf("名稱對照檔超過 8 MiB")
	}
	return append(b, '\n'), e
}

// Merge preserves observed names; a differing alias is never silently replaced.
func Merge(local, remote Document) (Document, []Conflict, error) {
	l, e := ImportAliases(local, nil)
	if e != nil {
		return Document{}, nil, e
	}
	r, e := Normalize(remote)
	if e != nil {
		return Document{}, nil, e
	}
	m := map[string]Entry{}
	for _, v := range l.Entries {
		m[Key(v.ID, v.Locale)] = v
	}
	var conflicts []Conflict
	for _, v := range r.Entries {
		k := Key(v.ID, v.Locale)
		old, ok := m[k]
		if !ok {
			if v.Source == "" {
				v.Source = "GitHub"
			}
			m[k] = v
			continue
		}
		names := append(slices.Clone(old.Variants), v.Variants...)
		if v.Name != "" && v.Name != old.Name {
			names = append(names, v.Name)
		}
		if old.Name == "" {
			old.Name = v.Name
			old.Source = v.Source
			if old.Source == "" {
				old.Source = "GitHub"
			}
		}
		slices.Sort(names)
		names = slices.Compact(names)
		names = slices.DeleteFunc(names, func(n string) bool { return n == "" || n == old.Name })
		old.Variants = names
		m[k] = old
	}
	out := Document{Format: 2, Aliases: l.Aliases, LegacyAliases: l.LegacyAliases}
	for _, v := range m {
		out.Entries = append(out.Entries, v)
	}
	for id, values := range aliasCandidates(r) {
		local, resolved := out.Aliases[id]
		if !resolved {
			values = append(slices.Clone(values), out.LegacyAliases[id]...)
			slices.Sort(values)
			values = slices.Compact(values)
			if len(values) == 1 {
				out.Aliases[id] = values[0]
				delete(out.LegacyAliases, id)
			} else {
				out.LegacyAliases[id] = values
			}
			continue
		}
		options := slices.DeleteFunc(slices.Clone(values), func(v string) bool { return v == local })
		if len(options) > 0 {
			conflicts = append(conflicts, Conflict{ID: id, Local: local, Remote: options[0], Options: options})
		}
	}
	slices.SortFunc(conflicts, func(a, b Conflict) int { return strings.Compare(a.ID, b.ID) })
	out, e = Normalize(out)
	return out, conflicts, e
}

func validID(id string) bool { return adb.Package(id) || id == "android" }
func aliasCandidates(d Document) map[string][]string {
	m := map[string][]string{}
	for id, values := range d.LegacyAliases {
		m[id] = slices.Clone(values)
	}
	for id, value := range d.Aliases {
		m[id] = []string{value}
	}
	return m
}

// ImportAliases 保留無法判定先後的舊值；已有唯一值含清除標記時不再匯入。
func ImportAliases(d Document, old map[string][]string) (Document, error) {
	d, err := Normalize(d)
	if err != nil {
		return Document{}, err
	}
	for id, values := range old {
		if !validID(id) {
			continue
		}
		if _, resolved := d.Aliases[id]; !resolved {
			d.LegacyAliases[id] = append(d.LegacyAliases[id], values...)
		}
	}
	d, err = Normalize(d)
	if err != nil {
		return Document{}, err
	}
	for id, values := range d.LegacyAliases {
		if len(values) == 1 {
			d.Aliases[id] = values[0]
			delete(d.LegacyAliases, id)
		}
	}
	return d, nil
}

func SetAlias(d Document, id, value string) (Document, error) {
	if !validID(id) || !Text(value) {
		return Document{}, fmt.Errorf("自訂名稱無效")
	}
	d, err := Normalize(d)
	if err != nil {
		return Document{}, err
	}
	d.Aliases[id] = strings.TrimSpace(value)
	delete(d.LegacyAliases, id)
	return Normalize(d)
}

func ConflictOptions(c Conflict) []string {
	if len(c.Options) != 0 {
		return c.Options
	}
	return []string{c.Remote}
}
func ConflictKey(c Conflict, value string) string {
	if len(ConflictOptions(c)) == 1 {
		return Key(c.ID, c.Locale)
	}
	return Key(c.ID, value)
}
