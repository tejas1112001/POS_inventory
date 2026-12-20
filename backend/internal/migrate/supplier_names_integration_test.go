//go:build integration

package migrate_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/tejas1112001/POS_inventory/backend/internal/migrate"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// TestSupplierNames: migration 00048 works on a shop that already has
// several suppliers with one name. They all stay as they were; only the
// mark on the later ones is new, and a further one is refused.
func TestSupplierNames(t *testing.T) {
	ctx := context.Background()
	s, err := tenancy.ScratchFor("supnam0048", time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.NoError(t, migrate.CreateScratch(ctx, tdb.MigratorDSN, s))
	t.Cleanup(func() { _ = migrate.DropScratch(context.Background(), tdb.MigratorDSN, s) })
	_, err = migrate.UpScratch(ctx, tdb.MigratorDSN, s, 47)
	require.NoError(t, err)

	conn := tdb.Admin(t)
	in := func(fn func(tx pgx.Tx) error) error {
		return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SET LOCAL search_path TO "+s.String()+", extensions"); err != nil {
				return err
			}
			return fn(tx)
		})
	}
	exec := func(sql string, args ...any) error {
		return in(func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql, args...); return err })
	}

	for _, n := range []string{"ABC Traders", "Solo", "abc traders", "  ABC \t Traders ", "Gone", "gone"} {
		require.NoError(t, exec(`INSERT INTO suppliers (name, updated_at) VALUES ($1, '2026-01-02')`, n))
	}
	require.NoError(t, exec(`UPDATE suppliers SET deleted_at = now() WHERE name = 'Gone'`))

	_, err = migrate.UpScratch(ctx, tdb.MigratorDSN, s, 48)
	require.NoError(t, err)

	var got []string
	require.NoError(t, in(func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT name || '|' || name_key || '|' || name_repeats || '|' || (updated_at = '2026-01-02') FROM suppliers ORDER BY id`)
		if err != nil {
			return err
		}
		got, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	}))
	require.Equal(t, []string{
		"ABC Traders|abc traders|false|true", "Solo|solo|false|true", "abc traders|abc traders|true|true",
		"  ABC \t Traders |abc traders|true|true", "Gone|gone|false|true", "gone|gone|false|true",
	}, got)

	require.ErrorContains(t, exec(`INSERT INTO suppliers (name) VALUES ('Abc  TRADERS')`), "suppliers_name_uq")
	require.ErrorContains(t, exec(`INSERT INTO suppliers (name) VALUES (' SOLO ')`), "suppliers_name_uq")
	require.NoError(t, exec(`INSERT INTO suppliers (name) VALUES ('New One')`))
	// Those that shared a name can still be saved.
	require.NoError(t, exec(`UPDATE suppliers SET phone = '1' WHERE name_key = 'abc traders'`))
}
