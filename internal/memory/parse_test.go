package memory

import (
	"strings"
	"testing"
)

func TestMeminfo(t *testing.T) {
	m, e := Meminfo("MemTotal: 4096 kB\nMemAvailable: 1024 kB\n")
	if e != nil || m.Total != 4194304 || *m.Available != 1048576 {
		t.Fatal(m, e)
	}
	m, e = Meminfo("MemTotal: 1 kB\n")
	if e != nil || m.Available != nil {
		t.Fatal(m, e)
	}
	if _, e = Meminfo("MemTotal: -1 kB"); e == nil {
		t.Fatal("負值")
	}
}
func TestRanking(t *testing.T) {
	v, e := Ranking("Total PSS by process:\n 1,024K: org.example (pid 42 / activities)\nTotal PSS by OOM adjustment:\n 9K: x (pid 9)\n")
	if e != nil || len(v) != 1 || v[0].PSS != 1048576 {
		t.Fatal(v, e)
	}
}

func TestOOMRankingOnlyCountsUniqueProcessRows(t *testing.T) {
	text := "Total PSS by OOM adjustment:\r\n 3,072K: Foreground\r\n 1,024K: org.example (pid 42 / activities)\r\n 2,048K: sandbox (pid 43)\r\nTotal PSS by category:\r\n 99K: ignored (pid 44)\r\n"
	v, err := Ranking(text)
	if err != nil || len(v) != 2 || v[0].PSS+v[1].PSS != 3072*1024 {
		t.Fatal(v, err)
	}
	for _, malformed := range []string{strings.Replace(text, "pid 43", "pid 42", 1), strings.Replace(text, "pid 43", "pid 0", 1), "Total RSS by OOM adjustment:\n"} {
		if _, err := Ranking(malformed); err == nil {
			t.Fatal("接受無效或重複排行", malformed)
		}
	}
}
func TestPSS(t *testing.T) {
	for _, s := range []string{" TOTAL PSS: 123 TOTAL RSS: 456", " TOTAL 123 2 3"} {
		v, e := AppPSS(s)
		if e != nil || v != 125952 {
			t.Fatal(v, e)
		}
	}
	if _, e := AppPSS("No process found"); e == nil {
		t.Fatal("缺值不能補零")
	}
}
