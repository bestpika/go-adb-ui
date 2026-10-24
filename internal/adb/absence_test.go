package adb

import (
	"context"
	"fmt"
	"io"
	"testing"
)

type absenceRunner struct {
	text string
	err  error
}

func (f absenceRunner) Run(_ context.Context, _ string, args []string, in io.Reader, _ int) ([]byte, error) {
	if len(args) != 2 || args[0] != "devices" || args[1] != "-l" || in != nil {
		return nil, fmt.Errorf("禁止其他操作")
	}
	return []byte(f.text), f.err
}

func TestConnectionAbsenceNeedsSuccessfulRecognizableList(t *testing.T) {
	for _, tc := range []struct {
		text   string
		err    error
		absent bool
	}{
		{"List of devices attached\n", nil, true},
		{"List of devices attached\nother device\n", nil, true},
		{"List of devices attached\nphone._adb-tls-connect._tcp offline\n", nil, false},
		{"List of devices attached\n192.0.2.1:5555 device\n", nil, false},
		{"List of devices attached\nmalformed\n", nil, false},
		{"", nil, false},
		{"List of devices attached\n", context.DeadlineExceeded, false},
	} {
		c := New("fake", absenceRunner{tc.text, tc.err})
		err := c.ConnectionAbsent(context.Background(), "phone._adb-tls-connect._tcp", "192.0.2.1:5555")
		if (err == nil) != tc.absent {
			t.Fatal(tc, err)
		}
	}
}
