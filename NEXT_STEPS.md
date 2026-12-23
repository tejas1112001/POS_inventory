# Next steps

Last updated: 2026-12-05. `main` is at `a8a4c75`, and CI on `main` is green again: PR #36 fixed `TestConsoleRouteMatrix`, which had been red since `4ac6fb9`. The live site runs release `20261205174639-7620896` (the catalog fixes, PR #35).

## 1. Checks for the owner

- [ ] **Catalog fixes (PR #35, live 2026-12-05).** Check by hand on the live test shops:
  - Add Product: "+ Add New" for category, sub-category, brand, unit and supplier (the new record is selected). Also check Generate barcode, discount "None", picture errors, manufacturing/expiry dates and the HSN field.
  - Edit Product keeps the HSN code and dates.
  - New Purchase: "+ Add New" supplier.
  - Categories, brands and units:
    - product counts and View
    - deleting one in use is refused
    - for a category: "Move and delete"
  - Units: the UQC dropdown searches by code and name.
  - Customers and suppliers: the phone rules. The walk-in customer needs no phone, and a shared customer number only warns.
  - Both checkout screens: "Choose option" offers one dropdown per size or colour. test-clothing has the best products for this.
- [ ] **Browser check of Phase 3 pharmacy** (items 1–8): the "How to check" steps in `docs/UI_CHECKLIST.md`. The live test-pharmacy shop is seeded.
- [ ] **Questions for the pharmacy.** `docs/INDUSTRY_PHASE3B_PHARMACY_COMPLIANCE_DESIGN.md`: the points marked (LAW) need the shop's pharmacist or lawyer.

## 2. Waiting for the owner's go-ahead

| Topic | State |
|---|---|
| Pharmacy 3b step 2: schedule H / H1 / X drugs, registers, pharmacist role and approval, 8-year retention | Design approved 2026-11-21. Step 1 (strict MRP for every shop) is live since 2026-11-24 (PR #29). Step 2 starts on the owner's word |
| Drug licence number on the invoice | The same legal review. A free-text receipt footer works meanwhile |
| Supplier returns with debit notes | Later. For now, write off with reason "returned to supplier" |
| Transfers of batches between stores | Later (D5) |
| Reading batch and expiry from 2D (GS1 DataMatrix) pack codes | Later (Q17) |
| New checkout screen | Built but off in every shop (`newCheckout`); the old POS is in use |
| Roadmap Phase 2 (clothing/footwear as its own phase), Phase 4+ (electronics, salon, restaurant, …) | Not started. See `docs/REACTRONPOS_INDUSTRY_FIT_AND_EXPANSION_PLAN.md` §11 |

## 3. Live server

- [ ] **Storage:** live files moved to Cloudflare R2 (private bucket `mintobill-files`) on 2026-12-23. Left: one normal picture upload on a live shop, then, with the owner's OK, turn off the old store on the server (`bilmitra-s3`) and remove its files.
- [ ] **Server naming:** mintobill.com runs on the old BilMitra layout (`/var/www/bilmitra`, `bilmitra.service`, `bilmitra-ctl`). `migrate-to-mintobill.sh` has not been run, so `backend/deploy/vps/deploy.sh` is used through a copy with the bilmitra paths. Running the migration would let the repo script work as it is.
- [ ] **Landing site inputs from the owner:**
  - callback hours
  - plan prices, limits and the yearly saving
  - terms and privacy text: once it is in, remove the noindex line for `/terms` and `/privacy` in the nginx `$mintobill_robots` map
  - whether the "Rolling out" tools and the pharmacy MRP note are still current
  - social profiles
- [x] SEO is on since 2026-12-02. The test shops, `/terms` and `/privacy` stay noindex.

## 4. Known issues

- [ ] **Phones saved before 2026-12-05:** customers or suppliers with no phone, or one that breaks the new rules, still load. They need a valid phone the next time they are edited.
- [ ] **Deleted categories, brands or units still on products:** before PR #35, a record that products used could be deleted. Those products then fail to save until they get another category, brand or unit. A read-only count on the live shops would show whether any exist.

## 5. Housekeeping

- [ ] **Dependabot pull requests:**
  - #32: Postgres 18.6 → 19.0 for `backend/deploy`. This is a major version, so plan it with the server's database cluster.
  - #33: Go modules
  - #34: npm, 21 updates

  Merge each after a full test run.
- [ ] **Merged branches still on GitHub:** `landing_dev`, `landing_main`, `deploy/bilmitra-vps`, `chore/seed-tool`, `feat/strict-mrp`, `landing/pricing-update`, `ui/teal-theme` and one Dependabot branch. Delete them on the owner's word.
- [ ] **Old files (owner's call):**
  - `USER_GUIDE.md`, `docs/PRD.md`, `docs/TRD.md`, `docs/ui-audit/` (50 MB) and `.pgdata/` (old Node-era data)
  - `README.md` still describes the old Node/Mongo stack
  - `START_APPLICATION.md` is untracked
