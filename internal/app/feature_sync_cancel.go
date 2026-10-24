package app

func (a *Application) finishCanceledGitHub(generation string) {
	a.mu.Lock()
	if a.features.syncGeneration == generation {
		a.features.syncCancel = nil
		a.features.SyncStatus = "canceled"
		a.features.SyncDetail = "同步已取消，保留本機資料"
	}
	a.mu.Unlock()
	a.publish()
}
