# Demo org: Veluno

> **This file holds demo-shop passwords.** Use them only for the Veluno demo shop, never for a real shop or account.

## Status (2026-12-18)

- [x] Seed built and tested on the local stack: https://veluno.localhost:8443. A second run adds nothing. No emails are sent (only the shop's welcome email).
- [x] Image list and prompts: `DEMO_IMAGES.md` (53 images)
- [ ] **Live shop on mintobill.com: not done yet.** It needs the steps below.

## Logins

| | Value |
|---|---|
| Live shop address | https://veluno.mintobill.com |
| Owner email | `store@veluno.com` |
| Owner password | `Veluno@12345` |

- The password `Veluno@1234` (11 characters) was asked for, but the app refuses it. Passwords need **12 or more** characters, so `Veluno@12345` is used instead.
- **Staff:** `manager@veluno.com` (Store Manager) and `cashier@veluno.com` (Biller). Their password is whatever `SEED_STAFF_PASSWORD` is set to when the seed runs (12+ characters). Write it here: `______________`

## To do

### 1. Give access to the live server (pick one)

- **A. SSH key:** put the deploy key (`MINTOBILL_SSH_KEY`, the one that logs in as `root@66.116.232.174`) on this computer and give Claude its path. For example `C:\Users\DevanshuPatil\.ssh\mintobill_ed25519`. Claude then does these on the server:
  - checks which plans exist
  - creates the shop with `posctl`
- **B. Super Admin console:** sign in yourself (it needs your authenticator code) and create a shop:
  - slug `veluno`
  - name `Veluno`
  - owner `store@veluno.com`
  - a plan with **2+ stores**, the **online shop** and every module

### 2. Set the owner password

- Creating the shop sends a welcome email to `store@veluno.com`, with a set-password link that works for 7 days. Open it and set `Veluno@12345`, or paste the link to Claude.
- **Check first:** do we own `veluno.com` and can we read that inbox? If not, the email goes to a stranger. In that case, use an address we control as the owner email instead.

### 3. Pictures (optional, decide before the live run)

- Generate the 53 images from `DEMO_IMAGES.md` into `D:\POS_inventory\demo-images\`.
- Product, category and brand pictures attach **only when the seed first creates them**.
- The shop logo, store logos and banners can be added by running the seed again later.
- No pictures? Run the seed without `-images`.

### 4. Run the seed (about 5 minutes)

Go isn't installed on this computer, so run it through Docker:

```sh
cd D:/POS_inventory/backend
MSYS_NO_PATHCONV=1 docker run --rm -v "D:/POS_inventory/backend:/src" -v "D:/POS_inventory/demo-images:/images" \
  -v posd-gocache:/root/go -w /src -e SEED_PASSWORD='Veluno@12345' -e SEED_STAFF_PASSWORD='<12+ chars>' \
  golang:1.27 go run ./tools/seed -kind veluno -url https://veluno.mintobill.com -email store@veluno.com -images /images
```

- It is safe to run again: it only adds what is missing.
- `go run ./tools/seed -list-images` prints the picture paths it looks for.

### 5. Check the live shop

- [ ] Dashboard shows sales, top products and low stock
- [ ] Both stores: Veluno Koramangala and Veluno Indiranagar
- [ ] Online shop opens and shows the featured products
- [ ] The cashier can sign in and sees only the till pages
- [ ] Expiry report: near-expiry, expired, on-hold and recalled batches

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
- **Not committed yet.**

## Local copy (for testing)

- **Start:** `cd backend && POSTGRES_HOST_PORT=55433 docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d`. Port 55433 is used because another project's container already uses 55432.
- **Shop:** https://veluno.localhost:8443, owner `store@veluno.com` / `Veluno@12345`
- **Staff:** the local test used `Veluno@Staff2026`
- **Mail:** Mailpit at http://127.0.0.1:8026
