package app

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/device"
)

type nameHTTPTransport func(*http.Request) (*http.Response, error)

func (f nameHTTPTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func nameBrowserFixture(t *testing.T) *Application {
	t.Helper()
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.client = adb.New("fake-only", newLifecycleRunner())
	a.views["one"] = View{Serial: "one", State: "device"}
	a.mu.Unlock()
	if err = a.openDevice("one"); err != nil {
		t.Fatal(err)
	}
	waitView(t, a, "one", func(v View) bool { return !v.InstalledAt.IsZero() })
	return a
}

func TestAutoPlayNamesOnlyMissingMeasuredAppsRegardlessOfVisibility(t *testing.T) {
	a := nameBrowserFixture(t)
	var calls atomic.Int32
	a.play.Client = &http.Client{Transport: nameHTTPTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Query().Get("id") != "org.zz.offscreen" {
			t.Errorf("錯誤候選：%s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`<script type="application/ld+json">{"@type":"SoftwareApplication","name":"補查名稱"}</script>`))}, nil
	})}
	a.mu.Lock()
	v := a.views["one"]
	v.Installed = nil
	v.Names = map[string]appname.Name{}
	for _, p := range []string{"org.zero", "org.unknown", "org.imported", "org.alias", "org.zz.offscreen"} {
		v.Installed = append(v.Installed, device.Installed{Package: p})
	}
	v.AppRanking = []device.RankedApp{{Package: "org.zero", Status: "valid", PSS: 0}, {Package: "org.unknown", Status: "unknown", PSS: 100}, {Package: "org.imported", Status: "valid", PSS: 100}, {Package: "org.alias", Status: "partial", PSS: 100}, {Package: "org.zz.offscreen", Status: "partial", PSS: 100}, {Package: "org.not.installed", Status: "valid", PSS: 100}, {Status: "valid", PSS: 100}}
	a.importedNames.Entries = []appname.ImportedEntry{{Package: "org.imported", Name: "離線名稱"}}
	a.features.Catalog.Aliases["org.alias"] = "自訂名稱"
	a.views["one"] = v
	a.mu.Unlock()
	// Neither permission alone may start automatic traffic.
	for _, consent := range []bool{false, true} {
		a.mu.Lock()
		a.settings.PlayConsent = consent
		a.settings.AutoPlayNames = !consent
		a.smoke = false
		a.mu.Unlock()
		a.autoNames()
		a.mu.Lock()
		a.smoke = true
		a.mu.Unlock()
		if calls.Load() != 0 {
			t.Fatal("未同時取得兩項同意仍送出請求")
		}
	}
	a.play.Consent(true)
	a.mu.Lock()
	a.settings.PlayConsent = true
	a.settings.AutoPlayNames = true
	a.smoke = false
	a.mu.Unlock()
	a.autoNames()
	a.mu.Lock()
	a.smoke = true
	a.mu.Unlock()
	waitFeature(t, a, func() bool { return !a.nameBusy })
	a.mu.Lock()
	defer a.mu.Unlock()
	if calls.Load() != 1 || a.views["one"].Names["org.zz.offscreen"].Play != "補查名稱" {
		t.Fatal(calls.Load(), a.views["one"].Names)
	}
}

func TestPlayNameRevocationAndClearRejectLateResponse(t *testing.T) {
	for _, kind := range []string{"play-consent", "play-clear", "auto-play-names"} {
		t.Run(kind, func(t *testing.T) {
			a := nameBrowserFixture(t)
			entered, release := make(chan struct{}), make(chan struct{})
			a.play.Client = &http.Client{Transport: nameHTTPTransport(func(*http.Request) (*http.Response, error) {
				close(entered)
				<-release
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`<script type="application/ld+json">{"@type":"SoftwareApplication","name":"晚到名稱"}</script>`))}, nil
			})}
			a.play.Consent(true)
			a.mu.Lock()
			a.settings.PlayConsent = true
			a.smoke = false
			a.mu.Unlock()
			if err := a.startName(Command{Kind: "play-name", Serial: "one", Package: "org.example.game"}); err != nil {
				t.Fatal(err)
			}
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				close(release)
				t.Fatal("未開始假請求")
			}
			err := a.command(Command{Kind: kind, Confirmed: false})
			close(release)
			if err != nil {
				t.Fatal(err)
			}
			waitFeature(t, a, func() bool { return !a.nameBusy })
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.views["one"].Names["org.example.game"].Play != "" {
				t.Fatal("撤回或清除後被晚到結果回填")
			}
		})
	}
}

func TestVisibleNameHintNeverStartsNetworkWork(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.mu.Lock()
	a.smoke = false
	a.mu.Unlock()
	if err = a.command(Command{Kind: "name-visible", Serial: "absent", Package: "org.example.app"}); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.nameBusy || len(a.nameChecks) != 0 {
		t.Fatal("畫面提示不得發動網路查詢")
	}
}
