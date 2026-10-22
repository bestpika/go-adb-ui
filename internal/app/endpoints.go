package app

func (a *Application) rememberEndpoint(endpoint string, remember bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	next, err := a.settings.WithEndpoint(endpoint, remember)
	if err != nil {
		return err
	}
	if err = a.saveSettingsLocked(next); err != nil {
		return err
	}
	a.settings = next
	a.message = "Wi-Fi 連線位址清單已更新；未連線、未配對，也不代表已核對手機身分"
	return nil
}
