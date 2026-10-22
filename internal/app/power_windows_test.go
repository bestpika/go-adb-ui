package app

import "testing"

func TestWindowsPowerRegistration(t *testing.T) {
	stop, err := WatchPower(func(uint32) {})
	if err != nil {
		t.Fatal(err)
	}
	stop()
	stop()
}
