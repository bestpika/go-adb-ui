package config

import (
	"fmt"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

func validateEndpoints(endpoints []string) error {
	if len(endpoints) > 32 {
		return fmt.Errorf("最多記憶 32 個 Wi-Fi 連線端點")
	}
	seen := map[string]bool{}
	for _, endpoint := range endpoints {
		canonical, err := adb.CanonicalEndpoint(endpoint)
		if err != nil || canonical != endpoint || seen[canonical] {
			return fmt.Errorf("Wi-Fi 連線端點無效、未正規化或重複")
		}
		seen[canonical] = true
	}
	return nil
}

// WithEndpoint only changes the local connection-address list. It neither
// connects to a device nor stores pairing secrets or device identity.
func (s Settings) WithEndpoint(endpoint string, remember bool) (Settings, error) {
	canonical, err := adb.CanonicalEndpoint(endpoint)
	if err != nil {
		return s, err
	}
	next := s
	next.WiFiEndpoints = make([]string, 0, len(s.WiFiEndpoints)+1)
	for _, old := range s.WiFiEndpoints {
		if old != canonical {
			next.WiFiEndpoints = append(next.WiFiEndpoints, old)
		}
	}
	if remember {
		next.WiFiEndpoints = append(next.WiFiEndpoints, canonical)
	}
	return next, next.Validate()
}
