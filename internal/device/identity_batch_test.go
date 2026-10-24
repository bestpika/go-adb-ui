package device

import (
	"strings"
	"testing"
)

func TestBatchIdentityStrictBoundaries(t *testing.T) {
	valid := "1\nhardware-serial\n11111111-1111-1111-1111-111111111111\n10\n"
	for _, input := range []string{valid, strings.ReplaceAll(valid, "\n", "\r\n"), strings.TrimSuffix(valid, "\n")} {
		v, err := parseIdentityBatch(input, "usb", "session")
		if err != nil || v.User != 10 || v.Session != "session" || v.Serial != "usb" || len(v.ID) != 32 {
			t.Fatal(v, err)
		}
	}
	for _, input := range []string{valid + "\n", valid + "extra", strings.Replace(valid, "1\n", "0\n", 1), strings.Replace(valid, "hardware-serial", "unknown", 1), strings.Replace(valid, "hardware-serial", "two serials", 1), strings.Replace(valid, "11111111-1111-1111-1111-111111111111", "00000000-0000-0000-0000-000000000000", 1), strings.Replace(valid, "10\n", "-1\n", 1), strings.Replace(valid, "10\n", "+1\n", 1), strings.Replace(valid, "10\n", "\n", 1), strings.Replace(valid, "10\n", "999999999999999999999999999\n", 1)} {
		if _, err := parseIdentityBatch(input, "usb", "session"); err == nil {
			t.Fatalf("不應接受 %q", input)
		}
	}
}
