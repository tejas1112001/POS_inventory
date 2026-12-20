package httpx

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSPACompressesText(t *testing.T) {
	dir := t.TempDir()
	js := strings.Repeat("console.log('hello');\n", 500)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "assets"), 0o750))
	for name, body := range map[string]string{"index.html": "<html></html>", "assets/a.js": js, "assets/a.png": "\x89PNG\r\n\x1a\n" + js} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600))
	}
	spa, err := NewSPA(dir)
	require.NoError(t, err)
	get := func(path string, h map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		for k, v := range h {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		spa.ServeHTTP(w, r)
		return w
	}
	gz := map[string]string{"Accept-Encoding": "gzip, br"}

	w := get("/assets/a.js", gz)
	require.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
	require.Contains(t, w.Header().Values("Vary"), "Accept-Encoding")
	require.Equal(t, "public, max-age=31536000, immutable", w.Header().Get("Cache-Control"))
	require.Less(t, w.Body.Len(), len(js)/4)
	zr, err := gzip.NewReader(w.Body)
	require.NoError(t, err)
	b, err := io.ReadAll(zr)
	require.NoError(t, err)
	require.Equal(t, js, string(b))

	// Left alone: clients without gzip, pictures, partial and unchanged files.
	w = get("/assets/a.js", nil)
	require.Empty(t, w.Header().Get("Content-Encoding"))
	require.Equal(t, js, w.Body.String())
	require.Empty(t, get("/assets/a.png", gz).Header().Get("Content-Encoding"))
	w = get("/assets/a.js", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9"})
	require.Equal(t, http.StatusPartialContent, w.Code)
	require.Equal(t, js[:10], w.Body.String())
	w = get("/assets/a.js", map[string]string{"Accept-Encoding": "gzip", "If-Modified-Since": w.Header().Get("Last-Modified")})
	require.Equal(t, http.StatusNotModified, w.Code)
	require.Zero(t, w.Body.Len())
}
