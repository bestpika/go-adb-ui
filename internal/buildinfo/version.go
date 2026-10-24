package buildinfo

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var Version string

func Label() string {
	if Version == "" {
		return "開發版，未指定版號"
	}
	return Version
}

func Parse(s string) ([3]int, error) {
	var v [3]int
	p := strings.Split(s, ".")
	if len(p) != 3 || len(p[0]) != 4 {
		return v, fmt.Errorf("版號格式無效")
	}
	for i, n := range p {
		if n == "" || (len(n) > 1 && n[0] == '0') {
			return v, fmt.Errorf("版號不可補零")
		}
		for _, r := range n {
			if r < '0' || r > '9' {
				return v, fmt.Errorf("版號必須為數字")
			}
		}
		x, err := strconv.Atoi(n)
		if err != nil || x < 1 {
			return v, fmt.Errorf("版號數值無效")
		}
		v[i] = x
	}
	if v[0] < 1000 || v[0] > 9999 || v[1] > time.Date(v[0], 12, 31, 0, 0, 0, 0, time.UTC).YearDay() {
		return v, fmt.Errorf("日序無效")
	}
	return v, nil
}

// Next only calculates a candidate. It never changes VERSION or creates a tag.
func Next(previous string, now time.Time) (string, error) {
	now = now.In(time.FixedZone("臺灣", 8*60*60))
	v := [3]int{now.Year(), now.YearDay(), 1}
	if previous != "" {
		old, err := Parse(previous)
		if err != nil {
			return "", err
		}
		if old[0] > v[0] || old[0] == v[0] && old[1] > v[1] {
			return "", fmt.Errorf("日期倒退")
		}
		if old[0] == v[0] && old[1] == v[1] {
			if old[2] == int(^uint(0)>>1) {
				return "", fmt.Errorf("次數溢位")
			}
			v[2] = old[2] + 1
		}
	}
	candidate := fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
	if _, err := Parse(candidate); err != nil {
		return "", err
	}
	return candidate, nil
}
