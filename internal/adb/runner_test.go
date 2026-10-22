package adb

import (
	"context"
	"io"
	"strings"
	"testing"
)

type fake struct {
	args  []string
	input string
}

func (f *fake) Run(_ context.Context, _ string, a []string, in io.Reader, _ int) ([]byte, error) {
	f.args = a
	if in != nil {
		b, _ := io.ReadAll(in)
		f.input = string(b)
	}
	return []byte("ok"), nil
}
func TestPairSecret(t *testing.T) {
	f := &fake{}
	c := New("fake", f)
	if e := c.Pair(context.Background(), "127.0.0.1:1234", "123456"); e != nil {
		t.Fatal(e)
	}
	if strings.Contains(strings.Join(f.args, " "), "123456") || f.input != "123456\n" {
		t.Fatal("配對碼洩漏")
	}
}
func TestValidate(t *testing.T) {
	for _, s := range []string{"a;rm x", "-x", "a.b\n", "a/b"} {
		if Package(s) {
			t.Fatal(s)
		}
	}
	q, e := Quote("a'b")
	if e != nil || q != `'a'\''b'` {
		t.Fatal(q, e)
	}
	if Endpoint("localhost:123") {
		t.Fatal("不允許任意主機名稱")
	}
}
