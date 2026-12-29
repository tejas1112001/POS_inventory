package files

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, 0, color.RGBA{R: 200, A: 255})
	}
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	return b.Bytes()
}

func dataURI(mime string, b []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)
}

// A 1x1 lossy WebP.
const webp1x1 = "UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA="

func TestProcessImageAccepts(t *testing.T) {
	img, err := ProcessImage(pngBytes(t, 32, 16), PurposeCategoryImage)
	require.NoError(t, err)
	require.Equal(t, "image/png", img.ContentType)
	require.Equal(t, 32, img.Width)
	require.Len(t, img.SHA256, 32)

	var jb bytes.Buffer
	require.NoError(t, jpeg.Encode(&jb, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil))
	img, err = ProcessImage(jb.Bytes(), PurposeCategoryImage)
	require.NoError(t, err)
	require.Equal(t, "image/jpeg", img.ContentType)
	require.Equal(t, "jpg", img.Ext)

	wb, err := base64.StdEncoding.DecodeString(webp1x1)
	require.NoError(t, err)
	img, err = ProcessImage(wb, PurposeCategoryImage)
	require.NoError(t, err)
	require.Equal(t, "image/png", img.ContentType, "WebP is re-encoded as PNG")
}

func TestProcessImageRejects(t *testing.T) {
	var gb bytes.Buffer
	require.NoError(t, gif.Encode(&gb, image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White}), nil))
	cases := map[string][]byte{
		"svg":       []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`),
		"gif":       gb.Bytes(),
		"html":      []byte("<html><script>alert(1)</script></html>"),
		"empty":     nil,
		"too wide":  pngBytes(t, MaxImageSide+1, 1),
		"truncated": pngBytes(t, 10, 10)[:40],
		"too large": bytes.Repeat([]byte{0}, MaxImageBytes+1),
	}
	for name, b := range cases {
		_, err := ProcessImage(b, PurposeCategoryImage)
		require.ErrorIs(t, err, ErrBadImage, name)
	}
	// Each failed rule has its own message.
	for want, b := range map[error][]byte{
		ErrImageType:       gb.Bytes(),
		ErrImageSize:       bytes.Repeat([]byte{0}, MaxImageBytes+1),
		ErrImageDims:       pngBytes(t, MaxImageSide+1, 1),
		ErrImageUnreadable: pngBytes(t, 10, 10)[:40],
	} {
		_, err := ProcessImage(b, PurposeCategoryImage)
		require.Equal(t, want, err)
		require.Equal(t, want.Error(), ImageMessage(err))
	}
	require.Equal(t, ErrBadImage.Error(), ImageMessage(errors.New("other")))
}

func TestReencodeStripsTrailingData(t *testing.T) {
	polyglot := append(pngBytes(t, 4, 4), []byte("<script>alert(1)</script>")...)
	img, err := ProcessImage(polyglot, PurposeCategoryImage)
	require.NoError(t, err)
	require.NotContains(t, string(img.Data), "<script>")
}

func TestParseDataURI(t *testing.T) {
	p := pngBytes(t, 2, 2)
	b, err := ParseDataURI(dataURI("image/png", p), PurposeCategoryImage)
	require.NoError(t, err)
	require.Equal(t, p, b)
	for _, bad := range []string{"", "http://x/y.png", "data:image/png,rawnotbase64", "data:image/png;base64,***"} {
		_, err := ParseDataURI(bad, PurposeCategoryImage)
		require.ErrorIs(t, err, ErrBadImage, bad)
	}
}

func TestFSStorage(t *testing.T) {
	ctx := context.Background()
	s, err := NewFSStorage(t.TempDir())
	require.NoError(t, err)
	key := "tenants/abcdefghij/images/1f2e3d4c-0000-4000-8000-000000000000.png"
	require.NoError(t, s.Put(ctx, key, "image/png", []byte("hello")))
	rc, size, err := s.Get(ctx, key)
	require.NoError(t, err)
	b, _ := io.ReadAll(rc)
	_ = rc.Close()
	require.Equal(t, int64(5), size)
	require.Equal(t, "hello", string(b))
	require.NoError(t, s.Delete(ctx, key))
	_, _, err = s.Get(ctx, key)
	require.ErrorIs(t, err, ErrNotFound)

	for _, bad := range []string{"../etc/passwd", "/abs/key", "tenants/../../x", "tenants/A/x", "a b"} {
		require.Error(t, s.Put(ctx, bad, "image/png", []byte("x")), bad)
	}

	// Streaming: complete, or nothing at all.
	skey := "exports/abcdefghij/00000000-0000-4000-8000-000000000002.tar.zst.age"
	n, err := s.PutStream(ctx, skey, "application/octet-stream", strings.NewReader("streamed"))
	require.NoError(t, err)
	require.EqualValues(t, 8, n)
	rc, _, err = s.Get(ctx, skey)
	require.NoError(t, err)
	b, _ = io.ReadAll(rc)
	_ = rc.Close()
	require.Equal(t, "streamed", string(b))
	fkey := "exports/abcdefghij/00000000-0000-4000-8000-000000000003.tar.zst.age"
	_, err = s.PutStream(ctx, fkey, "application/octet-stream", io.MultiReader(strings.NewReader("part"), failingReader{}))
	require.Error(t, err)
	_, _, err = s.Get(ctx, fkey)
	require.ErrorIs(t, err, ErrNotFound)
	_, _, err = s.Get(ctx, fkey+".tmp")
	require.ErrorIs(t, err, ErrNotFound, "no temp file left")
	_, err = s.PutStream(ctx, "../x", "application/octet-stream", strings.NewReader("x"))
	require.Error(t, err)
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("source failed") }

func TestURLs(t *testing.T) {
	id := [16]byte{1}
	require.Equal(t, "/files/t/01000000-0000-0000-0000-000000000000", URL(id, PurposeStoreLogo))
	require.Equal(t, "/api/files/01000000-0000-0000-0000-000000000000", URL(id, PurposeCustomerImage))
	got, ok := parseFileURL(URL(id, PurposeCategoryImage), PurposeCategoryImage)
	require.True(t, ok)
	require.Equal(t, [16]byte(got), id)
	require.True(t, sameFile("/api/files/01000000-0000-0000-0000-000000000000", id))
	require.True(t, sameFile("/files/t/01000000-0000-0000-0000-000000000000", id), "either URL form")
	require.False(t, sameFile("https://evil.example/files/t/01000000-0000-0000-0000-000000000000", id))
}

func TestFSDeletePrefix(t *testing.T) {
	ctx := context.Background()
	s, err := NewFSStorage(t.TempDir())
	require.NoError(t, err)
	for _, k := range []string{"tenants/purgeme01/images/a.png", "tenants/purgeme01/receipts/2026/r.pdf", "tenants/purgeme012/images/b.png"} {
		require.NoError(t, s.Put(ctx, k, "application/octet-stream", []byte("x")))
	}
	n, err := s.DeletePrefix(ctx, "tenants/purgeme01/")
	require.NoError(t, err)
	require.Equal(t, 2, n)
	_, _, err = s.Get(ctx, "tenants/purgeme01/images/a.png")
	require.ErrorIs(t, err, ErrNotFound)
	rc, _, err := s.Get(ctx, "tenants/purgeme012/images/b.png")
	require.NoError(t, err)
	_ = rc.Close()
	n, err = s.DeletePrefix(ctx, "tenants/purgeme01/")
	require.NoError(t, err, "nothing left is not an error")
	require.Zero(t, n)
	for _, bad := range []string{"", "/", "tenants/", "tenants", "tenants/../x/", "tenants/x"} {
		_, err = s.DeletePrefix(ctx, bad)
		require.Error(t, err, bad)
	}
}

// Product pictures: up to 3 MB, stored as WebP of at most productSide.
func TestProcessProductImage(t *testing.T) {
	noisy := encodePNG(t, photo(900, 700, 255)) // over 1 MB
	var jb bytes.Buffer
	require.NoError(t, jpeg.Encode(&jb, photo(3000, 1500, 255), nil))
	wb, err := base64.StdEncoding.DecodeString(webp1x1)
	require.NoError(t, err)
	for name, c := range map[string]struct {
		raw  []byte
		w, h int
	}{"png": {noisy, 900, 700}, "large jpeg": {jb.Bytes(), 2048, 1024}, "webp": {wb, 1, 1}} {
		img, err := ProcessImage(c.raw, PurposeProductImage)
		require.NoError(t, err, name)
		require.Equal(t, "image/webp", img.ContentType, name)
		require.Equal(t, "webp", img.Ext, name)
		require.Equal(t, []int{c.w, c.h}, []int{img.Width, img.Height}, name)
		cfg, kind, err := image.DecodeConfig(bytes.NewReader(img.Data))
		require.NoError(t, err, name)
		require.Equal(t, "webp", kind, name)
		require.Equal(t, c.w, cfg.Width, name)
	}
	img, err := ProcessImage(noisy, PurposeProductImage)
	require.NoError(t, err)
	require.Less(t, len(img.Data), len(noisy)/2, "compressed")

	// It still looks the same: a smooth picture comes back close.
	src := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for y := range 256 {
		for x := range 256 {
			src.Set(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}
	img, err = ProcessImage(encodePNG(t, src), PurposeProductImage)
	require.NoError(t, err)
	back, _, err := image.Decode(bytes.NewReader(img.Data))
	require.NoError(t, err)
	var sum int
	for y := range 256 {
		for x := range 256 {
			a, b := src.NRGBAAt(x, y), color.NRGBAModel.Convert(back.At(x, y)).(color.NRGBA)
			for _, d := range []int{int(a.R) - int(b.R), int(a.G) - int(b.G), int(a.B) - int(b.B)} {
				sum += max(d, -d)
			}
		}
	}
	require.Less(t, float64(sum)/(256*256*3), 4.0, "mean difference per colour of 255")

	// Transparent parts stay transparent.
	clear := image.NewNRGBA(image.Rect(0, 0, 640, 640))
	for y := range 320 {
		for x := range 640 {
			clear.Set(x, y, color.NRGBA{R: 200, A: 255})
		}
	}
	img, err = ProcessImage(encodePNG(t, clear), PurposeProductImage)
	require.NoError(t, err)
	back, _, err = image.Decode(bytes.NewReader(img.Data))
	require.NoError(t, err)
	_, _, _, top := back.At(10, 5).RGBA()
	_, _, _, bottom := back.At(10, 600).RGBA()
	require.EqualValues(t, 0xffff, top)
	require.Zero(t, bottom)
	require.Less(t, len(img.Data), 10_000, "transparency is compressed too")

	// The limits: 3 MB here, 2 MB elsewhere.
	big := bytes.Repeat([]byte{0}, MaxProductImageBytes+1)
	_, err = ProcessImage(big, PurposeProductImage)
	require.Equal(t, ErrProductImageSize, err)
	_, err = ParseDataURI(dataURI("image/png", bytes.Repeat([]byte{0}, MaxProductImageBytes+10)), PurposeProductImage)
	require.Equal(t, ErrProductImageSize, err)
	_, err = ProcessImage(big[:MaxImageBytes+1], PurposeProductImage)
	require.Equal(t, ErrImageType, err, "size is fine for a product")
	_, err = ProcessImage(big[:MaxImageBytes+1], PurposeBrandImage)
	require.Equal(t, ErrImageSize, err)
}
