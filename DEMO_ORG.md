# Demo org: Veluno

> **This repo is public, so never write passwords in this file.** Keep them in a password manager.

## Status (2026-12-24)

- [x] Seed built and tested on the local stack (now https://veluno.localhost:8443). A second run adds nothing. The seed sends no emails; creating the shop sends the welcome email.
- [x] Image list and prompts: `DEMO_IMAGES.md` (53 images). **Not used on the live shop:** it was seeded without pictures.
- [x] **Live shop created and seeded on 2026-12-24:** https://veluno.mintobill.com
- [x] **Renamed from Minto Mart to Veluno on 2026-12-24** (see "Rename to Veluno" below). The old address https://minto-mart.mintobill.com redirects to the new one until 2027-12-24.

## Logins

| | Value |
|---|---|
| Live shop address | https://veluno.mintobill.com (the main address shows the online shop; staff sign in at `/login`) |
| Online shops | Koramangala at `/` (also `/shop/main`), Indiranagar at `/shop/veluno-indiranagar` |
| Owner email | `support.mintobill@gmail.com` |
| Owner password | Not stored here (the owner set it from the welcome email) |
| Staff | `manager@mintobill.com` (Store Manager) and `cashier@mintobill.com` (Biller), one shared password, not stored here |

- Passwords need **12 or more** characters. Don't reuse the old demo passwords: they are still in this repo's public git history.
- The staff password is whatever `SEED_STAFF_PASSWORD` was set to when the seed ran. Don't write it here.
- The owner email can't be changed after a shop is made. `store@mintobill.com` was not used because nobody could confirm that inbox.

## Plan

- **Free Trial** (`trial`), 14 days, ends about **2027-01-07**. After that the shop becomes read-only unless it is moved to a paid plan.
- The live site has no `custom` plan. Growth and Shop Pro start read-only until paid, and the seed can't run on a read-only shop.

## How the live shop was made (2026-12-24)

1. Database backup, then on the server: `bilmitra-ctl tenant provision --slug minto-mart --name "Minto Mart" --owner-email support.mintobill@gmail.com --owner-name "Minto Mart" --plan trial`
2. The owner set the password from the welcome email.
3. The seed, run from main (`8de187b`, then still `-kind minto-mart`), without pictures:

```sh
cd backend
SEED_PASSWORD='<owner password>' SEED_STAFF_PASSWORD='<12+ chars>' \
  go run ./tools/seed -kind veluno -url https://veluno.mintobill.com -email support.mintobill@gmail.com
```

4. Settings → Shop: "What the main address shows" set to the online shop.

- The seed is safe to run again: it only adds what is missing.
- Pictures for products, categories and brands attach **only when the seed first creates them**, so on this shop they now have to be added by hand. The shop logo, store logos and banners can still be added by running the seed again with `-images` (`go run ./tools/seed -list-images` prints the paths it looks for).
- Without Go, run the seed through Docker: `docker run --rm -v "<repo>/backend:/src" -w /src -e SEED_PASSWORD=... -e SEED_STAFF_PASSWORD=... golang:1.27 go run ./tools/seed ...` (on Git Bash, put `MSYS_NO_PATHCONV=1` in front).

## Rename to Veluno (2026-12-24)

- **On the server** (database backup first): the subdomain `minto-mart` → `veluno` and the shop name → `Veluno`, done in SQL the same way as the console's "change subdomain". The old address redirects for 365 days, and both changes are in the platform audit log under `tejas.shinde.office@gmail.com`, marked as done by Claude on the server.
- **In the shop** (as the owner): business and legal name (Veluno Lifestyle Pvt Ltd), invoice prefix `VEL`, receipt header and footer, both store names, Indiranagar's online shop address (`veluno-indiranagar`), the Koramangala shop description, the label layout, the brand Veluno Essentials, the campaign draft and the owner's display name.
- **Kept as they were:**
  - Invoices made before the rename keep their `MM-` numbers; new ones start with `VEL-`.
  - The old Indiranagar link `/shop/minto-mart-indiranagar` no longer works (store addresses don't redirect).
  - The seed's internal codes keep the old name: SKUs `SD-MM-…`, purchase references `SEED-MI-…` and its duplicate-guard keys. New codes would make a re-run add everything again.

## Checks on the live shop (2026-12-24)

- [x] Dashboard shows sales (about ₹3.5 lakh, 79 orders), low stock (2), customers with dues (4) and batch alerts
- [x] Both stores: Veluno Koramangala and Veluno Indiranagar
- [x] Online shop is on for both stores with all 34 products and 8 featured products each. On the live shop, Indiranagar's 8 were picked by hand from the 10 products it has in stock (tote bag, copper bottle, candle, hand wash, filter coffee, Assam tea, dark chocolate, almonds); the seed now does the same itself (`branchFeatured` in `backend/tools/seed/demo.go`). The seed used to mark a 9th product (groundnut oil) in Koramangala; it was unmarked on the live shop too on 2026-12-24.
- [x] The cashier can sign in, sees only their own sales and can't open purchases
- [x] Expiry: expired, near-expiry, on-hold and recalled batches
- [x] Only one email was sent: the welcome email

## What the seed creates

See the "What the demo shop contains" table in `DEMO_IMAGES.md`. In short:

- **Catalogue:** 34 products (77 sizes and colours), 9 categories, 6 brands, 6 attributes
- **Stores:** 2
- **Contacts:** 4 suppliers, 14 customers
- **Purchases:** 7 (paid, part paid, unpaid, part received, on order)
- **Sales:** about 78 (cash, UPI, card, split, credit, store credit, pending)
- **After the sale:** returns and an exchange
- **Stock:** a stock count, an adjustment
- **Batches:** quarantine, recall, write-off
- **Staff:** a manager role and 2 staff
- **Online shop:** on
- **Email:** one campaign draft (never sent)

## Code

- `backend/tools/seed/veluno.go`: the Veluno data
- `backend/tools/seed/demo.go`: the extra demo steps and picture uploads
- Small changes in `main.go` and `data.go`
- The first version, named Veluno, was committed on 2026-12-18 (`ddae638`). It was renamed to Minto Mart on 2026-12-20 (`aeda35b`) and back to Veluno on 2026-12-24.

## Local copy (for testing)

- **Start:** `cd backend && POSTGRES_HOST_PORT=55433 docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d`. Port 55433 is used because another project's container already uses 55432.
- **Shop:** https://veluno.localhost:8443, owner `store@mintobill.com`. Renamed from Minto Mart on 2026-12-24 like the live shop (local Super Admin `admin@posdev.test` in its audit log). The old https://minto-mart.localhost:8443 redirects, but locally the redirect drops the `:8443` port, so type the new address. Set your own passwords; don't write them here.
- **Old local shop:** a computer that ran the first version still has `veluno.localhost` with the old name and login.
- **Mail:** Mailpit at http://127.0.0.1:8026, **unless** an SMTP login is saved on the Super Admin email settings page. Then the local stack sends **real** email.
