package app

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WatchPower uses Windows 8+ callback notifications, independently of the
// visibility of the Gio window. It never requests sleep or changes power policy.
func WatchPower(notify func(uint32)) (func(), error) {
	dll := windows.NewLazySystemDLL("Powrprof.dll")
	register := dll.NewProc("PowerRegisterSuspendResumeNotification")
	unregister := dll.NewProc("PowerUnregisterSuspendResumeNotification")
	if err := register.Find(); err != nil {
		return nil, err
	}
	if err := unregister.Find(); err != nil {
		return nil, err
	}
	parameters := &struct{ Callback, Context uintptr }{}
	parameters.Callback = syscall.NewCallback(func(_ uintptr, kind uint32, _ uintptr) uintptr {
		notify(kind)
		return 0
	})
	var handle uintptr
	status, _, _ := register.Call(2, uintptr(unsafe.Pointer(parameters)), uintptr(unsafe.Pointer(&handle)))
	runtime.KeepAlive(parameters)
	if status != 0 {
		return nil, fmt.Errorf("無法訂閱 Windows 睡眠通知：%w", syscall.Errno(status))
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			unregister.Call(handle)
			runtime.KeepAlive(parameters)
		})
	}, nil
}
