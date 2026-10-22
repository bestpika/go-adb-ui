package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
)

type Marker struct {
	At           time.Time
	Kind, Detail string
}
type Session struct {
	ID, Device, Connection, Package, Status string
	User                                    int
	Started, Ended                          time.Time
	Markers                                 []Marker
	ForegroundAt, ProcessesAt               time.Time
	ForegroundKnown, ProcessesKnown         bool
	Foreground, Processes                   []string
}
type Block struct {
	At     time.Time
	Reason string
}
type State struct {
	Device  string
	User    int
	Current *Session
	Blocks  map[string]Block
}
type Repository interface {
	PutRecords(context.Context, []store.Record) error
	ListRecords(context.Context, string, int) (map[string]json.RawMessage, error)
}
type Service struct {
	mu     sync.Mutex
	repo   Repository
	states map[string]State
	fault  error
}

func Key(device string, user int) string { return fmt.Sprintf("%s/%d", device, user) }

func Open(ctx context.Context, repo Repository) (*Service, error) {
	raw, err := repo.ListRecords(ctx, "game_state", 10000)
	if err != nil {
		return nil, err
	}
	s := &Service{repo: repo, states: map[string]State{}}
	for k, b := range raw {
		var v State
		if err = json.Unmarshal(b, &v); err != nil {
			return nil, err
		}
		if v.Device == "" || v.User < 0 || k != Key(v.Device, v.User) {
			return nil, fmt.Errorf("遊戲狀態身分無效")
		}
		if v.Blocks == nil {
			v.Blocks = map[string]Block{}
		}
		if v.Current != nil {
			c := v.Current
			if c.ID == "" || c.Device != v.Device || c.User != v.User || !adb.Package(c.Package) || c.Connection == "" || c.Started.IsZero() || (c.Status != "active" && c.Status != "interrupted" && c.Status != "ended") {
				return nil, fmt.Errorf("遊戲工作階段損毀")
			}
			if c.Status == "active" {
				c.Status, c.Ended = "interrupted", time.Now()
				c.Markers = append(c.Markers, Marker{At: c.Ended, Kind: "interrupted", Detail: "程式重新啟動，不恢復副作用授權"})
				if err = s.persist(ctx, v); err != nil {
					return nil, err
				}
			}
		}
		s.states[k] = v
	}
	return s, nil
}
func clone(v State) State {
	blocks := map[string]Block{}
	for p, b := range v.Blocks {
		blocks[p] = b
	}
	v.Blocks = blocks
	if v.Current != nil {
		c := *v.Current
		c.Markers = append([]Marker(nil), c.Markers...)
		c.Foreground = append([]string(nil), c.Foreground...)
		c.Processes = append([]string(nil), c.Processes...)
		v.Current = &c
	}
	return v
}
func (s *Service) Snapshot() []State {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]State, 0, len(s.states))
	for _, v := range s.states {
		out = append(out, clone(v))
	}
	sort.Slice(out, func(i, j int) bool { return Key(out[i].Device, out[i].User) < Key(out[j].Device, out[j].User) })
	return out
}
func (s *Service) persist(ctx context.Context, v State) error {
	return s.persistState(ctx, v, false)
}

// Only best-effort observations may fail transiently without poisoning future
// lifecycle writes. Consent, reward protection and lifecycle changes retain the
// fail-closed latch, even when their own write is canceled.
func (s *Service) persistState(ctx context.Context, v State, observation bool) error {
	if s.fault != nil {
		return fmt.Errorf("遊戲紀錄寫入失敗，請重新啟動並檢查：%w", s.fault)
	}
	r := []store.Record{{Kind: "game_state", Key: Key(v.Device, v.User), Value: v}}
	if v.Current != nil {
		r = append(r, store.Record{Kind: "game_session", Key: v.Current.ID, Value: v.Current})
	}
	if err := s.repo.PutRecords(ctx, r); err != nil {
		if !observation || !transientObservation(err) {
			s.fault = err
		}
		return err
	}
	return nil
}

func transientObservation(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, store.ErrQueueFull) || store.Busy(err)
}
func (s *Service) Start(ctx context.Context, device string, user int, connection, pkg string) error {
	if device == "" || user < 0 || connection == "" || !adb.Package(pkg) {
		return fmt.Errorf("遊戲身分無效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v := clone(s.states[Key(device, user)])
	if v.Current != nil && v.Current.Status == "active" {
		return fmt.Errorf("請先結束目前遊戲工作階段")
	}
	v.Device, v.User = device, user
	v.Current = &Session{ID: playstore.NewID(), Device: device, User: user, Connection: connection, Package: pkg, Status: "active", Started: time.Now()}
	if err := s.persist(ctx, v); err != nil {
		return err
	}
	s.states[Key(device, user)] = v
	return nil
}
func (s *Service) Mark(ctx context.Context, device string, user int, connection, kind, detail string) error {
	if kind != "ad" && kind != "restart" && kind != "reward-ok" && kind != "reward-failed" && kind != "store-transition" && kind != "process-change" && kind != "exit-reason" {
		return fmt.Errorf("不支援的遊戲標記")
	}
	if len(detail) > 4096 {
		return fmt.Errorf("標記內容過長")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := Key(device, user)
	v := clone(s.states[k])
	if v.Current == nil || v.Current.Status != "active" || v.Current.Connection != connection {
		return fmt.Errorf("沒有這次連線的進行中遊戲")
	}
	if len(v.Current.Markers) >= 10000 {
		return fmt.Errorf("標記達安全上限，請結束此工作階段")
	}
	now := time.Now()
	v.Current.Markers = append(v.Current.Markers, Marker{At: now, Kind: kind, Detail: detail})
	if kind == "reward-failed" {
		v.Blocks[v.Current.Package] = Block{At: now, Reason: "使用者回報領獎異常；不自動判定原因或重試"}
	}
	if err := s.persist(ctx, v); err != nil {
		return err
	}
	s.states[k] = v
	return nil
}
func (s *Service) End(ctx context.Context, device string, user int, connection string, interrupted bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := Key(device, user)
	v := clone(s.states[k])
	if v.Current == nil || v.Current.Status != "active" || v.Current.Connection != connection {
		return nil
	}
	v.Current.Status = "ended"
	if interrupted {
		v.Current.Status = "interrupted"
	}
	v.Current.Ended = time.Now()
	if err := s.persist(ctx, v); err != nil {
		return err
	}
	s.states[k] = v
	return nil
}
func (s *Service) ResetBlock(ctx context.Context, device string, user int, pkg string, confirmed bool) error {
	if !confirmed || !adb.Package(pkg) {
		return fmt.Errorf("重設領獎保護須明確確認")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := Key(device, user)
	v := clone(s.states[k])
	if v.Device == "" {
		return fmt.Errorf("找不到此裝置的遊戲紀錄")
	}
	if v.Current != nil && v.Current.Status == "active" {
		return fmt.Errorf("請先結束遊戲再重設；下一次仍須另行同意")
	}
	delete(v.Blocks, pkg)
	if err := s.persist(ctx, v); err != nil {
		return err
	}
	s.states[k] = v
	return nil
}
