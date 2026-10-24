package store

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

func diskFree(path string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(filepath.Dir(path))
	if err != nil {
		return 0, err
	}
	var available, total, free uint64
	err = windows.GetDiskFreeSpaceEx(p, &available, &total, &free)
	return available, err
}
