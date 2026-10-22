package ui

import application "github.com/bestpika/go-adb-ui/internal/app"

func (u *Window) cancelConfirmations() {
	if u.snapshot.StopConfirmation != nil {
		u.send(application.Command{Kind: "cancel-stop"})
	}
	if u.snapshot.StoreConfirmation != nil {
		u.send(application.Command{Kind: "cancel-store"})
	}
	if u.snapshot.WirelessConfirmation != nil {
		u.send(application.Command{Kind: "cancel-wireless"})
	}
	u.foregroundConsent.Value, u.protectedConsent.Value, u.storeConsent.Value, u.wirelessConsent.Value = false, false, false, false
}
