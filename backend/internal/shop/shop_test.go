package shop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// Whatever a product has, its public JSON must not tell what it costs.
func TestPublicProductHasNoPrice(t *testing.T) {
	b, err := json.Marshal(Product{Variants: []Variant{{Attributes: json.RawMessage(`{}`)}}})
	require.NoError(t, err)
	require.NotRegexp(t, `(?i)price|mrp|discount|"tax|cost`, string(b))
}

func TestWriteCached(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	writeCached(w, r, map[string]any{"name": "Shop"})
	require.Equal(t, 200, w.Code)
	require.Equal(t, cacheControl, w.Header().Get("Cache-Control"))
	etag := w.Header().Get("ETag")
	require.Regexp(t, `^"[0-9a-f]{24}"$`, etag)
	require.JSONEq(t, `{"name":"Shop"}`, w.Body.String())

	r.Header.Set("If-None-Match", `"other", `+etag)
	w = httptest.NewRecorder()
	writeCached(w, r, map[string]any{"name": "Shop"})
	require.Equal(t, http.StatusNotModified, w.Code)
	require.Empty(t, w.Body.String())

	r.Header.Set("If-None-Match", etag)
	w = httptest.NewRecorder()
	writeCached(w, r, map[string]any{"name": "Changed"})
	require.Equal(t, 200, w.Code, "a changed body gets a new ETag")
}
