package appname

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var resourceHeader = regexp.MustCompile(`^\s*resource (0x[0-9a-fA-F]{8}) ([^\s]+)`)
var resourceConfig = regexp.MustCompile(`^\s*\(([^)]*)\)\s+(.+?)\s*$`)

type resourceValue struct{ text, reference string }
type resourceGraph struct {
	names  map[string]string
	values map[string]map[string]resourceValue
	count  int
}

func (g *resourceGraph) add(dump string) error {
	if g.names == nil {
		g.names = map[string]string{}
		g.values = map[string]map[string]resourceValue{}
	}
	id := ""
	for _, line := range strings.Split(dump, "\n") {
		if m := resourceHeader.FindStringSubmatch(line); m != nil {
			id = strings.ToLower(m[1])
			if len(g.names) >= 100000 && g.names[m[2]] == "" {
				return fmt.Errorf("資源名稱數量超限")
			}
			if previous := g.names[m[2]]; previous != "" && previous != id {
				return fmt.Errorf("資源名稱對應不一致")
			}
			if g.values[id] == nil {
				if len(g.values) >= 100000 {
					return fmt.Errorf("資源數量超限")
				}
				g.values[id] = map[string]resourceValue{}
			}
			g.names[m[2]] = id
			continue
		}
		m := resourceConfig.FindStringSubmatch(line)
		if id == "" || m == nil {
			continue
		}
		var v resourceValue
		if strings.HasPrefix(m[2], "\"") {
			text, err := strconv.Unquote(m[2])
			if err != nil || len(text) > 4096 {
				return fmt.Errorf("字串資源格式或長度不支援")
			}
			v.text = text
		} else if strings.HasPrefix(m[2], "@") {
			v.reference = strings.TrimPrefix(m[2], "@")
		} else {
			continue
		}
		if previous, ok := g.values[id][m[1]]; ok && previous != v {
			return fmt.Errorf("相同資源配置存在衝突")
		}
		if _, exists := g.values[id][m[1]]; !exists {
			if g.count >= 100000 {
				return fmt.Errorf("資源值總數超限")
			}
			g.count++
		}
		if len(g.values[id]) >= 1024 {
			return fmt.Errorf("資源配置數量超限")
		}
		g.values[id][m[1]] = v
	}
	return nil
}

func (g *resourceGraph) resolve(id, locale string, visited map[string]bool) (string, error) {
	if named := g.names[id]; named != "" {
		id = named
	}
	id = strings.ToLower(id)
	if visited[id] || len(visited) >= 32 {
		return "", fmt.Errorf("資源引用循環或超過 32 層")
	}
	visited[id] = true
	defer delete(visited, id)
	values := g.values[id]
	v, ok := values[locale]
	if !ok {
		v, ok = values[""]
	}
	if !ok {
		return "", fmt.Errorf("名稱資源引用缺少可用配置")
	}
	if v.reference != "" {
		return g.resolve(v.reference, locale, visited)
	}
	return v.text, nil
}

func (g *resourceGraph) labels(id string) (map[string]string, error) {
	locales := map[string]bool{"": true}
	for _, values := range g.values {
		for locale := range values {
			locales[locale] = true
		}
	}
	if len(locales) > 1024 {
		return nil, fmt.Errorf("語系配置數量超限")
	}
	out := map[string]string{}
	for locale := range locales {
		// Only plain language configurations participate; density/API variants need
		// a device resource configuration and must not silently override zh-TW.
		if locale != "" && !plainLocale.MatchString(locale) {
			continue
		}
		v, err := g.resolve(id, locale, map[string]bool{})
		if err != nil {
			return nil, err
		}
		out[locale] = v
	}
	return out, nil
}

var plainLocale = regexp.MustCompile(`^(?:[a-z]{2,3}(?:-r[A-Z]{2})?|b\+[a-z]{2,3}(?:\+[A-Za-z0-9]{2,8})*)$`)
