package app

import (
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/device"
)

// admitIdentity serializes admission after read-only identity discovery. Model,
// endpoint and transport names are never sufficient evidence for association.
func (a *Application) admitIdentity(android *device.Android, id device.Identity) error {
	if err := android.Client.BindPhysical(android.Serial, id.ID+"/"+id.Boot); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	w, ok := a.workers[android.Serial]
	if !ok || w.android != android || w.ctx.Err() != nil {
		return fmt.Errorf("舊連線已取消")
	}
	for serial, other := range a.views {
		if serial == android.Serial || other.Identity.ID != id.ID || !other.Selected || a.workers[serial].ctx == nil {
			continue
		}
		if other.Identity.Boot != id.Boot || other.Identity.User != id.User {
			a.resumeBlocked = true
			// A simultaneously conflicting identity cannot safely share policy,
			// history or an operation scope. Cancel both, never guess a winner.
			for key, active := range a.workers {
				if key == android.Serial || a.views[key].Identity.ID == id.ID {
					active.cancel()
					delete(a.workers, key)
					v := a.views[key]
					v.Selected = false
					v.Root = nil
					v.Preparation = nil
					v.AutomationMode = "observe"
					v.Error = "裝置識別證據衝突，已撤銷連線，請核對手機"
					a.views[key] = v
				}
			}
			a.stopConfirmation = nil
			a.storeConfirmation = nil
			a.wirelessConfirmation = nil
			a.storeAuthorizations = map[string]bool{}
			a.executor.Emergency.Store(true)
			a.message = "同時出現相同裝置識別但不同開機或使用者；不合併、不選擇副作用目標"
			return fmt.Errorf("實體裝置識別衝突")
		}
		v := a.views[android.Serial]
		v.Identity = id
		v.AliasOf = serial
		v.Selected = false
		a.views[android.Serial] = v
		return fmt.Errorf("已核對為 %s 的另一個連線；共用排程且不重複監測，請選取該裝置", serial)
	}
	// Publish identity before releasing the admission lock so a second
	// transport cannot concurrently start a duplicate set of sampling lanes.
	v := a.views[android.Serial]
	v.Identity = id
	a.views[android.Serial] = v
	return nil
}
