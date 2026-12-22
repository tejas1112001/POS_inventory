# Start the application (local development)

How to run the POS app on this machine: the Go backend (`backend/`) in Docker, and the React frontend (`frontend/`).

> **Dev only.** Every login below is for the local development database. This repo is public, so the passwords are in `TEST_GUIDE.md`, which stays on this computer (git ignores it).

---

## 1. What you need

| Tool | Where |
|---|---|
| Docker Desktop, with WSL integration turned on | Windows |
| GNU make | WSL (Ubuntu) |
| Node.js + npm | WSL (Node 24 via nvm; `node_modules` has the Linux packages) |
| Go 1.27.3 | WSL, only for running tests or building outside Docker |

Everything runs in a **WSL** terminal, from the project folder `~/projects/POS_inventory`.

If WSL says `docker could not be found`, start Docker Desktop first:

```sh
cd /mnt/c && cmd.exe /c start "" "C:\Program Files\Docker\Docker\Docker Desktop.exe"
```

---

## 2. First-time setup (once)

Already done on this machine. Only needed on a fresh checkout.

1. **Backend settings.** In WSL, in `backend`:

   ```sh
   cp deploy/.env.example deploy/.env
   openssl rand -base64 32      # run once per secret; never reuse a value
   ```

   Fill in every value in `deploy/.env`. Key formats: `JWT_KEYS` and `PLATFORM_JWT_KEYS` are `kid:base64` (at least 32 random bytes); `MASTER_KEYS` is exactly 32 bytes. The server refuses to start if a value is missing or weak, and names the variable.

2. **Frontend settings.** In `frontend/.env` the API line must be empty:

   ```
   VITE_API_URL=
   ```

   If it points at `http://localhost:3000` (the old Node server), the app can't reach the API and sign-in fails.

3. **Database.** In WSL, in `backend`:

   ```sh
   make up            # start the stack
   make db-init       # create database roles and schemas, apply platform migrations
   ```

4. **First Super Admin and first shop** (only if the database is empty): see `backend/README.md` → "First Super Admin (dev)" and "Tenants (dev)".

---

## 3. Start the app (every time)

**Step 1: build the frontend** (WSL):

```sh
cd ~/projects/POS_inventory/frontend
npm run build          # shop + staff app  → frontend/dist
npm run build:admin    # Super Admin console → frontend/dist-admin

cd ~/projects/POS_inventory
VITE_BASE_DOMAIN=localhost:8443 npm run build:landing   # front page → landing/dist
```

The front page at https://localhost:8443 is the landing build. Without it the page says "Website not available".

Rebuild after you change frontend code (or use hot reload, section 6).

**Step 2: start the backend stack** (WSL):

```sh
cd ~/projects/POS_inventory/backend
make up-web
```

This starts Postgres 18, Caddy (HTTPS), the S3 gateway, Mailpit and the API server (`posd`), which also serves the built frontend.

**Step 3: after pulling new code with database changes:**

```sh
make migrate-dev
```

If it stops with `tuple concurrently updated`, resume with one worker:

```sh
docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.web.yml --env-file deploy/.env \
  run --rm --no-deps --entrypoint /usr/local/bin/posctl app migrate tenants up --resume <run-id> --parallelism 1
```

**Step 4: open it in the browser.** The first time, accept Caddy's local certificate warning.

---

## 4. Addresses

| Address | What |
|---|---|
| https://localhost:8443 | Front page (MintoBill landing site) |
| https://demo-shop.localhost:8443 | Demo shop: public shop or staff sign-in, depending on the shop's Home page setting |
| https://demo-shop.localhost:8443/login | Staff sign-in for the demo shop |
| https://demo-shop.localhost:8443/dashboard | Staff dashboard (after sign-in) |
| https://admin.localhost:8443 | Super Admin console |
| http://localhost:8026 | Mailpit: every email the app sends (invites, password resets, receipts) |
| `127.0.0.1:55432` | Postgres (for a database client) |

Each shop has its own address: `https://<shop-slug>.localhost:8443`.

**Home page setting:** by default `/` sends visitors to the staff sign-in. To show the public shop at `/` instead, sign in as the owner and go to **Settings → Home page**, choose *Shop*, and pick the store. Staff always sign in at `/login`.

---

## 5. Login details (dev only)

### Demo shop: https://demo-shop.localhost:8443/login

| Role | Email | Password |
|---|---|---|
| Owner (full access) | `owner@demo.test` | see `TEST_GUIDE.md` |
| Cashier | the newest **"Invited Cashier"** on the **Users** page | see `TEST_GUIDE.md` |

To make a new cashier: as the owner, open **Users**, add a user without a password, then open the invitation email in Mailpit (http://localhost:8026) and set a password.

### Super Admin console: https://admin.localhost:8443

| Email | Password |
|---|---|
| `owner-console@posdev.test` | see `TEST_GUIDE.md` (first sign-in only) |

On the first sign-in the console asks you to:

1. choose your own password (this one then stops working),
2. scan a QR code with an authenticator app (Google Authenticator, Microsoft Authenticator, 1Password, …),
3. save the 10 recovery codes. They are shown once only.

After that, sign in with your new password plus the 6-digit code from the app. If you already did the first sign-in, use the password you chose.

### Good to know

- **Too many sign-in attempts** for the same email from the same computer are blocked for a while (error 429, or "locked"). Wait a few minutes and try again.
- Forgot a shop password? Use **Forgot password** on the sign-in page; the reset email lands in Mailpit.

---

## 6. Hot reload (optional, for frontend work)

Instead of rebuilding after every change, run Vite and let Caddy forward to it. Use the same addresses as above.

> Not yet tested with Vite running in WSL (it was tested from Windows). If the page doesn't load, go back to `npm run build` + `make up-web`.

**Shop and staff app:**

```sh
# WSL, in frontend
VITE_BEHIND_CADDY=1 npm run dev
```
```sh
# WSL, in backend
FRONTEND_UPSTREAM=host.docker.internal:5173 make up-web
```

**Super Admin console:**

```sh
# WSL, in frontend
VITE_BEHIND_CADDY=1 npm run dev:admin
```
```sh
# WSL, in backend
ADMIN_UPSTREAM=host.docker.internal:5174 make up-web
```

To go back to the built files, run `make up-web` again without the variable.

---

## 7. Stop the app

```sh
make down      # WSL, in backend
```

Your data stays in the database volume and is there next time.

---

## 8. Other useful commands (WSL, in `backend`)

| Command | What it does |
|---|---|
| `make help` | List all commands |
| `make restore-tests-dev` | Run the restore tests queued in the Super Admin console |
| `make test` | Unit tests |
| `go test -p 2 -tags integration ./...` | Integration tests (needs Docker; use `-p 1` if containers time out) |
| `make check` | Everything CI runs, except integration tests |
| `make build` | Build `bin/posd` and `bin/posctl` |

---

## 9. Troubleshooting

| Problem | Fix |
|---|---|
| `docker: command not found` in WSL | Start Docker Desktop (section 1) and check *Settings → Resources → WSL integration* |
| Browser says the site can't be reached | Is the stack running? `make up-web`. Check you used port **8443** and **https** |
| Certificate warning | Expected for local HTTPS. Accept it once per address |
| Pages load but nothing works / network errors to `localhost:3000` | `VITE_API_URL` in `frontend/.env` isn't empty. Empty it and rebuild |
| Sign-in fails with "too many attempts" | Rate limit. Wait a few minutes |
| No email arrived | Open Mailpit, http://localhost:8026. Dev emails never leave the machine |
| A change to the Caddyfile isn't picked up | Recreate the container: `make down` then `make up-web` |

---

## About the folders

`backend/` is the Go backend (renamed from `backend-go/` on 2026-11-20). The old Node.js + MongoDB backend has been removed. The root `README.md` still describes the old app and needs a rewrite.

## Notes for testing

- **Selling by the box (units) needs the new checkout.** Settings → turn on the new checkout for the shop; the old POS screen sells in single units only.
- **GST per sale** starts once the shop has a GST state (Settings) and a GSTIN; stores in other states set their own on the Stores page.
- **Super Admin sign-in** currently needs only the password: MFA is switched off in `backend/deploy/.env` (`PLATFORM_MFA_DISABLED=true`).
