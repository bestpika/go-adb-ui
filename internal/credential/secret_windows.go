package credential

import (
	"fmt"
	"golang.org/x/sys/windows"
	"unsafe"
)

func transform(data []byte, protect bool) ([]byte, error) {
	if len(data) == 0 || len(data) > 65536 {
		return nil, fmt.Errorf("憑證長度無效")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var e error
	if protect {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if e != nil {
		return nil, fmt.Errorf("Windows 帳號憑證保護失敗")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	if out.Data == nil || out.Size > 65536 {
		return nil, fmt.Errorf("Windows 憑證回應無效")
	}
	return append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...), nil
}
func Protect(b []byte) ([]byte, error)   { return transform(b, true) }
func Unprotect(b []byte) ([]byte, error) { return transform(b, false) }
