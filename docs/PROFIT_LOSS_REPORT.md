# Profit & loss report

Reports → **Profit & loss** (`/reports/profit`). It shows, for a period and a store, how much the shop earned after the cost of what it sold, stock losses and expenses. It uses data the app already keeps. The only new thing it stores is **expenses**.

## Who sees it

- The tab and `GET /api/reports/profit` need `reports:view`, plus `sales:view_all` (it covers the whole shop) and `purchases:view` (it shows cost prices). Owners and admins have all three; billers do not.
- Exports (`/api/reports/profit/export`) need `reports:export` and the plan's report-export feature, like the other reports. Each export is audited.
- Expenses: `expenses:view` to list them, `expenses:manage` to add, edit or delete. These two permissions are new; on migrate, owner and admin roles get them automatically. Custom roles get them only when the owner ticks them.

## How the figures are worked out

All amounts are **without GST**.

| Figure | From |
|---|---|
| Sales | Sold lines of sales that are not void, dated in the period: line amount − line GST. The cart discount is already shared out to the lines. |
| Returns | Return lines dated in the period: refund − GST. |
| Net sales | Sales − returns |
| Purchase cost of items sold | Each sold unit × the cost of its batch (products that track batches and have a batch cost), otherwise × the product option's **cost price as it is now**. Returned units take their cost back off. |
| Gross profit | Net sales − purchase cost of items sold |
| Delivery charges | `sales.shipping` of those sales |
| Stock losses | At cost: write-offs (expired, damaged, recalled, other), stock adjustments that took stock out, and stock count shortages |
| Expenses | Expenses dated in the period: for one store, that store's expenses; for all stores, every expense including whole-shop ones |
| Net profit | Gross profit + delivery charges − stock losses − expenses |

These are shown but **not** counted in the profit:

- stock added by adjustments, and stock found by counts (it may be stock bought without a purchase being entered);
- write-offs with the reason "returned to supplier" (the supplier normally gives the money back);
- purchases made in the period (profit counts the cost of what was sold, not what was bought);
- GST collected (it is owed to the government).

Breakdowns by category, product and option (variant) show, for each row: quantity sold and returned, average selling price, average purchase price, revenue, cost, profit and margin.

## Known limits

- **Sale lines do not keep a copy of the cost.** If a cost price is changed later, past periods are worked out again at the new cost (except for batch-tracked items with a batch cost). Saving the cost on each sale line at checkout would fix this; it changes checkout, so it was left out of this step.
- Products sold with a **cost price of 0** make the profit too high. The report counts them, flags each row with "No cost price", and shows a warning.
- The Add and Edit Product forms have no cost price field (Add saves 0). Today cost prices come from CSV import, the variant matrix dialog, or batches. Adding a cost field to those forms is the most useful next step.

## Data

Tenant migration `00050_expenses.sql` adds the `expenses` table: day, category (free text, at most 60 characters), amount > 0, store (empty = whole shop), and note. Deleting an expense sets `deleted_at`, and every add, edit or delete is written to the audit log. The table is included in tenant exports.

## Files

- Backend: `backend/internal/reports/profit.go`, `profit_export.go`, `expenses.go`; routes in `reports.go`; permissions in `rbac/catalog.go`.
- Frontend: `frontend/src/pages/ProfitLoss.jsx`, `components/reports/ProfitBreakdown.jsx`, `components/reports/ExpensesList.jsx`, `lib/profit.js`.
- Tests: `backend/test/isolation/profit_test.go`, `frontend/src/lib/profit.test.js`.
