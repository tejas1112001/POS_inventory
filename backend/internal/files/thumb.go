package files

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"golang.org/x/sync/singleflight"
)

// Smaller copies of a picture, for lists and product cards: "?w=480" on a
// file's URL gives one that fits in 480 x 480 pixels. A copy is made the
// first time it is asked for and stored beside the original as
// "<id>-w480" (product pictures: "<id>-w480.webp"); it is not in the files table (it can always be made again)
// and goes with the shop's folder when the shop is purged.

// thumbSizes are the only sizes there are, so a URL cannot make the server
// draw endless variants. Any other w is ignored (the original is sent).
var thumbSizes = map[string]int{"160": 160, "480": 480, "960": 960}

const (
	thumbQuality = 80
	// An original that fits already and is this small is sent as it is.
	thumbSmallEnough = 60 << 10
	thumbTimeout     = 30 * time.Second
	// Decoding a 16 megapixel picture takes about 64 MB, so only a few at
	// a time, however many cards a page shows.
	thumbWorkers = 2
)

// thumbs makes the copies.
type thumbs struct {
	group singleflight.Group
	slots chan struct{}
}

func newThumbs() *thumbs { return &thumbs{slots: make(chan struct{}, thumbWorkers)} }

func thumbKey(id, tenantID, size string) string {
	return "tenants/" + tenantID + "/images/" + id + "-w" + size
}

// thumbExt ends the key of a WebP copy.
func thumbExt(asWebP bool) string {
	if asWebP {
		return ".webp"
	}
	return ""
}

// thumb returns the copy of row that fits in size, making and storing it
// when there is none yet. ok is false when the original should be sent: it
// is small already, or no copy can be made.
func (s *Service) thumb(ctx context.Context, row fileRow, key string, size int, asWebP bool) (data []byte, ok bool) {
	if max(row.Width, row.Height) <= size && row.Size <= thumbSmallEnough {
		return nil, false
	}
	if b, err := s.read(ctx, key); err == nil {
		return b, true
	}
	v, err, _ := s.thumbs.group.Do(key, func() (any, error) {
		// Not the request's context: others may wait for the same copy.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), thumbTimeout)
		defer cancel()
		select {
		case s.thumbs.slots <- struct{}{}:
			defer func() { <-s.thumbs.slots }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		raw, err := s.read(ctx, row.Key)
		if err != nil {
			return nil, err
		}
		b, err := shrink(raw, size, asWebP)
		if err != nil {
			return nil, err
		}
		if err := s.store.Put(ctx, key, http.DetectContentType(b), b); err != nil {
			s.log.WarnContext(ctx, "small picture not stored", slog.String("key", key), slog.Any("err", err))
		}
		return b, nil
	})
	if err != nil {
		s.log.WarnContext(ctx, "small picture not made", slog.String("key", key), slog.Any("err", err))
		return nil, false
	}
	b, _ := v.([]byte)
	return b, len(b) > 0
}

func (s *Service) read(ctx context.Context, key string) ([]byte, error) {
	rc, _, err := s.store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

// shrink fits a stored picture (validated by ProcessImage) in size x size:
// WebP when asked for, else JPEG, or PNG when it has transparent parts. It never enlarges, and
// returns raw itself when that is no bigger.
func shrink(raw []byte, size int, asWebP bool) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	dst := fit(src, size)
	var out bytes.Buffer
	if asWebP {
		var b []byte
		b, err = encodeWebP(dst, webpThumbQuality)
		out.Write(b)
	} else if dst.Opaque() {
		err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: thumbQuality})
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, dst)
	}
	if err != nil {
		return nil, err
	}
	if out.Len() >= len(raw) {
		return raw, nil
	}
	return out.Bytes(), nil
}

// writeBytes sends a small copy; the headers set by stream stay.
func writeBytes(w http.ResponseWriter, r *http.Request, b []byte) {
	w.Header().Set("Content-Type", http.DetectContentType(b))
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(b) //nolint:gosec // G705: a JPEG, PNG or WebP made by shrink, with the matching Content-Type
	}
}
