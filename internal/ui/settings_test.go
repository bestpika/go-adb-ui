package ui

import (
	"strconv"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/config"
)

func TestTuningForm(t *testing.T) {
	want := config.Default().Tuning()
	text := make([]string, len(tuningLabels))
	for i, n := range tuningValues(want) {
		text[i] = strconv.FormatInt(n, 10)
	}
	got, err := parseTuning(text)
	if err != nil || got != want {
		t.Fatal(got, err)
	}
	text[0] = "not a number"
	if _, err = parseTuning(text); err == nil {
		t.Fatal("invalid integer")
	}
	text[0] = "4"
	if _, err = parseTuning(text); err == nil {
		t.Fatal("unsafe interval")
	}
}
