# Demo org: Minto Mart

> **This repo is public, so never write passwords in this file.** Keep them in a password manager.

## Status (2026-12-20)

- [x] Seed built and tested on the local stack: https://minto-mart.localhost:8443. A second run adds nothing. The seed sends no emails; creating the shop sends the welcome email.
- [x] Image list and prompts: `DEMO_IMAGES.md` (53 images)
- [ ] **Live shop on mintobill.com: not done yet.** It needs the steps below.

## Logins

| | Value |
|---|---|
| Live shop address | https://minto-mart.mintobill.com |
| Owner email | `store@mintobill.com` |
| Owner password | Not stored here. Choose a new one |

- Passwords need **12 or more** characters. Don't reuse the old demo passwords: they are still in this repo's public git history.
- **Staff:** `manager@mintobill.com` (Store Manager) and `cashier@mintobill.com` (Biller). Their password is whatever `SEED_STAFF_PASSWORD` is set to when the seed runs (12+ characters). Don't write it here.

## To do

### 1. Give access to the live server (pick one)

- **A. SSH key:** put the deploy key (`MINTOBILL_SSH_KEY`, the one that logs in as `root@66.116.232.174`) on this computer and give Claude its path. For example `C:\Users\DevanshuPatil\.ssh\mintobill_ed25519`. Claude then does these on the server:
  - checks which plans exist
  - creates the shop with `posctl`
- **B. Super Admin console:** sign in yourself (it needs your authenticator code) and create a shop:
  - slug `minto-mart`
  - name `Minto Mart`
  - owner `store@mintobill.com`
  - plan **Free Trial** (`trial`) or **Custom** (`custom`): both start with a 14-day trial and allow 2+ stores, the online shop and the staff logins. **Not Growth or Shop Pro:** those start read-only until paid, and the seed can't run on a read-only shop.
  - after the trial the shop becomes read-only unless it is moved to an active plan

### 2. Set the owner password

- Creating the shop sends a welcome email to `store@mintobill.com`, with a set-password link that works for 7 days. Open it and set the new password.
- **Check first:** does the `store@mintobill.com` inbox exist, and can we read it? If not, use another address we control as the owner email instead.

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
  -v posd-gocache:/root/go -w /src -e SEED_PASSWORD='<owner password>' -e SEED_STAFF_PASSWORD='<12+ chars>' \
  golang:1.27 go run ./tools/seed -kind minto-mart -url https://minto-mart.mintobill.com -email store@mintobill.com -images /images
```

- It is safe to run again: it only adds what is missing.
- `go run ./tools/seed -list-images` prints the picture paths it looks for.

### 5. Check the live shop

- [ ] Dashboard shows sales, top products and low stock
- [ ] Both stores: Minto Mart Koramangala and Minto Mart Indiranagar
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

- `backend/tools/seed/mintomart.go`: the Minto Mart data
- `backend/tools/seed/demo.go`: the extra demo steps and picture uploads
- Small changes in `main.go` and `data.go`
- The first version, under the old name Veluno, was committed on 2026-12-18 (`ddae638`). It was renamed to Minto Mart on 2026-12-20.

## Local copy (for testing)

- **Start:** `cd backend && POSTGRES_HOST_PORT=55433 docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d`. Port 55433 is used because another project's container already uses 55432.
- **Shop:** https://minto-mart.localhost:8443, owner `store@mintobill.com`. Set your own passwords; don't write them here.
- **Old local shop:** a computer that ran the first version still has `veluno.localhost` with the old name and login.
- **Mail:** Mailpit at http://127.0.0.1:8026, **unless** an SMTP login is saved on the Super Admin email settings page. Then the local stack sends **real** email.
