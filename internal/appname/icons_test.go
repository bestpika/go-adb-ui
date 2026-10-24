package appname

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func testIcon(t *testing.T) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 24, 32))
	im.Set(2, 2, color.NRGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestNormalizedPNGIconBounds(t *testing.T) {
	data := testIcon(t)
	out, err := NormalizeIcon(data)
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil || c.Width != 64 || c.Height != 64 {
		t.Fatal(c, err)
	}
	for _, bad := range [][]byte{nil, []byte("not an image"), make([]byte, (1<<20)+1)} {
		if _, err := NormalizeIcon(bad); err == nil {
			t.Fatal("惡意圖示通過")
		}
	}
	// A tiny compressed image with unreasonable pixel dimensions is rejected
	// before allocating the decoded image.
	im := image.NewNRGBA(image.Rect(0, 0, 2049, 1))
	var big bytes.Buffer
	png.Encode(&big, im)
	if _, err := NormalizeIcon(big.Bytes()); err == nil {
		t.Fatal("超大尺寸通過")
	}
}
