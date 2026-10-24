package appname

import (
	"bytes"
	"fmt"
	"golang.org/x/image/draw"
	"image"
	"image/png"
)

// NormalizeIcon accepts bounded PNG data and stores only a 64px PNG.
func NormalizeIcon(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data) > 1<<20 {
		return nil, fmt.Errorf("圖示檔案超限")
	}
	c, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width <= 0 || c.Height <= 0 || c.Width > 2048 || c.Height > 2048 || c.Width*c.Height > 4<<20 {
		return nil, fmt.Errorf("圖示尺寸不支援")
	}
	im, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	out := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	draw.CatmullRom.Scale(out, out.Bounds(), im, im.Bounds(), draw.Over, nil)
	var b bytes.Buffer
	err = png.Encode(&b, out)
	return b.Bytes(), err
}
