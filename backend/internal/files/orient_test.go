package files

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/stretchr/testify/require"
)

// withOrientation puts an EXIF orientation tag into a JPEG, as a phone does.
func withOrientation(jpg []byte, o uint16, order binary.AppendByteOrder, mark string) []byte {
	t := append([]byte("Exif\x00\x00"), mark...)
	t = order.AppendUint16(t, 42)
	t = order.AppendUint32(t, 8)
	t = order.AppendUint16(t, 1) // one entry
	t = order.AppendUint16(t, 0x0112)
	t = order.AppendUint16(t, 3)
	t = order.AppendUint32(t, 1)
	t = order.AppendUint16(t, o)
	t = append(t, 0, 0, 0, 0, 0, 0)
	out := []byte{0xFF, 0xD8, 0xFF, 0xE1}
	out = binary.BigEndian.AppendUint16(out, uint16(len(t)+2)) //nolint:gosec // a few bytes
	return append(append(out, t...), jpg[2:]...)
}

// The picture shown upright is 64 x 32, red in its top left corner. Each
// orientation says where that corner sits in the stored pixels.
func TestProcessImageTurnsPhonePhotos(t *testing.T) {
	for o, stored := range map[uint16]struct {
		w, h        int
		right, down bool // the red corner's place in the stored picture
	}{
		1: {64, 32, false, false}, 2: {64, 32, true, false}, 3: {64, 32, true, true}, 4: {64, 32, false, true},
		5: {32, 64, false, false}, 6: {32, 64, false, true}, 7: {32, 64, true, true}, 8: {32, 64, true, false},
	} {
		src := image.NewRGBA(image.Rect(0, 0, stored.w, stored.h))
		for y := range stored.h {
			for x := range stored.w {
				c := color.RGBA{B: 255, A: 255}
				if (x >= stored.w/2) == stored.right && (y >= stored.h/2) == stored.down {
					c = color.RGBA{R: 255, A: 255}
				}
				src.Set(x, y, c)
			}
		}
		var b bytes.Buffer
		require.NoError(t, jpeg.Encode(&b, src, &jpeg.Options{Quality: 95}))
		for mark, order := range map[string]binary.AppendByteOrder{"II": binary.LittleEndian, "MM": binary.BigEndian} {
			got, err := ProcessImage(withOrientation(b.Bytes(), o, order, mark), PurposeCategoryImage)
			require.NoError(t, err)
			require.Equal(t, []int{64, 32}, []int{got.Width, got.Height}, "orientation %d", o)
			out, err := jpeg.Decode(bytes.NewReader(got.Data))
			require.NoError(t, err)
			require.Equal(t, image.Rect(0, 0, 64, 32), out.Bounds())
			r, _, bl, _ := out.At(8, 8).RGBA()
			require.Greater(t, r, bl, "orientation %d: the red corner is top left", o)
			r, _, bl, _ = out.At(56, 24).RGBA()
			require.Greater(t, bl, r, "orientation %d: the other corner is blue", o)
		}
	}
}

func TestJPEGOrientationBrokenTag(t *testing.T) {
	var b bytes.Buffer
	require.NoError(t, jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil))
	require.Equal(t, 1, jpegOrientation(b.Bytes()), "no tag")
	good := withOrientation(b.Bytes(), 6, binary.BigEndian, "MM")
	require.Equal(t, 6, jpegOrientation(good))
	require.Equal(t, 1, jpegOrientation(withOrientation(b.Bytes(), 9, binary.BigEndian, "MM")), "no such orientation")
	require.Equal(t, 1, jpegOrientation(withOrientation(b.Bytes(), 6, binary.BigEndian, "XX")), "unknown byte order")
	for n := range 40 { // cut short anywhere: never a panic
		jpegOrientation(good[:n])
		tiffOrientation(good[10 : 10+n])
	}
}
