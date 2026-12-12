package partners

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/platform"
)

// MountConsole implements platform.ConsoleModule: the partner program's
// console API. Reading needs partners:view; applications, leads and shop
// links partners:manage; rules, approvals and payouts partners:payouts,
// with step-up for anything that sets or moves money.
func (h *HTTP) MountConsole(r chi.Router, g platform.ConsoleGuard) {
	view, manage, pay := g.Need(platform.PermPartnersView), g.Need(platform.PermPartnersManage), g.Need(platform.PermPartnersPayouts)

	r.With(view).Get("/partners", h.cList)
	r.With(view).Get("/partners/{pid}", withID("pid", h.cGet))
	r.With(manage).Post("/partners/{pid}/approve", withID("pid", h.cApprove))
	r.With(manage).Post("/partners/{pid}/reject", withID("pid", h.cReject))
	r.With(manage).Post("/partners/{pid}/suspend", withID("pid", h.cSuspend))
	r.With(manage).Post("/partners/{pid}/reactivate", withID("pid", h.cReactivate))
	r.With(manage).Post("/partners/{pid}/setup-link", withID("pid", h.cSetupLink))
	r.With(pay, g.StepUp).Put("/partners/{pid}/rule", withID("pid", h.cSetRule))

	r.With(view).Get("/partner-leads", h.cLeads)
	r.With(manage).Patch("/partner-leads/{lid}", withID("lid", h.cUpdateLead))
	r.With(manage).Post("/partner-leads/{lid}/link", withID("lid", h.cLinkLead))

	r.With(view).Get("/partner-rules", h.cRules)
	r.With(pay, g.StepUp).Post("/partner-rules", h.cCreateRule)
	r.With(pay, g.StepUp).Patch("/partner-rules/{rid}", withID("rid", h.cUpdateRule))

	r.With(view).Get("/partner-commissions", h.cCommissions)
	r.With(pay).Post("/partner-commissions/sync", h.cSync)
	r.With(pay, g.StepUp).Post("/partner-commissions/approve", h.cApproveCommissions)
	r.With(pay, g.StepUp).Post("/partner-commissions/{cid}/cancel", withID("cid", h.cCancelCommission))
	r.With(pay, g.StepUp).Post("/partner-commissions/{cid}/refund", withID("cid", h.cRefundCommission))

	r.With(view).Get("/partner-payouts", h.cPayouts)
	r.With(pay, g.StepUp).Post("/partner-payouts", h.cCreatePayout)

	r.With(view).Get("/partner-report", h.cReport)
}

func idParam(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	return id, err == nil && id > 0
}

// withID runs fn with a positive numeric path parameter (else 404).
func withID(name string, fn func(w http.ResponseWriter, r *http.Request, id int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idParam(r, name)
		if !ok {
			httpx.WriteError(w, r, apperr.NotFound())
			return
		}
		fn(w, r, id)
	}
}

func queryID(r *http.Request, name string) int64 {
	id, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return max(id, 0)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := httpx.DecodeJSON(r, v); err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	return true
}

type noteBody struct {
	Note string `json:"note"`
}

func (h *HTTP) cList(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListPartners(r.Context(), r.URL.Query().Get("status"), r.URL.Query().Get("q"))
	respond(w, r, out, err)
}

func (h *HTTP) cGet(w http.ResponseWriter, r *http.Request, id int64) {
	out, err := h.svc.GetPartner(r.Context(), id)
	respond(w, r, out, err)
}

func (h *HTTP) cApprove(w http.ResponseWriter, r *http.Request, id int64) {
	var in noteBody
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.Approve(r.Context(), platform.ActorFrom(r.Context()), id, in.Note, h.meta(r))
	respond(w, r, out, err)
}

func (h *HTTP) cReject(w http.ResponseWriter, r *http.Request, id int64) {
	var in noteBody
	if !decode(w, r, &in) {
		return
	}
	err := h.svc.Reject(r.Context(), platform.ActorFrom(r.Context()), id, in.Note, h.meta(r))
	respond(w, r, map[string]bool{"ok": true}, err)
}

func (h *HTTP) cSuspend(w http.ResponseWriter, r *http.Request, id int64) { h.suspend(w, r, id, true) }
func (h *HTTP) cReactivate(w http.ResponseWriter, r *http.Request, id int64) {
	h.suspend(w, r, id, false)
}

func (h *HTTP) suspend(w http.ResponseWriter, r *http.Request, id int64, on bool) {
	var in noteBody
	if !decode(w, r, &in) {
		return
	}
	err := h.svc.SetSuspended(r.Context(), platform.ActorFrom(r.Context()), id, on, in.Note, h.meta(r))
	respond(w, r, map[string]bool{"ok": true}, err)
}

func (h *HTTP) cSetupLink(w http.ResponseWriter, r *http.Request, id int64) {
	out, err := h.svc.ResendSetup(r.Context(), platform.ActorFrom(r.Context()), id, h.meta(r))
	respond(w, r, out, err)
}

func (h *HTTP) cSetRule(w http.ResponseWriter, r *http.Request, id int64) {
	var in struct {
		RuleID *int64 `json:"ruleId"`
	}
	if !decode(w, r, &in) {
		return
	}
	err := h.svc.SetPartnerRule(r.Context(), platform.ActorFrom(r.Context()), id, in.RuleID, h.meta(r))
	respond(w, r, map[string]bool{"ok": true}, err)
}

func (h *HTTP) cLeads(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.svc.ListLeads(r.Context(), q.Get("status"), queryID(r, "partner"), q.Get("q"))
	respond(w, r, out, err)
}

func (h *HTTP) cUpdateLead(w http.ResponseWriter, r *http.Request, id int64) {
	var in LeadPatch
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.UpdateLead(r.Context(), platform.ActorFrom(r.Context()), id, in, h.meta(r))
	respond(w, r, out, err)
}

func (h *HTTP) cLinkLead(w http.ResponseWriter, r *http.Request, id int64) {
	var in struct {
		Slug string `json:"slug"`
	}
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.LinkLead(r.Context(), platform.ActorFrom(r.Context()), id, in.Slug, h.meta(r))
	respond(w, r, out, err)
}

func (h *HTTP) cRules(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Rules(r.Context())
	respond(w, r, out, err)
}

func (h *HTTP) cCreateRule(w http.ResponseWriter, r *http.Request) {
	var in RuleInput
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.CreateRule(r.Context(), platform.ActorFrom(r.Context()), in, h.meta(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *HTTP) cUpdateRule(w http.ResponseWriter, r *http.Request, id int64) {
	var in RulePatch
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.UpdateRule(r.Context(), platform.ActorFrom(r.Context()), id, in, h.meta(r))
	respond(w, r, out, err)
}

func (h *HTTP) cCommissions(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListCommissions(r.Context(), r.URL.Query().Get("status"), queryID(r, "partner"))
	respond(w, r, out, err)
}

func (h *HTTP) cSync(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.SyncCommissions(r.Context())
	respond(w, r, out, err)
}

func (h *HTTP) cApproveCommissions(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if !decode(w, r, &in) {
		return
	}
	n, err := h.svc.ApproveCommissions(r.Context(), platform.ActorFrom(r.Context()), in.IDs, h.meta(r))
	respond(w, r, map[string]int{"approved": n}, err)
}

func (h *HTTP) cCancelCommission(w http.ResponseWriter, r *http.Request, id int64) {
	var in noteBody
	if !decode(w, r, &in) {
		return
	}
	err := h.svc.CancelCommission(r.Context(), platform.ActorFrom(r.Context()), id, in.Note, h.meta(r))
	respond(w, r, map[string]bool{"ok": true}, err)
}

func (h *HTTP) cRefundCommission(w http.ResponseWriter, r *http.Request, id int64) {
	var in RefundInput
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.RecordRefund(r.Context(), platform.ActorFrom(r.Context()), id, in, h.meta(r))
	respond(w, r, out, err)
}

func (h *HTTP) cPayouts(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListPayouts(r.Context(), queryID(r, "partner"))
	respond(w, r, out, err)
}

func (h *HTTP) cCreatePayout(w http.ResponseWriter, r *http.Request) {
	var in PayoutInput
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.CreatePayout(r.Context(), platform.ActorFrom(r.Context()), in, h.meta(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *HTTP) cReport(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Report(r.Context())
	respond(w, r, out, err)
}
