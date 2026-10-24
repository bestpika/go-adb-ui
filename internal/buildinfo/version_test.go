package buildinfo

import (
	"testing"
	"time"
)

func TestVersion(t *testing.T) {
	for _, s := range []string{"2026.01.1", "2025.366.1", "2026.1.0", " 2026.1.1", "2026.1.1\n", "2026.1.+2"} {
		if _, e := Parse(s); e == nil {
			t.Fatal(s)
		}
	}
	if _, e := Parse("2024.366.1"); e != nil {
		t.Fatal(e)
	}
	v, e := Next("2026.293.1", time.Date(2026, 10, 20, 1, 0, 0, 0, time.UTC))
	if e != nil || v != "2026.293.2" {
		t.Fatal(v, e)
	}
	if _, e = Next("2027.1.1", time.Now()); e == nil {
		t.Fatal("允許日期倒退")
	}
}
