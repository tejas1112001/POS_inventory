package catalog

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/audit"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/money"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Moving a category's products to another category, so the category can
// be deleted (a category in use cannot be: namedDelete).
//
// POST /api/categories/{id}/move-products {toCategoryId, delete}
// moves every product (not deleted) of the category to toCategoryId and
// clears their sub-category, which belongs to the old category. With
// delete the emptied category is deleted in the same transaction. It
// needs categories:delete (the route) and products:edit (checked here).

type moveIn struct {
	ToCategoryID money.Int `json:"toCategoryId"`
	Delete       bool      `json:"delete"`
}

type moveJSON struct {
	Moved   int  `json:"moved"`
	Deleted bool `json:"deleted"`
}

const (
	qCatLive      = `SELECT name::text FROM categories WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`
	qMoveProducts = `UPDATE products SET category_id = $2, sub_category_id = NULL, updated_at = now()
		WHERE category_id = $1 AND deleted_at IS NULL`
)

func (a *API) moveCategoryProducts(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p := principal(r)
	if !p.Has("products:edit") {
		httpx.WriteError(w, r, apperr.Forbidden(apperr.CodeForbidden, "Moving products needs permission to edit products."))
		return
	}
	var in moveIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !in.ToCategoryID.Valid || in.ToCategoryID.V <= 0 {
		httpx.WriteError(w, r, apperr.Invalid("toCategoryId", "Choose the category to move the products to."))
		return
	}
	to := in.ToCategoryID.V
	if to == id {
		httpx.WriteError(w, r, apperr.Invalid("toCategoryId", "Choose a different category."))
		return
	}
	var out moveJSON
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var fromName, toName string
		if err := tx.QueryRow(r.Context(), qCatLive, id).Scan(&fromName); err != nil {
			return notFound(err)
		}
		if err := tx.QueryRow(r.Context(), qCatLive, to).Scan(&toName); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.Invalid("toCategoryId", "That category does not exist.")
			}
			return err
		}
		tag, err := tx.Exec(r.Context(), qMoveProducts, id, to)
		if err != nil {
			return err
		}
		out.Moved = int(tag.RowsAffected())
		if in.Delete {
			del, err := tx.Exec(r.Context(), qCatDelete, id)
			if err != nil {
				return err
			}
			out.Deleted = del.RowsAffected() == 1
		}
		return audit.Write(r.Context(), tx, audit.Entry{ActorID: p.UserID, Action: "category.move_products", Entity: "category",
			EntityID: strconv.FormatInt(id, 10),
			Before:   map[string]any{"category": fromName},
			After:    map[string]any{"toCategoryId": to, "toCategory": toName, "moved": out.Moved, "deleted": out.Deleted}})
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
