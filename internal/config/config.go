package config

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	GitHubRepo, GitHubFile string
	ADB                    string
	ToolsDirectory         string
	Dark                   bool
	Theme                  string
	PlayConsent            bool
	AutoPlayNames          bool
	OverviewSeconds        int
	RankingSeconds         int
	AppSeconds             int
	RetentionDays          int
	HistoryBytes           int64
	Devices                []string
	WiFiEndpoints          []string
	Tracked                map[string][]string
	Protected              map[string][]string
	ControlLists           map[string][]string
	Aliases                map[string]string
	LocalizedAliases       map[string]string
	Rules                  map[string]Rules
	Safety                 Safety
}

// Clone 複製設定及其巢狀集合，不驗證或改寫內容。
func (s Settings) Clone() Settings {
	s.Devices = slices.Clone(s.Devices)
	s.WiFiEndpoints = slices.Clone(s.WiFiEndpoints)
	s.Tracked = maps.Clone(s.Tracked)
	for key, packages := range s.Tracked {
		s.Tracked[key] = slices.Clone(packages)
	}
	s.Protected = maps.Clone(s.Protected)
	for key, packages := range s.Protected {
		s.Protected[key] = slices.Clone(packages)
	}
	s.ControlLists = maps.Clone(s.ControlLists)
	for key, packages := range s.ControlLists {
		s.ControlLists[key] = slices.Clone(packages)
	}
	s.Aliases = maps.Clone(s.Aliases)
	s.LocalizedAliases = maps.Clone(s.LocalizedAliases)
	s.Rules = maps.Clone(s.Rules)
	for key, rules := range s.Rules {
		rules.Allowed = slices.Clone(rules.Allowed)
		rules.Thresholds = maps.Clone(rules.Thresholds)
		s.Rules[key] = rules
	}
	return s
}

func Default() Settings {
	return Settings{Theme: ThemeSystem, OverviewSeconds: 5, RankingSeconds: 30, AppSeconds: 10, RetentionDays: 7, HistoryBytes: 1 << 30, Tracked: map[string][]string{}, Protected: map[string][]string{}, ControlLists: map[string][]string{}, Aliases: map[string]string{}, LocalizedAliases: map[string]string{}, Rules: map[string]Rules{}, Safety: DefaultSafety()}
}
func (s Settings) Validate() error {
	if _, err := s.ToolDirectory(); err != nil {
		return err
	}
	if !ValidTheme(s.Theme) {
		return fmt.Errorf("無效的介面主題")
	}
	if s.OverviewSeconds < 5 || s.OverviewSeconds > 3600 || s.RankingSeconds < 30 || s.RankingSeconds > 3600 || s.AppSeconds < 10 || s.AppSeconds > 3600 || s.RetentionDays < 1 || s.RetentionDays > 3650 || s.HistoryBytes < 16<<20 || s.HistoryBytes > 1<<40 {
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
	if len(s.ControlLists) > 1000 {
		return fmt.Errorf("批次清單裝置範圍過多")
	}
	for scope, packages := range s.ControlLists {
		if !deviceScope.MatchString(scope) || len(packages) > 128 {
			return fmt.Errorf("批次清單範圍無效或超過 128 個 App")
		}
		seen := map[string]bool{}
		for _, p := range packages {
			if !adb.Package(p) || seen[p] {
				return fmt.Errorf("批次清單套件無效或重複")
			}
			seen[p] = true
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
	// A saved legacy Dark value is an explicit preference, including false.
	var theme struct {
		Theme *string
		Dark  *bool
	}
	if err = json.Unmarshal(b, &theme); err != nil {
		return s, err
	}
	if theme.Theme == nil && theme.Dark != nil {
		s.Theme = ThemeLight
		if *theme.Dark {
			s.Theme = ThemeDark
		}
	}
	if s.Tracked == nil {
		s.Tracked = map[string][]string{}
	}
	if s.Protected == nil {
		s.Protected = map[string][]string{}
	}
	if s.ControlLists == nil {
		s.ControlLists = map[string][]string{}
	}
	if s.Aliases == nil {
		s.Aliases = map[string]string{}
	}
	if s.LocalizedAliases == nil {
		s.LocalizedAliases = map[string]string{}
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
	if len(b)+1 > 1<<20 {
		return fmt.Errorf("設定檔過大，未保存；請減少批次清單或其他設定")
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
