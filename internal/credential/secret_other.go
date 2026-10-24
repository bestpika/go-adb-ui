//go:build !windows

package credential

import "fmt"

func Protect([]byte) ([]byte, error) {
	return nil, fmt.Errorf("憑證保存僅支援 Windows 帳號保護")
}
func Unprotect([]byte) ([]byte, error) {
	return nil, fmt.Errorf("憑證保存僅支援 Windows 帳號保護")
}
