package credential

import (
	"bytes"
	"runtime"
	"testing"
)

func TestLocalCredentialProtection(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows account protection")
	}
	plain := []byte("fixture-only-not-a-real-token")
	cipher, e := Protect(plain)
	if e != nil || bytes.Contains(cipher, plain) {
		t.Fatalf("protect: %v", e)
	}
	got, e := Unprotect(cipher)
	if e != nil || !bytes.Equal(got, plain) {
		t.Fatalf("roundtrip: %v", e)
	}
	if _, e := Unprotect([]byte("invalid")); e == nil {
		t.Fatal("invalid ciphertext accepted")
	}
}
