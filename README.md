# ODS Quiz Auth API

Authentication API for ODS Quiz. It uses Go, Fiber, GORM, and PostgreSQL.

## Run locally

Prerequisites:

- Go version declared in `go.mod`.
- PostgreSQL listening on `127.0.0.1:5432`.
- A local database and role that match your `.env.local` credentials.

Check that PostgreSQL is available:

```bash
pg_isready -h 127.0.0.1 -p 5432
```

Create the local configuration once:

```bash
cp .env.example .env.local
```

Set the values in `.env.local` without committing it:

```dotenv
PORT=8080
JWTSecret=local-development-secret
DB_HOST=127.0.0.1
DB_PORT=5432
DB_USER=your_local_user
DB_PASSWORD=your_local_password
DB_NAME=odsquiz
DB_SSLMODE=disable
SERVICE_TOKEN=local-service-token
```

Run the API:

```bash
go run ./cmd/api
```

At startup, the API checks the database connection, retries transient failures
with exponential backoff, and runs its GORM migration. Verify it in another
terminal:

```bash
curl --fail-with-body http://127.0.0.1:8080/health
```

Expected response:

```text
ok
```

## Validation

```bash
go test ./...
go vet ./...
docker build -t odsquiz-auth .
```

## API paths

- `POST /api/auth/signup` (legacy alias `POST /signup`)
- `POST /api/auth/login` (legacy alias `POST /login`)
- `GET /api/auth/me`
- `PATCH /api/auth/me`
- `POST /api/auth/guardian`
- `GET /api/auth/dependents`
- `POST /api/auth/dependents/:id/approve`
- `DELETE /api/auth/dependents/:id`
- `GET /health`

The public load balancer exposes this service through `/api/auth/*`.

Signup accepts only `name`, `email`, `password`, `cep`, `city`, `state`,
`birth_date`, `guardian_email` and `terms_version`; every new account gets the
`user` role. `terms_version` is the
version of the terms of use and privacy policy the user accepted; without it,
signup answers `400 {"code":"terms_not_accepted"}`. The service stores it with
the acceptance time.

Signup and profile updates validate each field and answer `400` with a field
code: `invalid_name` (letters joined by spaces, hyphens, apostrophes or periods;
2 to 100 characters), `invalid_email`, `invalid_password` (8 to 72 bytes; login
does not check it), `invalid_state`, `invalid_city` (a municipality of the state
in the IBGE list, stored with its official name), `invalid_cep` (8 digits, not
all equal) and `cep_state_mismatch` (the CEP's first digit, its postal zone,
does not cover the state). Emails are stored and looked up in lowercase. The
municipality list lives in `internal/places/municipalities.json`, taken from the
IBGE localities API. User responses include `role` (`user` or `admin`). A suspended account receives
`403 {"code":"account_suspended"}` from login and from both `/api/auth/me`
routes. Roles and suspensions are read from the database on each request; the
JWT does not carry them.

## Internal routes

The service is the only one with access to the accounts: its database role
owns the `auth` schema and no other role reaches it. The other APIs ask for
what they need on `/internal/*`, with the shared `SERVICE_TOKEN` in the
`X-Service-Token` header; without the token configured, every call gets `403`.
The Cloudflare Worker never forwards these paths, and searches travel in the
body so names and e-mails stay out of the request logs.

- `GET /internal/users/:id`: id, name, e-mail, role and suspension.
- `GET /internal/users/:id/place`: only the UF, the city and whether the
  account is suspended. It is all the quiz receives.
- `GET /internal/users/:id/dependents/:dependentId`: whether `id` is the
  approved guardian of an account still under 16.
- `POST /internal/users/find` `{"email"}`, `/lookup` `{"ids"}`,
  `/match-emails` `{"email"}` (part of it) and `/list` (the admin's filters).
- `POST /internal/users/:id/suspend` `{"reason","suspended_at"}`,
  `POST /internal/users/:id/reactivate` and `PUT /internal/users/:id/role`
  `{"role"}`: moderation. An administrator cannot be suspended, nor a suspended
  account promoted. The audit log and the reason's rules are the admin's.
- `POST /internal/metrics/overview`, `/timeseries` and `/places`: account
  numbers for the admin dashboard.

## Accounts under 16

Signup asks for `birth_date` (`YYYY-MM-DD`, not in the future and at most 120
years ago, else `invalid_birth_date`). Ages are counted on the date in Brazil.
Accounts created before birth dates were asked have none and are treated as
16 or older, as their owners declared then.

Someone under 16 (`services.GuardianAge`) must give `guardian_email`, the
e-mail of an existing account of an adult: empty gives `guardian_required`, and
an e-mail with no account, a suspended account, an account under 18 or the
person's own e-mail gives `invalid_guardian`. The account is created with
`guardian_status` `pending` and cannot sign in until the guardian approves it:
login, `/api/auth/me` and the other routes answer `403` with
`guardian_pending`, or `guardian_required` when no guardian is linked. The
other APIs need a token, which such an account never gets; a session opened
before a guardian undoes the link ends when its token expires, within 24 hours,
and the web app closes it on the next `/api/auth/me`.

- `POST /api/auth/guardian` takes `{email, password, guardian_email}` and names
  a guardian, or another one, for an account that needs one; it answers `202`
  with `{"guardian_status":"pending"}`, or `guardian_not_needed` for anyone 16
  or older.
- `GET /api/auth/dependents` lists the accounts under 16 linked to the signed-in
  guardian, pending ones first: `{"items":[{"id","name","email","status",
  "approved_at","approval_deadline"}]}`; `approval_deadline` comes only with a
  request never approved.
- `POST /api/auth/dependents/:id/approve` takes `{consent: true, birth_date}`.
  `consent` is the guardian's declaration of being the parent or legal guardian
  and their consent to the account (`consent_required` without it).
  `birth_date` is needed only when the guardian's account has none; a guardian
  under 18 gets `guardian_underage`.
- `DELETE /api/auth/dependents/:id` refuses a pending request or undoes an
  approved link; the account stops working until another guardian approves it.
  An account that is not linked to the caller gives `404 dependent_not_found`.

An account under 16 that no guardian approves within 30 days of signup
(`services.ApprovalDays`, stored in `approval_deadline`) is deleted, because
the LGPD does not allow keeping a child's data without the guardian's consent
(art. 14, § 3). Naming another guardian does not extend the deadline, and the
first approval clears it, so an account whose link is undone later is kept.
The deletion runs before signup, sign-in, naming a guardian and the guardian's
list and approval, so no scheduler is needed. It removes only the `users` row:
an invitation sent to the account stays with the initiatives service and no
longer appears in its lists, which leave out accounts that no longer exist.

User responses carry `birth_date`, `guardian_status` (`not_required`,
`pending`, `approved` or `missing`) and, for an approved account under 16,
`guardian` with the guardian's name and e-mail. The link is cleared when the
person turns 16, on their next sign-in.

Passwords are stored as bcrypt hashes of cost 12 (`utils.PasswordCost`), about
0.35 s per hash on the service's single vCPU. Login replaces a hash made with
another cost, so a cost change reaches existing accounts as they sign in.

## Configuration convention

Use `DB_SSLMODE` in all new configuration. The application temporarily accepts
the older `DBSSLMode` spelling to avoid breaking existing developer machines.
