package config

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestRememberEndpoints(t *testing.T) {
	s := Default()
	next, err := s.WithEndpoint("192.0.2.1:05555", true)
	if err != nil || len(next.WiFiEndpoints) != 1 || next.WiFiEndpoints[0] != "192.0.2.1:5555" || len(s.WiFiEndpoints) != 0 {
		t.Fatal(next.WiFiEndpoints, err)
	}
	next, err = next.WithEndpoint("192.0.2.1:5555", true)
	if err != nil || len(next.WiFiEndpoints) != 1 {
		t.Fatal(err)
	}
	next, err = next.WithEndpoint("[2001:0db8::1]:1234", true)
	if err != nil || next.WiFiEndpoints[1] != "[2001:db8::1]:1234" {
		t.Fatal(next.WiFiEndpoints, err)
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	if err = Save(path, next); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil || len(loaded.WiFiEndpoints) != 2 {
		t.Fatal(loaded, err)
	}
	removed, err := loaded.WithEndpoint("192.0.2.1:5555", false)
	if err != nil || len(removed.WiFiEndpoints) != 1 || len(loaded.WiFiEndpoints) != 2 {
		t.Fatal(removed.WiFiEndpoints, err)
	}
	for _, bad := range []string{"localhost:5555", "192.0.2.1:0", "192.0.2.1:65536", "192.0.2.1:+5555", "192.0.2.1:5555 123456", "192.0.2.1:5555\n", "192.0.2.1;evil:5555"} {
		if _, err := s.WithEndpoint(bad, true); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestEndpointLimitAndInvalidStoredValues(t *testing.T) {
	s := Default()
	for i := 1; i <= 32; i++ {
		s.WiFiEndpoints = append(s.WiFiEndpoints, fmt.Sprintf("192.0.2.%d:5555", i))
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.WithEndpoint("192.0.2.33:5555", true); err == nil {
		t.Fatal("無上限")
	}
	if _, err := s.WithEndpoint("192.0.2.1:5555", true); err != nil {
		t.Fatal(err)
	}
	for _, list := range [][]string{{"192.0.2.1:05555"}, {"192.0.2.1:5555", "192.0.2.1:5555"}, {"192.0.2.1:5555 123456"}} {
		s.WiFiEndpoints = list
		if err := s.Validate(); err == nil {
			t.Fatal(list)
		}
	}
}
