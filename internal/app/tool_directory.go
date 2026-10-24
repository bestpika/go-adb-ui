package app

func (a *Application) changeToolDirectory(path string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	next := a.settings
	next.ToolsDirectory = path
	if _, err := next.ToolDirectory(); err != nil {
		return err
	}
	if err := a.saveSettingsLocked(next); err != nil {
		return err
	}
	a.settings = next
	a.message = "已保存工具根目錄；只影響後續下載，不搬移既有工具或資料"
	return nil
}
