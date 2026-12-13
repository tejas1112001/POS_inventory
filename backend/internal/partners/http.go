package partners

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/obs"
)

// CookieName is the partner portal session cookie: host-only, HttpOnly,
// Secure, SameSite=Strict.
const CookieName = "__Host-mbp"

// bodyLimit caps a portal request body.
const bodyLimit = 64 << 10

// HTTP serves the public partner API on the main address
// (/api/partners/*) and the console API (/api/platform/partner*).
type HTTP struct {
	svc     *Service
	net     httpx.Network
	metrics *obs.Metrics
}

// NewHTTP creates the handlers.
func NewHTTP(svc *Service, n httpx.Network, m *obs.Metrics) *HTTP {
	return &HTTP{svc: svc, net: n, metrics: m}
}

func (h *HTTP) meta(r *http.Request) Meta {
	return Meta{IP: h.net.ClientIP(r), UserAgent: r.UserAgent(), RequestID: httpx.RequestID(r.Context())}
}

func (h *HTTP) limiter(name string, n int, per time.Duration) func(http.Handler) http.Handler {
	return httprate.NewRateLimiter(n, per,
		httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
			return name + ":" + httprate.CanonicalizeIP(h.net.ClientIP(r).String()), nil
		}),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			if h.metrics != nil {
				h.metrics.RateLimited.WithLabelValues(name).Inc()
			}
			httpx.WriteError(w, r, apperr.RateLimited(apperr.CodeRateLimited, per))
		})).Handler
}

// csrf: every state-changing portal request must come from a page of this
// exact origin and carry the custom header (a cross-site form cannot set it).
func (h *HTTP) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Requested-With") != "fetch" || !h.net.SameOrigin(r) {
			httpx.WriteError(w, r, apperr.Forbidden(apperr.CodeForbidden, "Cross-site request refused"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

type principalKey struct{}

func principalFrom(ctx context.Context) Principal {
	p, _ := ctx.Value(principalKey{}).(Principal)
	return p
}

func (h *HTTP) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(CookieName)
		if err != nil {
			httpx.WriteError(w, r, errNotSignedIn())
			return
		}
		p, err := h.svc.Authenticate(r.Context(), c.Value)
		if err != nil {
			if e, ok := apperr.As(err); ok && e.Kind == apperr.KindUnauthenticated {
				clearCookie(w)
			}
			httpx.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	})
}

func (h *HTTP) setCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: token, Path: "/", HttpOnly: true, Secure: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int(h.svc.cfg.SessionMax.Seconds())})
}

func clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", HttpOnly: true, Secure: true,
		SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

// Mount registers /api/partners/* on the main address's API router.
func (h *HTTP) Mount(api chi.Router) {
	api.Route("/partners", func(r chi.Router) {
		r.Use(httpx.BodyLimit(bodyLimit))
		r.Group(func(pub chi.Router) {
			pub.Use(h.csrf)
			pub.With(h.limiter("partner_apply_code", 10, time.Hour)).Post("/apply/code", h.applyCode)
			pub.With(h.limiter("partner_apply", 30, time.Hour)).Post("/apply", h.apply) // room for mistyped codes
			pub.With(h.limiter("partner_login", 10, time.Minute)).Post("/auth/login", h.login)
			pub.With(h.limiter("partner_setup", 10, time.Minute)).Post("/auth/password/setup", h.setPassword)
			pub.With(h.limiter("partner_forgot", 5, time.Hour)).Post("/auth/password/forgot", h.forgot)
			pub.Post("/auth/logout", h.logout)
		})
		r.Group(func(p chi.Router) {
			p.Use(h.authenticate)
			p.Get("/me", h.me)
			p.Get("/dashboard", h.dashboard)
			p.Get("/leads", h.leads)
			p.With(h.csrf, h.limiter("partner_lead", 60, time.Hour)).Post("/leads", h.createLead)
			p.Get("/commissions", h.commissions)
			p.Get("/payouts", h.payouts)
		})
	})
}

// applyCode checks an application and emails a code to its address.
func (h *HTTP) applyCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Application
		Website string `json:"website"` // spam trap: people never fill it
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if in.Website != "" {
		httpx.WriteJSON(w, http.StatusOK, newCodeRequest())
		return
	}
	out, err := h.svc.RequestEmailCode(r.Context(), in.Application)
	respond(w, r, out, err)
}

func (h *HTTP) apply(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Application
		EmailProof
		Website string `json:"website"` // spam trap: people never fill it
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if in.Website != "" {
		httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if err := h.svc.Apply(r.Context(), in.Application, in.EmailProof); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *HTTP) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	tok, err := h.svc.Login(r.Context(), in.Email, in.Password, h.meta(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.setCookie(w, tok)
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *HTTP) setPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	tok, err := h.svc.SetPassword(r.Context(), in.Token, in.Password, h.meta(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.setCookie(w, tok)
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *HTTP) forgot(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.svc.ForgotPassword(r.Context(), in.Email); err != nil {
		httpx.LoggerFrom(r.Context()).WarnContext(r.Context(), "partner reset not queued", slog.Any("err", err))
	}
	// The same answer whether or not the email is a partner's.
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *HTTP) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		if err := h.svc.Logout(r.Context(), c.Value); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *HTTP) me(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Me(r.Context(), principalFrom(r.Context()))
	respond(w, r, out, err)
}

func (h *HTTP) dashboard(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Dashboard(r.Context(), principalFrom(r.Context()))
	respond(w, r, out, err)
}

func (h *HTTP) leads(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Leads(r.Context(), principalFrom(r.Context()))
	respond(w, r, out, err)
}

func (h *HTTP) createLead(w http.ResponseWriter, r *http.Request) {
	var in LeadInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out, err := h.svc.CreateLead(r.Context(), principalFrom(r.Context()), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *HTTP) commissions(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Commissions(r.Context(), principalFrom(r.Context()))
	respond(w, r, out, err)
}

func (h *HTTP) payouts(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Payouts(r.Context(), principalFrom(r.Context()))
	respond(w, r, out, err)
}

func respond(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}
