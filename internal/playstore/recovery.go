package playstore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bestpika/go-adb-ui/internal/config"
)

const Package = "com.android.vending"

type State struct {
	Device, Session, Install                                         string
	User, Enabled                                                    int
	Installed, Usable, ForegroundKnown, Foreground, DefaultSupported bool
	Hidden, Suspended                                                bool
	Installation                                                     Installation
}
type Backend interface {
	Inspect(context.Context) (State, error)
	Set(context.Context, int) error
}
type Records interface {
	Put(context.Context, string, string, any) error
}
type Operation struct {
	Origin                                             string `json:",omitempty"`
	Format                                             int
	ID, Device, Session, Install, Game, Status, Detail string
	User, Original                                     int
	At                                                 time.Time
	Action                                             string       `json:",omitempty"`
	Installation                                       Installation `json:",omitzero"`
}
type envelope struct {
	Data   json.RawMessage
	SHA256 string
}
type Service struct {
	Directory string
	Records   Records
	mu        sync.Mutex
}

func NewID() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b[:])
}
func valid(v Operation) bool {
	if v.Origin != "" && (v.Origin != "independent" || v.Game != "") {
		return false
	}
	status := v.Status == "prepared" || v.Status == "unknown" || v.Status == "disabled" || v.Status == "restoring" || Closed(v)
	original := v.Action == "" && (v.Original == 0 || v.Original == 1)
	if v.Action == "enable" && v.Independent() {
		original = v.Original >= 2 && v.Original <= 4
		status = v.Status == "prepared" || v.Status == "unknown" || v.Status == "enabled" || v.Status == "aborted"
	}
	return status && original && v.Format == 1 && len(v.ID) == 32 && isHex(v.ID) && v.Device != "" && v.Install != "" && v.Session != "" && v.User >= 0 && !v.At.IsZero()
}
func Closed(v Operation) bool {
	return v.Status == "restored" || v.Status == "aborted" || v.Status == "enabled"
}

// RequiresRecovery separates an intentional manual disable from unfinished work.
func (v Operation) RequiresRecovery() bool {
	return !Closed(v) && !(v.Independent() && v.Status == "disabled")
}

func (v Operation) GameLinked() bool { return v.Origin == "" && v.Game != "" }
func isHex(s string) bool            { _, e := hex.DecodeString(s); return e == nil }
func (s *Service) path(id string) (string, error) {
	if len(id) != 32 || !isHex(id) {
		return "", fmt.Errorf("復原 ID 無效")
	}
	return filepath.Join(s.Directory, id+".json"), nil
}
func (s *Service) file(v Operation) error {
	if !valid(v) {
		return fmt.Errorf("復原內容不足")
	}
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	hash := sha256.Sum256(b)
	wrapped, e := json.Marshal(envelope{Data: b, SHA256: hex.EncodeToString(hash[:])})
	if e != nil {
		return e
	}
	p, e := s.path(v.ID)
	if e != nil {
		return e
	}
	return config.AtomicWrite(p, append(wrapped, '\n'))
}
func (s *Service) save(ctx context.Context, v Operation) error {
	if s.Records == nil {
		return fmt.Errorf("稽核儲存不可用")
	}
	if e := s.Records.Put(ctx, "store-operation", v.ID, v); e != nil {
		return e
	}
	return s.file(v)
}
func (s *Service) Load() ([]Operation, error) {
	entries, e := os.ReadDir(s.Directory)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if len(entries) > 10000 {
		return nil, fmt.Errorf("復原目錄項目過多")
	}
	var out []Operation
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		p := filepath.Join(s.Directory, entry.Name())
		f, e := os.Open(p)
		if e != nil {
			return nil, e
		}
		st, e := f.Stat()
		if e != nil || st.Size() > 64<<10 {
			f.Close()
			return nil, fmt.Errorf("復原檔過大或不可讀")
		}
		b := make([]byte, st.Size())
		_, e = f.ReadAt(b, 0)
		f.Close()
		if e != nil && len(b) > 0 {
			return nil, e
		}
		var env envelope
		if e = json.Unmarshal(b, &env); e != nil {
			return nil, fmt.Errorf("復原檔損毀：%s", entry.Name())
		}
		hash := sha256.Sum256(env.Data)
		if env.SHA256 != hex.EncodeToString(hash[:]) {
			return nil, fmt.Errorf("復原校驗失敗：%s", entry.Name())
		}
		var v Operation
		if e = json.Unmarshal(env.Data, &v); e != nil || !valid(v) || entry.Name() != v.ID+".json" {
			return nil, fmt.Errorf("復原欄位無效：%s", entry.Name())
		}
		out = append(out, v)
	}
	return out, nil
}
func same(a State, v Operation, session bool) bool {
	return a.Device == v.Device && a.User == v.User && a.Install == v.Install && a.Installed && (!session || a.Session == v.Session)
}

// Disable requires a per-session explicit consent supplied by the UI, not saved settings.
func (s *Service) Disable(ctx context.Context, b Backend, game string, consent bool) (Operation, error) {
	if game == "" {
		return Operation{}, fmt.Errorf("缺少當次遊戲授權")
	}
	return s.disable(ctx, b, game, "", consent)
}

func (s *Service) DisableIndependent(ctx context.Context, b Backend, consent bool) (Operation, error) {
	return s.disable(ctx, b, "", "independent", consent)
}

func (v Operation) Independent() bool { return v.Origin == "independent" }

func (s *Service) disable(ctx context.Context, b Backend, game, origin string, consent bool) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var v Operation
	if !consent {
		return v, fmt.Errorf("缺少當次商店授權")
	}
	pending, e := s.reconcile(ctx)
	if e != nil {
		return v, e
	}
	a, e := b.Inspect(ctx)
	if e != nil {
		return v, e
	}
	if a.Device == "" || a.Session == "" || a.Install == "" || !a.Installed || !a.Usable || !a.ForegroundKnown || a.Foreground || !a.DefaultSupported || (a.Enabled != 0 && a.Enabled != 1) {
		return v, fmt.Errorf("商店能力、原始狀態或前景檢查未通過")
	}
	for _, p := range pending {
		if p.Device == a.Device && p.User == a.User && !Closed(p) {
			return v, fmt.Errorf("已有未結案復原")
		}
	}
	v = Operation{Format: 1, ID: NewID(), Device: a.Device, Session: a.Session, Install: a.Install, Game: game, Origin: origin, Status: "prepared", User: a.User, Original: a.Enabled, At: time.Now().UTC(), Installation: a.Installation}
	if e = s.save(ctx, v); e != nil {
		return v, e
	}
	a, e = b.Inspect(ctx)
	if e != nil || !same(a, v, true) || a.Enabled != v.Original || !a.Usable || !a.ForegroundKnown || a.Foreground || !a.DefaultSupported {
		v.Status = "aborted"
		v.Detail = "派發前檢查失敗"
		saveErr := s.save(ctx, v)
		if saveErr != nil {
			return v, saveErr
		}
		return v, fmt.Errorf("派發前狀態改變")
	}
	v.Status = "unknown"
	if e = s.save(ctx, v); e != nil {
		return v, e
	}
	if e = ctx.Err(); e != nil {
		return v, e
	}
	e = b.Set(ctx, 3)
	if e != nil {
		v.Detail = "停用結果不明，禁止重送"
		_ = s.saveResult(ctx, v)
		return v, e
	}
	a, e = b.Inspect(ctx)
	if e != nil || !same(a, v, true) || a.Enabled != 3 {
		v.Detail = "停用後無法核對"
		_ = s.saveResult(ctx, v)
		return v, fmt.Errorf("停用後結果不明")
	}
	v.Status = "disabled"
	return v, s.saveResult(ctx, v)
}

// Restore also supports a broken database: the independent file must be writable first.
func (s *Service) Restore(ctx context.Context, b Backend, v Operation, consent bool) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !consent || !valid(v) || v.Action != "" || Closed(v) {
		return v, fmt.Errorf("缺少有效復原授權或待復原紀錄")
	}
	a, e := b.Inspect(ctx)
	if e != nil {
		return v, e
	}
	if !same(a, v, false) {
		return v, fmt.Errorf("裝置、使用者或安裝身分不同")
	}
	if a.Enabled == v.Original {
		v.Status = "restored"
		v.Detail = "核對已為原值"
		if s.Records != nil {
			return v, s.save(ctx, v)
		}
		return v, s.file(v)
	}
	if a.Enabled != 3 || a.Foreground || !a.ForegroundKnown || (v.Original == 0 && !a.DefaultSupported) {
		return v, fmt.Errorf("商店有外部變更或能力不足，不覆寫")
	}
	v.Status = "restoring"
	v.Detail = "已保存本次精確還原嘗試"
	if e = s.file(v); e != nil {
		return v, e
	}
	if s.Records != nil {
		if e = s.Records.Put(ctx, "store-operation", v.ID, v); e != nil {
			return v, e
		}
	}
	a, e = b.Inspect(ctx)
	if e != nil || !same(a, v, false) || a.Enabled != 3 || !a.ForegroundKnown || a.Foreground || (v.Original == 0 && !a.DefaultSupported) {
		return v, fmt.Errorf("還原前狀態改變")
	}
	if e = ctx.Err(); e != nil {
		return v, e
	}
	if e = b.Set(ctx, v.Original); e != nil {
		return v, e
	}
	a, e = b.Inspect(ctx)
	if e != nil || !same(a, v, false) || a.Enabled != v.Original {
		return v, fmt.Errorf("還原後核對失敗")
	}
	v.Status = "restored"
	v.Detail = "精確還原並核對"
	if s.Records != nil {
		return v, s.saveResult(ctx, v)
	}
	return v, s.file(v)
}
func (s *Service) saveResult(ctx context.Context, v Operation) error {
	deadline := time.Now().Add(5 * time.Second)
	if parent, ok := ctx.Deadline(); ok && parent.Before(deadline) {
		deadline = parent
	}
	ctx, cancel := context.WithDeadline(context.WithoutCancel(ctx), deadline)
	defer cancel()
	return s.save(ctx, v)
}
func Summary(v Operation) string {
	origin := "遊戲連動：" + v.Game
	if v.Independent() {
		origin = "獨立商店控制"
	}
	if v.Action == "enable" {
		origin += "；明確設為啟用，不是原值還原。結果未知僅唯讀核對，不自動重送，也不將原停用值用於復原"
	}
	return fmt.Sprintf("操作：%s\r\n來源：%s\r\n裝置：%s\r\nAndroid 使用者：%d\r\n套件：%s\r\n原始 enabled 值：%d\r\n狀態：%s\r\n未核對身分與安裝狀態前請勿執行還原。\r\n", v.ID, origin, v.Device, v.User, Package, v.Original, v.Status)
}
