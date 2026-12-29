package files

import (
	"bytes"
	"image"

	"github.com/deepteams/webp"
	"golang.org/x/image/draw"
)

// Product pictures and their smaller copies are WebP: about half the size
// of a JPEG that looks the same, and it keeps transparent parts. Every
// browser the app supports shows it. Other pictures (logos go into PDFs and
// emails, which cannot show WebP) stay JPEG or PNG.

const (
	webpQuality      = 82
	webpThumbQuality = 78
	// productSide is the longest side a product picture is stored with; the
	// shop shows at most 960 pixels.
	productSide = 2048
	// Decoding and encoding a large photo takes about 100 MB, so only a few
	// uploads are worked on at a time.
	encodeWorkers = 2
)

var encodeSlots = make(chan struct{}, encodeWorkers)

func encodeWebP(img image.Image, quality float32) ([]byte, error) {
	// Not a bare EncoderOptions: its zero values turn off the compression of
	// transparency and the smoothing filter.
	o := webp.DefaultOptions()
	o.Quality = quality
	var out bytes.Buffer
	if err := webp.Encode(&out, img, o); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// fit scales img down to fit in size x size; it never enlarges.
func fit(img image.Image, size int) *image.RGBA {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if m := max(w, h); m > size {
		w, h = max(1, w*size/m), max(1, h*size/m)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	return dst
}
