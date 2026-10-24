package external

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/adb"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Event struct {
	RecordDevice                                  string `json:"-"`
	RecordUser                                    int    `json:"-"`
	RecordID                                      int64  `json:"-"`
	LoggerPID                                     int
	At                                            time.Time
	Received                                      time.Time
	SourceUID                                     int
	SourcePackage, SourceQuality                  string
	Candidates                                    []string
	TargetUser                                    int
	TargetPackage, Component, Action, URI, Status string
	Truncated                                     bool
}

var linePattern = regexp.MustCompile(`^\s*(\d{9,12})\.(\d{1,9})\s+(\d+)\s+\d+\s+[IVDWEF]\s+(ActivityTaskManager|ActivityManager)\s*:\s*(.*)$`)
var startPattern = regexp.MustCompile(`^START u(\d+) \{(.*)\} from uid (\d+)(?: on display \d+)?$`)
var component = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)*)/([A-Za-z0-9_.$]+)$`)

func Parse(line string) (Event, bool) {
	var e Event
	if len(line) > 65536 {
		return e, false
	}
	m := linePattern.FindStringSubmatch(line)
	if m == nil {
		return e, false
	}
	sec, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return e, false
	}
	nano, _ := strconv.ParseInt(m[2]+strings.Repeat("0", 9-len(m[2])), 10, 64)
	e.At = time.Unix(sec, nano).UTC()
	logger, err := strconv.ParseInt(m[3], 10, 32)
	if err != nil || logger <= 0 {
		return Event{}, false
	}
	e.LoggerPID = int(logger)
	a := startPattern.FindStringSubmatch(m[5])
	if a == nil {
		return e, false
	}
	u, err := strconv.ParseInt(a[1], 10, 32)
	if err != nil || u < 0 {
		return e, false
	}
	uid, err := strconv.ParseInt(a[3], 10, 32)
	if err != nil || uid < 0 {
		return e, false
	}
	e.TargetUser = int(u)
	e.SourceUID = int(uid)
	e.Status = "request_unconfirmed"
	seen := map[string]bool{}
	for _, f := range strings.Fields(a[2]) {
		k, v, ok := strings.Cut(f, "=")
		if !ok {
			continue
		}
		if k != "act" && k != "cmp" && k != "dat" && k != "pkg" {
			continue
		}
		if seen[k] {
			return Event{}, false
		}
		seen[k] = true
		switch k {
		case "act":
			if v == "" || len(v) > 256 || strings.ContainsFunc(v, unicode.IsControl) {
				return Event{}, false
			}
			e.Action = v
		case "cmp":
			parts := component.FindStringSubmatch(v)
			if parts == nil || (!adb.Package(parts[1]) && parts[1] != "android") {
				return Event{}, false
			}
			if e.TargetPackage != "" && e.TargetPackage != parts[1] {
				return Event{}, false
			}
			e.Component = v
			e.TargetPackage = parts[1]
		case "pkg":
			if !adb.Package(v) && v != "android" {
				return Event{}, false
			}
			if e.TargetPackage != "" && e.TargetPackage != v {
				return Event{}, false
			}
			e.TargetPackage = v
		case "dat":
			if len(v) > 4096 || strings.ContainsFunc(v, unicode.IsControl) {
				return Event{}, false
			}
			uri, er := url.Parse(v)
			if er != nil || uri.Scheme == "" {
				return Event{}, false
			}
			e.URI = v
			e.Truncated = strings.Contains(v, "/...")
		}
	}
	return e, e.URI != "" || e.TargetPackage != ""
}

type Item struct {
	Event       Event
	Fingerprint string
}
type Cursor struct {
	previous    map[string]int
	Last        time.Time
	initialized bool
}

func (c *Cursor) Baseline(raw string) error { _, _, e := c.Read(raw); return e }
func (c *Cursor) Read(raw string) ([]Item, bool, error) {
	if len(raw) > 512<<10 {
		return nil, false, fmt.Errorf("logcat 讀取超過上限")
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	if len(lines) > 2200 {
		return nil, false, fmt.Errorf("logcat 列數超過上限")
	}
	counts := map[string]int{}
	var out []Item
	var newest, oldest time.Time
	for _, line := range lines {
		if len(line) > 65536 {
			return nil, false, fmt.Errorf("logcat 單列超過上限")
		}
		ev, ok := Parse(line)
		if !ok {
			continue
		}
		if oldest.IsZero() || ev.At.Before(oldest) {
			oldest = ev.At
		}
		if ev.At.After(newest) {
			newest = ev.At
		}
		h := sha256.Sum256([]byte(line))
		key := hex.EncodeToString(h[:])
		counts[key]++
		if c.initialized && counts[key] > c.previous[key] && !ev.At.Before(c.Last) {
			out = append(out, Item{ev, fmt.Sprintf("%s/%d", key, counts[key])})
		}
	}
	gap := !c.Last.IsZero() && !oldest.IsZero() && oldest.After(c.Last)
	if !newest.IsZero() && !c.Last.IsZero() && newest.Before(c.Last) {
		c.previous = counts
		c.Last = newest
		return nil, true, fmt.Errorf("手機日誌時間回退，請重新開始追蹤")
	}
	if !newest.IsZero() {
		c.Last = newest
	}
	c.previous = counts
	c.initialized = true
	return out, gap, nil
}
func MaskURI(raw string) string {
	if raw == "" {
		return "未提供網址"
	}
	u, e := url.Parse(raw)
	if e != nil {
		return "連結內容已遮蔽"
	}
	if u.Scheme == "http" || u.Scheme == "https" {
		return u.Scheme + "://" + u.Host + "/…"
	}
	return u.Scheme + ":…"
}
