package game

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/store"
)

type observationFaultRepository struct {
	Repository
	err error
}

func (r *observationFaultRepository) PutRecords(ctx context.Context, records []store.Record) error {
	if r.err != nil {
		return r.err
	}
	return r.Repository.PutRecords(ctx, records)
}

type observationBusy struct{}

func (observationBusy) Error() string { return "受控 BUSY" }
func (observationBusy) Code() int     { return 5 }

func TestObservationTransientFailureDoesNotBlockInterruption(t *testing.T) {
	for _, fault := range []error{context.Canceled, context.DeadlineExceeded, store.ErrQueueFull, observationBusy{}, errors.New("受控儲存故障")} {
		t.Run(fault.Error(), func(t *testing.T) {
			db, err := store.Open(filepath.Join(t.TempDir(), "history.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			r := &observationFaultRepository{Repository: db}
			s, err := Open(context.Background(), r)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Start(context.Background(), "phone", 0, "connection", "org.example.game"); err != nil {
				t.Fatal(err)
			}
			r.err = fault
			if err := s.Observe(context.Background(), "phone", 0, "connection", Observation{At: time.Now(), ForegroundChecked: true, ForegroundKnown: true, Foreground: []string{"org.example.game"}}); !errors.Is(err, fault) {
				t.Fatal("未回報未保存的觀察", err)
			}
			if len(s.Snapshot()[0].Current.Markers) != 0 {
				t.Fatal("未保存的觀察被套用至記憶體")
			}
			r.err = nil
			err = s.End(context.Background(), "phone", 0, "connection", true)
			if transientObservation(fault) {
				if err != nil || s.Snapshot()[0].Current.Status != "interrupted" {
					t.Fatal("暫時觀察失敗阻止生命週期中斷", err)
				}
				var saved State
				if err := db.Get(context.Background(), "game_state", Key("phone", 0), &saved); err != nil || saved.Current.Status != "interrupted" {
					t.Fatal("中斷未耐久保存", err)
				}
			} else if err == nil {
				t.Fatal("真正資料故障未保持鎖定")
			}
		})
	}
}

func TestRewardProtectionCancellationRetainsFaultLatch(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := &observationFaultRepository{Repository: db}
	s, err := Open(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(context.Background(), "phone", 0, "connection", "org.example.game"); err != nil {
		t.Fatal(err)
	}
	r.err = context.Canceled
	if err := s.Mark(context.Background(), "phone", 0, "connection", "reward-failed", "測試"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	r.err = nil
	if err := s.End(context.Background(), "phone", 0, "connection", true); err == nil {
		t.Fatal("領獎保護寫入失敗後錯誤解除鎖定")
	}
}
