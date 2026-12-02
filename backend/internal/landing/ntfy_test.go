package landing

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNtfyPublish(t *testing.T) {
	var got *http.Request
	var body string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, body = r, string(b)
		w.WriteHeader(status)
	}))
	defer srv.Close()

	n := newNtfy(srv.URL+"/", "secret-topic_1", "MintoBill")
	in := contactInput{topic: "demo", name: "Ravi\r\nTitle: x", email: "ravi@example.com", business: "Ravi Fashion",
		phone: "+91 9812345678", message: "City: Pune\nSells: Other: Hardware"}
	require.NoError(t, n.notify(context.Background(), in))

	require.Equal(t, http.MethodPost, got.Method)
	require.Equal(t, "/secret-topic_1", got.URL.Path)
	require.Equal(t, "no", got.Header.Get("Cache"))
	require.Equal(t, "MintoBill website: demo request", got.Header.Get("Title"), "visitor text never reaches a header")
	require.Equal(t, "Name: Ravi\r\nTitle: x\nShop: Ravi Fashion\nPhone: +91 9812345678\nEmail: ravi@example.com\n\nCity: Pune\nSells: Other: Hardware", body)

	require.Equal(t, "MintoBill website: question", func() string {
		require.NoError(t, n.notify(context.Background(), contactInput{topic: "question", name: "A", email: "a@b.c", message: "Hi"}))
		return got.Header.Get("Title")
	}())

	status = http.StatusTooManyRequests
	require.Error(t, n.notify(context.Background(), in), "a refused message is not a success")
	srv.Close()
	require.Error(t, n.notify(context.Background(), in), "an unreachable server is not a success")
}
