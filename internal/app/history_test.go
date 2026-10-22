package app

import (
	"strings"
	"testing"
	"time"
)

func TestHistoryRequest(t *testing.T) {
	p, d, err := historyRequest("org.example.one, org.example.two,org.example.one", "168h")
	if err != nil || len(p) != 2 || d != 7*24*time.Hour {
		t.Fatal(p, d, err)
	}
	p, d, err = historyRequest("", "")
	if err != nil || len(p) != 1 || p[0] != "" || d != 24*time.Hour {
		t.Fatal(p, d, err)
	}
	for _, v := range [][2]string{{"org.example.one", "bad"}, {"org.example.one", "721h"}, {"org.example.one", "1s"}, {"org.example.one,;bad", "1h"}, {strings.Repeat("org.example.one,", 9), "1h"}} {
		if _, _, err := historyRequest(v[0], v[1]); err == nil {
			t.Fatal("accepted", v)
		}
	}
}
