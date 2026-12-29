package files

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// photo is a noisy picture, which compresses like a real one.
func photo(w, h int, alpha uint8) image.Image {
	rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // test data
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(rnd.IntN(60)), A: alpha}) //nolint:gosec // wraps on purpose
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	return b.Bytes()
}

func TestShrink(t *testing.T) {
	for _, c := range []struct {
		name, kind               string
		w, h, size, wantW, wantH int
		alpha                    uint8
	}{
		{"landscape", "jpeg", 1200, 600, 480, 480, 240, 255},
		{"portrait", "jpeg", 300, 900, 480, 160, 480, 255},
		{"never enlarged", "jpeg", 200, 100, 480, 200, 100, 255},
		{"WebP", "webp", 1200, 600, 480, 480, 240, 255},
		{"transparent WebP", "webp", 800, 800, 160, 160, 160, 90},
		{"transparent stays PNG", "png", 800, 800, 160, 160, 160, 90},
	} {
		raw := encodePNG(t, photo(c.w, c.h, c.alpha))
		b, err := shrink(raw, c.size, c.kind == "webp")
		require.NoError(t, err, c.name)
		cfg, kind, err := image.DecodeConfig(bytes.NewReader(b))
		require.NoError(t, err, c.name)
		require.Equal(t, c.kind, kind, c.name)
		require.Equal(t, []int{c.wantW, c.wantH}, []int{cfg.Width, cfg.Height}, c.name)
		require.Less(t, len(b), len(raw), c.name)
	}
	_, err := shrink([]byte("not a picture"), 480, false)
	require.Error(t, err)

	// A copy that would be bigger than the original is the original.
	var tiny bytes.Buffer
	require.NoError(t, jpeg.Encode(&tiny, photo(40, 40, 255), &jpeg.Options{Quality: 1}))
	b, err := shrink(tiny.Bytes(), 480, false)
	require.NoError(t, err)
	require.Equal(t, tiny.Bytes(), b)
}

func TestStreamSmallerCopies(t *testing.T) {
	st, err := NewFSStorage(t.TempDir())
	require.NoError(t, err)
	s := NewService(st, nil, nil, slog.New(slog.DiscardHandler))
	img, err := ProcessImage(encodePNG(t, photo(700, 700, 255)), PurposeCategoryImage) // a product picture from before WebP
	require.NoError(t, err)
	id := uuid.New()
	ref := thumbRef{tenantID: "abc", id: id.String()}
	row := fileRow{Purpose: PurposeProductImage, ContentType: img.ContentType, Key: objectKey("abc", id, img.Ext), SHA: img.SHA256,
		Size: int64(len(img.Data)), Width: img.Width, Height: img.Height}
	require.NoError(t, st.Put(context.Background(), row.Key, img.ContentType, img.Data))
	get := func(query, etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/files/t/x"+query, nil)
		r.Header.Set("If-None-Match", etag)
		w := httptest.NewRecorder()
		s.stream(w, r, ref, row, publicCache)
		return w
	}

	full := get("", "")
	require.Equal(t, img.Data, full.Body.Bytes())
	require.Equal(t, "image/png", full.Header().Get("Content-Type"))
	// Sizes outside the list give the original.
	require.Equal(t, img.Data, get("?w=481", "").Body.Bytes())

	// Many cards asking at once get the same copy.
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			w := get("?w=480", "")
			if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/webp" || w.Body.Len() >= len(img.Data) {
				t.Errorf("copy: %d %s %d bytes", w.Code, w.Header().Get("Content-Type"), w.Body.Len())
			}
		})
	}
	wg.Wait()
	small := get("?w=480", "")
	stored, err := s.read(context.Background(), thumbKey(ref.id, ref.tenantID, "480")+".webp")
	require.NoError(t, err)
	require.Equal(t, stored, small.Body.Bytes())
	require.NotEqual(t, full.Header().Get("ETag"), small.Header().Get("ETag"))
	require.Equal(t, http.StatusNotModified, get("?w=480", small.Header().Get("ETag")).Code)

	// Other pictures keep their JPEG copies.
	row.Purpose = PurposeStoreBanner
	require.Equal(t, "image/jpeg", get("?w=480", "").Header().Get("Content-Type"))
	row.Purpose = PurposeProductImage

	// No copy can be made: the original is sent.
	row.Key = objectKey("abc", uuid.New(), "png")
	require.NoError(t, st.Put(context.Background(), row.Key, "image/png", []byte("damaged")))
	require.Equal(t, "damaged", get("?w=960", "").Body.String())

	// The shop's purge removes the copies too.
	n, err := st.DeletePrefix(context.Background(), "tenants/abc/")
	require.NoError(t, err)
	require.Positive(t, n)
	_, err = s.read(context.Background(), thumbKey(ref.id, ref.tenantID, "480")+".webp")
	require.ErrorIs(t, err, ErrNotFound)
}
