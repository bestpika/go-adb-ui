package app

import (
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"testing"
)

func TestAccountMutexRejectsSecondAndReleases(t *testing.T) {
	name := `Global\GoAdbUI-Test-` + playstore.NewID()
	unlock, err := lockNamed(name)
	if err != nil {
		t.Fatal(err)
	}
	second, err := lockNamed(name)
	if err == nil {
		second()
		unlock()
		t.Fatal("second instance allowed")
	}
	unlock()
	unlock, err = lockNamed(name)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
}
