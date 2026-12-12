package landing

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// notifier delivers a contact or demo request. Requests are not stored
// anywhere: the visitor sees "sent" only after delivery succeeded.
type notifier interface {
	notify(ctx context.Context, in contactInput) error
}

// ntfyTimeout bounds one delivery, well inside the request timeout.
const ntfyTimeout = 10 * time.Second

// errNoNotifier: NTFY_TOPIC is not set, so requests cannot be delivered.
var errNoNotifier = errors.New("landing: NTFY_TOPIC is not set")

// ntfy publishes to an ntfy server (https://docs.ntfy.sh/publish/). The
// server address and topic stay on the server; the browser never sees them.
type ntfy struct {
	endpoint string // <server>/<topic>
	title    string
	http     *http.Client
}

func newNtfy(server, topic, platform string) *ntfy {
	return &ntfy{
		endpoint: strings.TrimRight(server, "/") + "/" + topic,
		title:    platform + " website",
		http:     &http.Client{Timeout: ntfyTimeout},
	}
}

func (n *ntfy) notify(ctx context.Context, in contactInput) error {
	ctx, cancel := context.WithTimeout(ctx, ntfyTimeout)
	defer cancel()
	// NTFY_URL and NTFY_TOPIC are operator configuration (checked in
	// config): no request input picks the host or path.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.endpoint, strings.NewReader(ntfyBody(in))) // #nosec G704 -- configured host
	if err != nil {
		return err
	}
	h := req.Header
	h.Set("Content-Type", "text/plain; charset=utf-8")
	// The visitor's text goes only in the body, never in a header.
	kind := "demo request"
	if in.topic == "question" {
		kind = "question"
	}
	h.Set("Title", n.title+": "+kind)
	h.Set("Tags", "incoming_envelope")
	h.Set("Priority", "high")
	h.Set("Cache", "no")       // ntfy keeps no copy of the message
	res, err := n.http.Do(req) // #nosec G704 -- configured host
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	_ = res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("ntfy: status %d", res.StatusCode)
	}
	return nil
}

// ntfyBody is the plain-text message: one "Label: value" line per field
// that has a value, then the message.
func ntfyBody(in contactInput) string {
	var b strings.Builder
	line := func(label, v string) {
		if v != "" {
			b.WriteString(label + ": " + v + "\n")
		}
	}
	line("Name", in.name)
	line("Shop", in.business)
	line("Phone", in.phone)
	line("Email", in.email)
	line("Partner", in.ref)
	if in.message != "" {
		b.WriteString("\n" + in.message + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
