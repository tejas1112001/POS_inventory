package httpx

import (
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
)

// Compress gzips text answers (scripts, styles, JSON, SVG, HTML) for
// clients that accept it. It is for public content only: the apps' static
// files and the public shop. Pictures are compressed already. Partial
// requests (Range) are left alone: their offsets are those of the
// uncompressed file.
func Compress(next http.Handler) http.Handler {
	gz := middleware.Compress(5, "text/html", "text/css", "text/javascript", "application/javascript",
		"application/json", "image/svg+xml", "text/plain", "application/manifest+json", "application/xml", "text/xml")(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			next.ServeHTTP(w, r)
			return
		}
		gz.ServeHTTP(w, r)
	})
}
