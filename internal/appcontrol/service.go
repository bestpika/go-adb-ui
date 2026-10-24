package appcontrol

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/config"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

type State struct {
	Device, Session, Install string
	User, Enabled            int
}
type Backend interface {
	Inspect(context.Context, string) (State, error)
	Set(context.Context, string, int) error
}
type Records interface {
	Put(context.Context, string, string, any) error
	ListRecords(context.Context, string, int) (map[string]json.RawMessage, error)
}
type Operation struct {
	Format                                        int
	ID, Device, Session, Package, Install, Status string
	User, Original                                int
	At                                            time.Time
	Action                                        string `json:",omitempty"`
}
type envelope struct {
	Operation Operation
	SHA256    string
}
type Service struct {
	Directory string
	Records   Records
	mu        sync.Mutex
}

var operationID = regexp.MustCompile(`^[a-f0-9]{32}$`)

func valid(o Operation) bool {
	original := o.Action == "" && (o.Original == 0 || o.Original == 1) || o.Action == "enable" && o.Original >= 2 && o.Original <= 4
	status := o.Status == "prepared" || o.Status == "unknown" || o.Action == "" && (o.Status == "disabled" || o.Status == "restoring" || o.Status == "restored") || o.Action == "enable" && (o.Status == "enabled" || o.Status == "aborted")
	return o.Format == 1 && operationID.MatchString(o.ID) && o.Device != "" && o.Session != "" && o.Install != "" && adb.Package(o.Package) && o.User >= 0 && original && !o.At.IsZero() && status
}
func evidence(a, b Operation) bool { a.Status = ""; b.Status = ""; return a == b }
func (s *Service) save(ctx context.Context, o Operation) error {
	if !valid(o) || s.Records == nil {
		return fmt.Errorf("App 停用證據無效或資料庫不可用")
	}
	if e := s.Records.Put(ctx, "app-control", o.ID, o); e != nil {
		return e
	}
	b, _ := json.Marshal(o)
	h := sha256.Sum256(b)
	out, _ := json.Marshal(envelope{o, hex.EncodeToString(h[:])})
	if e := os.MkdirAll(s.Directory, 0700); e != nil {
		return e
	}
	return config.AtomicWrite(filepath.Join(s.Directory, o.ID+".json"), out)
}
func (s *Service) Reconcile(ctx context.Context) ([]Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(ctx)
}
func (s *Service) load(ctx context.Context) ([]Operation, error) {
	if s.Records == nil {
		return nil, fmt.Errorf("App 停用資料庫不可用")
	}
	rs, e := s.Records.ListRecords(ctx, "app-control", 10000)
	if e != nil {
		return nil, e
	}
	m := map[string]Operation{}
	files := map[string]bool{}
	repair := map[string]bool{}
	for key, raw := range rs {
		var o Operation
		if json.Unmarshal(raw, &o) != nil || !valid(o) || key != o.ID {
			return nil, fmt.Errorf("App 停用資料庫證據無效")
		}
		m[o.ID] = o
	}
	entries, e := os.ReadDir(s.Directory)
	if os.IsNotExist(e) {
		entries = nil
	} else if e != nil {
		return nil, e
	}
	if len(entries) > 10000 {
		return nil, fmt.Errorf("App 停用紀錄過多")
	}
	for _, v := range entries {
		if v.IsDir() || filepath.Ext(v.Name()) != ".json" {
			continue
		}
		info, e := os.Lstat(filepath.Join(s.Directory, v.Name()))
		if e != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
			return nil, fmt.Errorf("App 停用證據檔無效")
		}
		f, e := os.Open(filepath.Join(s.Directory, v.Name()))
		if e != nil {
			return nil, fmt.Errorf("App 停用證據不可讀")
		}
		b, e := io.ReadAll(io.LimitReader(f, 65537))
		f.Close()
		if len(b) > 65536 {
			return nil, fmt.Errorf("App 停用證據超過上限")
		}
		var env envelope
		if e != nil || json.Unmarshal(b, &env) != nil || !valid(env.Operation) || v.Name() != env.Operation.ID+".json" {
			return nil, fmt.Errorf("App 停用證據無效")
		}
		raw, _ := json.Marshal(env.Operation)
		h := sha256.Sum256(raw)
		if hex.EncodeToString(h[:]) != env.SHA256 {
			return nil, fmt.Errorf("App 停用證據校驗失敗")
		}
		o := env.Operation
		files[o.ID] = true
		if old, ok := m[o.ID]; ok {
			if !evidence(old, o) {
				return nil, fmt.Errorf("App 停用原始證據衝突")
			}
			if old.Status != o.Status {
				o.Status = "unknown"
				repair[o.ID] = true
			}
		} else {
			repair[o.ID] = true
		}
		m[o.ID] = o
	}
	var out []Operation
	for _, o := range m {
		if repair[o.ID] || !files[o.ID] {
			if e = s.save(ctx, o); e != nil {
				return nil, e
			}
		}
		out = append(out, o)
	}
	return out, nil
}
func (s *Service) Disable(ctx context.Context, b Backend, pkg string, consent bool) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var o Operation
	if !consent {
		return o, fmt.Errorf("缺少本次 App 停用同意")
	}
	all, e := s.load(ctx)
	if e != nil {
		return o, e
	}
	st, e := b.Inspect(ctx, pkg)
	if e != nil {
		return o, e
	}
	if st.Enabled != 0 && st.Enabled != 1 {
		return o, fmt.Errorf("目標並非原本可用的 App")
	}
	for _, v := range all {
		if v.Device == st.Device && v.User == st.User && v.Package == pkg && !v.Closed() {
			return o, fmt.Errorf("此 App 已有停用或未確認的責任紀錄，請先核對還原")
		}
	}
	var id [16]byte
	if _, e = rand.Read(id[:]); e != nil {
		return o, e
	}
	o = Operation{Format: 1, ID: hex.EncodeToString(id[:]), Device: st.Device, Session: st.Session, Package: pkg, Install: st.Install, Status: "prepared", User: st.User, Original: st.Enabled, At: time.Now().UTC()}
	if e = s.save(ctx, o); e != nil {
		return o, e
	}
	again, e := b.Inspect(ctx, pkg)
	if e != nil || again != st {
		if e == nil {
			e = fmt.Errorf("App 狀態已變更")
		}
		return o, e
	}
	o.Status = "unknown"
	if e = s.save(ctx, o); e != nil {
		return o, e
	}
	if e = b.Set(ctx, pkg, 3); e != nil {
		return o, e
	}
	after, e := b.Inspect(ctx, pkg)
	if e != nil {
		return o, e
	}
	if after.Device != o.Device || after.User != o.User || after.Install != o.Install || after.Session != o.Session || after.Enabled != 3 {
		return o, fmt.Errorf("App 停用結果未知，禁止自動重送")
	}
	o.Status = "disabled"
	return o, s.save(ctx, o)
}
func (s *Service) Restore(ctx context.Context, b Backend, id string, consent bool) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var o Operation
	if !consent || !operationID.MatchString(id) {
		return o, fmt.Errorf("缺少本次還原同意")
	}
	all, e := s.load(ctx)
	if e != nil {
		return o, e
	}
	for _, v := range all {
		if v.ID == id {
			o = v
			break
		}
	}
	if o.ID == "" || o.Status == "restored" || o.Action != "" {
		return o, fmt.Errorf("App 還原紀錄不存在或已結案")
	}
	st, e := b.Inspect(ctx, o.Package)
	if e != nil {
		return o, e
	}
	if st.Device != o.Device || st.User != o.User || st.Install != o.Install {
		return o, fmt.Errorf("App 裝置、使用者或安裝已變更")
	}
	if st.Enabled == o.Original {
		o.Status = "restored"
		return o, s.save(ctx, o)
	}
	if st.Enabled != 3 {
		return o, fmt.Errorf("App 已被外部變更，不覆寫其設定")
	}
	o.Status = "restoring"
	if e = s.save(ctx, o); e != nil {
		return o, e
	}
	again, e := b.Inspect(ctx, o.Package)
	if e != nil || again != st {
		if e == nil {
			e = fmt.Errorf("App 還原前狀態已變更")
		}
		return o, e
	}
	if e = b.Set(ctx, o.Package, o.Original); e != nil {
		return o, e
	}
	after, e := b.Inspect(ctx, o.Package)
	if e != nil {
		return o, e
	}
	if after.Device != o.Device || after.User != o.User || after.Install != o.Install || after.Session != st.Session || after.Enabled != o.Original {
		return o, fmt.Errorf("App 還原結果未知，禁止自動重送")
	}
	o.Status = "restored"
	return o, s.save(ctx, o)
}

// Enable is an explicit state change for an externally disabled app, never a
// guessed restoration. Both the prior value and intent are durable before Set.
func (s *Service) Enable(ctx context.Context, b Backend, pkg string, consent bool) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var o Operation
	if !consent {
		return o, fmt.Errorf("缺少本次啟用同意")
	}
	all, err := s.load(ctx)
	if err != nil {
		return o, err
	}
	st, err := b.Inspect(ctx, pkg)
	if err != nil {
		return o, err
	}
	if st.Enabled < 2 || st.Enabled > 4 {
		return o, fmt.Errorf("目標不是可核對的已停用 App")
	}
	for _, prior := range all {
		if prior.Device == st.Device && prior.User == st.User && prior.Package == pkg && !prior.Closed() {
			return o, fmt.Errorf("此 App 已有未結案紀錄，請先核對原值或未知結果")
		}
	}
	var id [16]byte
	if _, err = rand.Read(id[:]); err != nil {
		return o, err
	}
	o = Operation{Format: 1, ID: hex.EncodeToString(id[:]), Device: st.Device, Session: st.Session, Package: pkg, Install: st.Install, Status: "prepared", User: st.User, Original: st.Enabled, At: time.Now().UTC(), Action: "enable"}
	if err = s.save(ctx, o); err != nil {
		return o, err
	}
	again, err := b.Inspect(ctx, pkg)
	if err != nil || again != st {
		if err == nil {
			err = fmt.Errorf("App 狀態已變更")
		}
		return o, err
	}
	o.Status = "unknown"
	if err = s.save(ctx, o); err != nil {
		return o, err
	}
	if err = b.Set(ctx, pkg, 1); err != nil {
		return o, err
	}
	after, err := b.Inspect(ctx, pkg)
	if err != nil {
		return o, err
	}
	want := st
	want.Enabled = 1
	if after != want {
		return o, fmt.Errorf("啟用結果未知，禁止自動重送")
	}
	o.Status = "enabled"
	return o, s.save(ctx, o)
}

func (o Operation) Closed() bool {
	return o.Status == "restored" || o.Status == "enabled" || o.Status == "aborted"
}

// CheckEnable only reads the device. An unknown result is never re-dispatched.
func (s *Service) CheckEnable(ctx context.Context, b Backend, id string, consent bool) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var o Operation
	if !consent || !operationID.MatchString(id) {
		return o, fmt.Errorf("缺少本次啟用結果核對同意")
	}
	all, err := s.load(ctx)
	if err != nil {
		return o, err
	}
	for _, v := range all {
		if v.ID == id {
			o = v
			break
		}
	}
	if o.ID == "" || o.Action != "enable" || o.Closed() {
		return o, fmt.Errorf("沒有待核對的啟用紀錄")
	}
	st, err := b.Inspect(ctx, o.Package)
	if err != nil {
		return o, err
	}
	if st.Device != o.Device || st.User != o.User || st.Install != o.Install {
		return o, fmt.Errorf("啟用結果的裝置、使用者或安裝已變更")
	}
	again, err := b.Inspect(ctx, o.Package)
	if err != nil {
		return o, err
	}
	if again != st {
		return o, fmt.Errorf("核對期間 App 狀態已變更")
	}
	switch st.Enabled {
	case 1:
		o.Status = "enabled"
	case o.Original:
		o.Status = "aborted"
	default:
		return o, fmt.Errorf("啟用結果仍無法核對，不覆寫外部狀態")
	}
	return o, s.save(ctx, o)
}
