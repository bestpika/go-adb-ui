package memory

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type Overview struct {
	Total     int64
	Available *int64
	Fields    map[string]int64
}

func Meminfo(s string) (Overview, error) {
	v := Overview{Fields: map[string]int64{}}
	for _, line := range strings.Split(s, "\n") {
		p := strings.Fields(line)
		if len(p) < 2 {
			continue
		}
		n, e := strconv.ParseInt(p[1], 10, 64)
		if e != nil || n < 0 || n > 1<<50 {
			return v, fmt.Errorf("記憶體數值無效")
		}
		if len(p) == 3 && p[2] == "kB" {
			n *= 1024
		}
		v.Fields[strings.TrimSuffix(p[0], ":")] = n
	}
	v.Total = v.Fields["MemTotal"]
	if v.Total <= 0 {
		return v, fmt.Errorf("缺少 MemTotal")
	}
	if a, ok := v.Fields["MemAvailable"]; ok {
		if a > v.Total {
			return v, fmt.Errorf("可用量超過總量")
		}
		v.Available = &a
	}
	return v, nil
}

type Process struct {
	Name string
	PID  int
	PSS  int64
}

var rankLine = regexp.MustCompile(`^\s*([0-9,]+)K:\s+([^\s]+)\s+\(pid\s+(\d+)(?:\s|\))`)

func Ranking(s string) ([]Process, error) {
	var out []Process
	in := false
	seen := map[int]bool{}
	section := "Total PSS by OOM adjustment:"
	if strings.Contains(s, "Total PSS by process:") {
		section = "Total PSS by process:"
	}
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) == section {
			in = true
			continue
		}
		if in && strings.HasPrefix(strings.TrimSpace(line), "Total ") {
			break
		}
		if !in {
			continue
		}
		m := rankLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, e := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
		pid, pe := strconv.Atoi(m[3])
		if e != nil || pe != nil || n > 1<<50 || pid < 1 {
			return nil, fmt.Errorf("排行數值無效")
		}
		if seen[pid] {
			return nil, fmt.Errorf("排行 PID 重複")
		}
		out = append(out, Process{Name: m[2], PID: pid, PSS: n * 1024})
		seen[pid] = true
	}
	if !in {
		return nil, fmt.Errorf("不支援的排行格式")
	}
	return out, nil
}

var total = regexp.MustCompile(`(?m)^\s*TOTAL PSS:\s*([0-9,]+)|^\s*TOTAL\s+([0-9,]+)\s`)

func AppPSS(s string) (int64, error) {
	m := total.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("未取得有效 PSS")
	}
	v := m[1]
	if v == "" {
		v = m[2]
	}
	n, e := strconv.ParseInt(strings.ReplaceAll(v, ",", ""), 10, 64)
	if e != nil || n < 0 || n > 1<<50 {
		return 0, fmt.Errorf("PSS 數值無效")
	}
	return n * 1024, nil
}
