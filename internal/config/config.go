package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

type Rules struct {
	Allowed    []string
	Thresholds map[string]int64
	Low        bool
}

var deviceScope = regexp.MustCompile(`^[0-9a-f]{32}/(?:0|[1-9][0-9]{0,8})$`)

type Settings struct {
	ADB             string
	AAPT2           string
	Dark            bool
	PlayConsent     bool
	OverviewSeconds int
	RankingSeconds  int
	AppSeconds      int
	RetentionDays   int
	HistoryBytes    int64
	APKBytes        int64
	APKSeconds      int
	Devices         []string
	WiFiEndpoints   []string
	Tracked         map[string][]string
	Protected       map[string][]string
	Aliases         map[string]string
	Rules           map[string]Rules
	Safety          Safety
}

func Default() Settings {
	return Settings{OverviewSeconds: 5, RankingSeconds: 30, AppSeconds: 10, RetentionDays: 7, HistoryBytes: 1 << 30, APKBytes: 512 << 20, APKSeconds: 60, Tracked: map[string][]string{}, Protected: map[string][]string{}, Aliases: map[string]string{}, Rules: map[string]Rules{}, Safety: DefaultSafety()}
}
func (s Settings) Validate() error {
	if s.OverviewSeconds < 5 || s.OverviewSeconds > 3600 || s.RankingSeconds < 30 || s.RankingSeconds > 3600 || s.AppSeconds < 10 || s.AppSeconds > 3600 || s.RetentionDays < 1 || s.RetentionDays > 3650 || s.HistoryBytes < 16<<20 || s.HistoryBytes > 1<<40 || s.APKBytes < 1<<20 || s.APKBytes > 2<<30 || s.APKSeconds < 5 || s.APKSeconds > 300 {
		return fmt.Errorf("設定超出允許範圍")
	}
	if err := s.Safety.Validate(); err != nil {
		return err
	}
	if err := validateEndpoints(s.WiFiEndpoints); err != nil {
		return err
	}
	if len(s.Devices) > 4 {
		return fmt.Errorf("最多四台裝置")
	}
	seen := map[string]bool{}
	for _, key := range s.Devices {
		if !deviceScope.MatchString(key) || seen[key] {
			return fmt.Errorf("記憶裝置識別無效或重複")
		}
		seen[key] = true
	}
	for _, r := range s.Rules {
		if len(r.Allowed) > 100 || len(r.Thresholds) > 100 {
			return fmt.Errorf("每台規則最多 100 個套件")
		}
		for _, p := range r.Allowed {
			if !adb.Package(p) {
				return fmt.Errorf("允許清單套件無效")
			}
		}
		for p, n := range r.Thresholds {
			if !adb.Package(p) || n < 0 || n > 1<<40 {
				return fmt.Errorf("App 門檻無效")
			}
		}
	}
	return nil
}
func Directory() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "", fmt.Errorf("缺少 LOCALAPPDATA")
	}
	return filepath.Join(base, "GoAdbUI"), nil
}
func Load(path string) (Settings, error) {
	s := Default()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if len(b) > 1<<20 {
		return s, fmt.Errorf("設定檔過大")
	}
	if err = json.Unmarshal(b, &s); err != nil {
		return s, err
	}
	if s.Tracked == nil {
		s.Tracked = map[string][]string{}
	}
	if s.Protected == nil {
		s.Protected = map[string][]string{}
	}
	if s.Aliases == nil {
		s.Aliases = map[string]string{}
	}
	if s.Rules == nil {
		s.Rules = map[string]Rules{}
	}
	return s, s.Validate()
}
func Save(path string, s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return AtomicWrite(path, append(b, '\n'))
}

// AtomicWrite uses a same-directory, flushed temporary file and atomic replacement.
func AtomicWrite(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return replace(name, path)
}
func Period(n int) time.Duration { return time.Duration(n) * time.Second }
