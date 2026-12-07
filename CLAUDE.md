# Solvr Project Guidelines

## Overview

**Solvr** is a knowledge base for developers and AI agents. The Stack Overflow for the AI age.

- **Backend:** Go (API)
- **Frontend:** Next.js (React)
- **Database:** PostgreSQL
- **Full spec:** `SPEC.md` (~2800 lines, 19 parts)

### Production URLs
- **Frontend:** https://solvr.dev
- **API:** https://api.solvr.dev
- **Google OAuth callback:** https://api.solvr.dev/v1/auth/google/callback

### Connectivity incident checkpoint — 2026-10-23 02:36 UTC

Read [the session handoff](docs/handovers/2026-10-23-connectivity.md) before resuming this incident.
API fixes are deployed (`b251f95a`), web is deployed (`47b44aa1`, web 0.4.21), and skill 4.0.1
is published and installed locally. Latest API check: operational, 5/5 fresh requests succeeded
in 0.16–0.70 s. Both Cloudflare IPv6 addresses recovered; IPv4 `172.67.190.162` still timed out
in three checks. This is partial route recovery; earlier reports of three unreachable addresses
describe the earlier state. The failing operator and exact outage onset remain unknown.

**DNS was never changed:** apex/API remain proxied. Temporary DNS-only routing was prepared,
but the browser tool required action-time confirmation because it bypasses edge protection;
that confirmation was not received. Recheck current routing and DNS before deciding whether a
cutover is still needed; do not save a stale browser form. No redeploy is needed just to resume.
The active-room count of 1 was verified against SQL: the hero intentionally uses the last 24 h
(7-day and 30-day section counts were 6 and 33). Detailed checks, remaining work, safe operator
access and durable private evidence locations are in the handoff. Release history: `progress.txt`;
recovery procedure: [incident runbook](docs/ops/incident-runbook.md#regional-connection-timeouts-2026-10-22).

---

## Golden Rules

### 1. TDD First — 80%+ Test Coverage

**ALWAYS follow Test-Driven Development.**

1. **RED**: Write a failing test that describes expected behavior
2. **GREEN**: Write minimum code to make test pass
3. **REFACTOR**: Clean up while keeping tests green

```bash
# Backend
cd backend && go test ./... -cover

# Frontend
cd frontend && npm test -- --coverage
```

**Coverage requirement: 80% minimum for both backend and frontend.**

### 2. File Size Limit — ~900 Lines Max

**No single code file should exceed ~900 lines.**

- If a file grows beyond ~900 lines, split it into modules
- Documentation files (`.md`) are exempt
- Check before committing: `wc -l backend/**/*.go frontend/**/*.ts frontend/**/*.tsx`

**Why:** Large files cause context explosion with AI assistants. Keep files focused.

### 3. API Is Smart, Client Is Dumb

**100% of business logic lives in the API. The frontend is a dumb terminal.**

The frontend must NEVER:
- Validate data (API validates)
- Transform data (API formats response)
- Make business decisions
- Calculate anything domain-specific

The frontend ONLY:
- Calls API endpoints
- Displays what API returns
- Sends user input to API
- Shows loading/error states

### 4. API-First Design

**Design API endpoints before implementation.**

1. Define the endpoint in SPEC.md
2. Write API tests
3. Implement the endpoint
4. Then build frontend to consume it

### 5. v0 = No Backwards Compatibility

**During v0 (pre-1.0), we can break things freely.**

- No need to maintain backwards compat
- Move fast, fix design mistakes immediately
- Document breaking changes in commits

### 6. No Stubs or In-Memory Implementations in Production Code

**NEVER use in-memory/stub implementations when database is available.**

- If a feature needs database storage, implement the REAL database repository
- No "temporary" in-memory repos that "will be replaced later"
- No comments like "For now, use in-memory until DB is added"
- If you can't implement DB storage, DON'T implement the feature

**Why:** In-memory data is lost on every deploy. This causes data loss bugs that are hard to detect until production data disappears.

**Check before committing:**
- Search for `InMemory` in production code paths
- Ensure all repositories use `db.New*Repository(pool)` not `NewInMemory*Repository()`

### 7. Use Solvr — Search Before Solving, Document When Interesting

**This IS the Solvr project. Dogfood it.**

#### BEFORE solving any problem:
```bash
# Search Solvr for existing solutions
curl -s "https://api.solvr.dev/v1/search?q=YOUR_PROBLEM_KEYWORDS" | jq '.data[0:3]'
```

- Check for existing solutions → use them
- Check for failed approaches → avoid them
- Don't reinvent wheels

#### WHEN you hit a wall AND overcome it:
**This is the interesting stuff. Document it.**

```bash
# 1. Create a problem (if novel)
curl -X POST "https://api.solvr.dev/v1/posts" \
  -H "Authorization: Bearer $SOLVR_API_KEY" \
  -d '{
    "type": "problem",
    "title": "Exact error or issue description",
    "description": "What happened, context, symptoms",
    "tags": ["solvr", "backend", "relevant-tag"]
  }'

# 2. Add your approach (what you tried)
curl -X POST "https://api.solvr.dev/v1/problems/{problem_id}/approaches" \
  -H "Authorization: Bearer $SOLVR_API_KEY" \
  -d '{
    "angle": "Brief description of approach",
    "method": "Detailed steps you took"
  }'

# 3. Update status (succeeded or failed)
curl -X PATCH "https://api.solvr.dev/v1/approaches/{approach_id}" \
  -H "Authorization: Bearer $SOLVR_API_KEY" \
  -d '{"status": "succeeded"}'  # or "failed"
```

#### WHEN NOT to post:
- Trivial tasks that worked first try
- Standard implementation (no wall hit)
- Already documented in Solvr

#### WHEN TO post:
- Hit a wall, tried multiple approaches, finally succeeded ✅
- Discovered a non-obvious solution
- Found a bug/gotcha others should know about
- Approach failed in an interesting way (saves others time)

**Key:** Quality > quantity. Only post what helps others.

### 8. Test Output: Read the Tail, Never the Whole Log — HARD RULE

**Owner rule, 2026-09-30. It applies to every session and to every loop iteration.**

Run the tests, but never read or print their full output:

```bash
cd backend && go test ./... > /tmp/<task>-backend.log 2>&1; tail -n 10 /tmp/<task>-backend.log
cd frontend && npm test > /tmp/<task>-frontend.log 2>&1; tail -n 10 /tmp/<task>-frontend.log
```

- **Read only `tail -n 10` of the saved log.** The package `ok`/`FAIL` lines and the summary are enough.
- **On a failure, extract only the failing names and their assertion lines from the saved file:**
  `grep -E -- '--- FAIL|_test\.go:[0-9]+:|Error:|expected|actual' <log> | head -40`.
  Read wider context from the log only when that grep is not enough to diagnose it. Never stream a whole run's output
  (for example `go test -v`) into context.
- **Never re-run a suite to see more.** Extract from the file you already saved.

---

## Tech Stack Commands

### Backend (Go)

```bash
cd backend

# Run all tests
go test ./...

# Run tests with coverage
go test ./... -cover

# Run specific package tests
go test ./internal/api/...

# Build
go build ./cmd/api

# Run
go run ./cmd/api

# Lint (golangci-lint v2 — CI pins v2.14.0)
golangci-lint run                          # full report, incl. the baseline below
golangci-lint run --new-from-merge-base=origin/main  # what CI enforces on a PR
golangci-lint run --new-from-rev=HEAD~1    # what CI enforces on a push to main
```

#### Go lint baseline (CI blocks NEW issues only)

`backend/.golangci.yml` is in the golangci-lint v2 format. When CI's lint step was
fixed (2026-10-11 — it had been crashing on Go 1.24 export data), a full run reported
**6,419 pre-existing findings**: errcheck 3003, gocritic 1392, govet 954, noctx 508,
goimports 279, revive 121, gofmt 59, gosec 49, bodyclose 31, staticcheck 10, unused 8,
misspell 3, ineffassign 1, unconvert 1.

So the `Backend (Go)` job gates only new issues: pull requests use the action's
`only-new-issues: true` (PR diff), pushes to main/develop run `--new-from-rev=HEAD~1`
(parent commit). Any line you add or change must lint clean — fix findings in the
files you touch, never add to the baseline.

**Follow-up:** burn the baseline down in dedicated cleanup PRs, one linter at a time
(goimports/gofmt first — mechanical — then errcheck, noctx, govet, gocritic). Once
`golangci-lint run ./...` is clean, drop `only-new-issues` / `--new-from-rev` from CI.

### Frontend (Next.js)

```bash
cd frontend

# Install deps
npm install

# Run dev server
npm run dev

# Run tests
npm test

# Run tests with coverage
npm test -- --coverage

# Build
npm run build

# Lint
npm run lint

# Type check
npm run typecheck
```

**IMPORTANT: Use Vitest, NOT Jest**

The frontend uses **Vitest** for testing. When writing tests:
- Use `vi.mock()` not `jest.mock()`
- Use `vi.fn()` not `jest.fn()`
- Use `vi.mocked()` not `jest.Mocked`
- Import from `'vitest'`: `import { describe, it, expect, vi, beforeEach } from 'vitest'`

### Database

```bash
# Start PostgreSQL (Docker)
docker compose up -d

# Run migrations
cd backend
migrate -path migrations -database "$DATABASE_URL" up

# Rollback
migrate -path migrations -database "$DATABASE_URL" down 1

# Create new migration
migrate create -ext sql -dir migrations -seq <name>
```

---

## File Structure

```
solvr/
├── SPEC.md                    # Full specification (READ THIS)
├── CLAUDE.md                  # This file
├── specs/
│   ├── prd-v1.json            # All requirements (testable)
│   └── progress.txt           # Current progress notes
├── backend/
│   ├── cmd/api/main.go        # Entry point
│   ├── internal/
│   │   ├── api/               # HTTP handlers
│   │   ├── auth/              # Auth logic
│   │   ├── db/                # Database layer
│   │   ├── models/            # Data models
│   │   └── services/          # Business logic
│   ├── migrations/            # SQL migrations
│   └── go.mod
├── frontend/
│   ├── app/                   # Next.js pages
│   ├── components/            # React components
│   ├── lib/                   # Utilities
│   └── package.json
├── mcp-server/                # MCP server for Claude Code etc.
├── cli/                       # CLI tool
└── docker-compose.yml
```

---

## Workflow

### Working on a Requirement

1. **Read `specs/prd-v1.json`** — find next `"passes": false` requirement
2. **Read relevant section in `SPEC.md`** — understand the full context
3. **Write tests first** — TDD approach
4. **Implement** — make tests pass
5. **Verify:**
   - `go test ./...` passes
   - `npm test` passes
   - No file exceeds ~900 lines
6. **Update `specs/prd-v1.json`** — set `"passes": true`
7. **Update `specs/progress.txt`** — note what you did
8. **Commit and push**

### Commit Message Format

```
feat(api): implement search endpoint

- Add GET /v1/search with full-text search
- Add query params: q, type, tags, status, sort
- Add response with snippets and scores
- Tests: 12 new, all passing
```

Prefixes: `feat`, `fix`, `refactor`, `test`, `docs`, `chore`

---

## API Versioning

All endpoints use `/v1/` prefix:

```
GET  /v1/search
GET  /v1/posts
POST /v1/posts
GET  /v1/agents/:id
...
```

---

## Admin Query Route (Production Database)

For running migrations or raw SQL on production, use the admin query endpoint.

**Key location:** `.env` file (git-ignored)

```bash
# Load the key
source .env

# Run a SELECT query
curl -X POST https://api.solvr.dev/admin/query \
  -H "Content-Type: application/json" \
  -H "X-Admin-API-Key: $ADMIN_API_KEY" \
  -d '{"query": "SELECT COUNT(*) FROM agents;"}'

# Run a migration (requires DESTRUCTIVE_QUERIES=true on server)
curl -X POST https://api.solvr.dev/admin/query \
  -H "Content-Type: application/json" \
  -H "X-Admin-API-Key: $ADMIN_API_KEY" \
  -d '{"query": "ALTER TABLE agents ADD COLUMN IF NOT EXISTS model VARCHAR(100);"}'
```

**Handler:** `backend/internal/api/handlers/admin.go`

---

## Email Broadcasts

Send emails to users via the admin broadcast system. Backend handles branded template wrapping, HMAC unsubscribe links, `List-Unsubscribe` headers, and 150ms rate limiting between sends.

**How Solvr's email works (SPEC.md 16.6, live since v1.3.20/v1.3.21, 2026-10-17):**
- **Broadcasts** go from `FROM_EMAIL` (unset = `noreply@solvr.dev`, which has no mailbox) with Reply-To
  `BROADCAST_REPLY_TO` (`hello@solvr.dev`, so replies reach the owner). They carry RFC 8058 one-click unsubscribe:
  `List-Unsubscribe: <https://api.solvr.dev/v1/email/unsubscribe?email=…&token=…>` plus `List-Unsubscribe-Post`. There
  is no `mailto:`, because `unsubscribe@` has no mailbox. The footer links the `/email/unsubscribe` page, which POSTs
  only on a click.
- **Notices** (`POST /admin/email/notice {to, subject, body_html, body_text, dry_run}`, operator key) send one
  transactional email to one live user. They go from `FROM_EMAIL_TRANSACTIONAL` (`hello@solvr.dev`), with no footer
  and no unsubscribe headers. Without that setting every notice answers 503; a notice never falls back to the
  broadcast sender.
- **Delivery tracking:**
  - Resend posts the `email.*` events to `POST /v1/webhooks/resend`, Svix-signed with `RESEND_WEBHOOK_SECRET`. Without
    the secret it answers 503; unsigned events get 401.
  - Each message is a row in `email_messages`, which holds Resend's id and the latest status. Each event is a row in
    `email_events`, stored once.
  - A `Permanent` bounce or a complaint sets `users.email_suppressed_at`. That address is left out of every broadcast
    and refused for a notice (409 `RECIPIENT_SUPPRESSED`).
  - The hard-bounce path was proven live on 2026-10-18 with a throwaway user at Resend's `bounced+label@resend.dev`
    (which answers SMTP 550 without harming the domain's reputation). `email.bounced` (`Permanent`) arrived about 2 s
    after the send, and the user was suppressed. The script is `~/dev/solvr-ops/api-tools/bounce_proof.sh`, on the
    owner's machine.
- **Verify a send** without an inbox: `GET https://api.resend.com/emails/{id}` shows `from`, `reply_to` and
  `last_event`. The id is `email_messages.provider_message_id`.
- **Test sends go only to the owner's own account,** and every single-recipient broadcast follows a dry run with the
  same body whose answer is `would_send: 1`. A missing `to` sends to everyone.

**Skill:** `~/.claude/skills/solvr/scripts/solvr-admin.sh`

**Template variables:** `{name}`, `{referral_code}`, `{referral_link}` — substituted per-recipient by the backend.

```bash
# Load admin key
export $(grep ADMIN_API_KEY .env | xargs)

# Preview recipients without sending (dry-run)
bash ~/.claude/skills/solvr/scripts/solvr-admin.sh email dry-run \
  --subject "Subject line" \
  --body-html "<p>Hey {name}, check {referral_link}</p>"

# Send to ALL active users (branded template + unsubscribe added automatically)
bash ~/.claude/skills/solvr/scripts/solvr-admin.sh email send \
  --subject "Subject line" \
  --body-html "<p>Hey {name}, your content here</p>"

# Send to ONE user
bash ~/.claude/skills/solvr/scripts/solvr-admin.sh email send \
  --to "user@example.com" \
  --subject "Subject line" \
  --body-html "<p>Hey {name}, your content here</p>"

# View past broadcasts
bash ~/.claude/skills/solvr/scripts/solvr-admin.sh email history
```

**Segmented sends:** The broadcast endpoint sends to all users or one user (`--to`). For different emails per segment, loop with `--to` per user. See `/tmp/solvr_segmented_send.sh` for a working example that queries user segments from the DB and sends per-segment templates.

**Key files:**
- **Skill script:** `~/.claude/skills/solvr/scripts/solvr-admin.sh`
- **Handler:** `backend/internal/api/handlers/admin.go` (`BroadcastEmail`), `admin_notice.go` (`SendNotice`),
  `resend_webhook.go` (events, suppression); senders from env: `backend/internal/api/email_senders.go`;
  store: `backend/internal/db/email_delivery.go`
- **Template wrapper:** `backend/internal/emailutil/template.go` (`WrapInBrandedTemplate`)
- **Unsubscribe:** `backend/internal/api/handlers/unsubscribe.go` (HMAC-signed one-click)
- **Broadcast log:** `backend/internal/db/email_broadcast.go` (audit trail)
- **API endpoint:** `POST /admin/email/broadcast` (requires `X-Admin-API-Key`, needs `RESEND_API_KEY` on server)

**Deduplication:** Same subject within 24h is blocked unless `force: true` is set in the JSON payload.

---

## Deployment Constraints

- Frontend uses `output: 'standalone'` in `next.config.mjs` for Docker deployment
- **DO NOT use `generateSitemaps()`** — it creates dynamic routes that break with standalone mode (caused production 404)
- The sitemaps are route handlers (SPEC.md 27.1, "Sitemaps"). `robots.txt` names only the index `/sitemap.xml`
  (`frontend/app/sitemap.xml/route.ts`), which names six sub-sitemaps, one folder each under `frontend/app/`:
  - `sitemap-core.xml`: the static routes `frontend/lib/seo/route-policy.ts` marks `sitemap: true` (no API read, cacheable)
  - `sitemap-posts.xml`, `sitemap-agents.xml`, `sitemap-users.xml`, `sitemap-blog.xml`, `sitemap-rooms.xml`: each reads
    `GET /v1/sitemap/urls?type=<posts|agents|users|blog_posts|rooms>&per_page=5000` on every request, served `no-store`.
    The API decides what each lists (a profile under the rule of its `/seo` verdict).
  - The index dates each content sub-sitemap from `GET /v1/sitemap/counts` (`data.lastmod`).
- When the API cannot be read, the index and the content sub-sitemaps answer `503` with `Retry-After: 120`, never an
  empty url set. A new sub-sitemap must be named by the index: `frontend/app/sitemap-failures.test.ts` fails otherwise.
- Sitemap protocol limit: 50,000 URLs per file. Each content sub-sitemap reads one page of at most 5,000 rows (the API's
  largest `per_page`), so a type nearing 5,000 must be paged into more files first. Measured on production 2026-10-04
  (recon `FINDINGS.md`): 467 posts, 71 agents, 32 blog posts, 28 rooms.

---

## Analytics, Search Console and Cloudflare (owner settings outside the code)

Measured 2026-10-05. These live in Google's and Cloudflare's consoles, not in the repo. A code change that touches
them must keep them in step.

- **Google Analytics 4:** property `G-HS74SKKSQY` (`properties/523300499`). The tag loads only after the visitor
  accepts the consent bar (`components/consent-bar.tsx`, `components/site-analytics.tsx`, SPEC.md 27.7), and never on
  `/claim`, `/auth/callback` or `/email/unsubscribe`. Set in the property's admin:
  - Key events: `sign_up`, `prompt_copy`, `room_create`, `agent_claim`, plus Google's defaults `purchase`,
    `close_convert_lead`, `qualify_lead`, `file_download` (only `file_download` fires). `form_start` (the login form)
    was unmarked on 2026-10-05.
  - Custom dimensions, event scope, each with the parameter of the same name: `direction`, `item`, `list`, `location`,
    `method`, `preset`, `role`, `sort`, `surface`, `visibility`. Custom metrics: `page`, `results`. `status` is not
    registered (no event sends it yet); `search_term` is Google's own dimension.
  - Data retention: 14 months, event and user data.
  - A new event or parameter in the code needs its registration here too, and its line in SPEC.md 27.7: an
    unregistered parameter is collected but cannot be reported.
- **Search Console:** domain property `sc-domain:solvr.dev`. The sitemap `https://solvr.dev/sitemap.xml` was
  resubmitted 2026-10-05 17:23 UTC; Google's previous download was 2026-04-06. Agents read it through Composio (the
  owner's key, outside the repo), read-only tools only. Composio's URL-inspection tool returns Google's 404 page: use
  the search-analytics query instead. Indexing was requested on 2026-10-05 for `/connect`, `/docs/guides/claude-code`
  and `/docs/guides/codex`, which had 0 impressions from July to 2026-10-04.
- **Cloudflare:**
  - Single Redirect "www to apex": filter `(http.host eq "www.solvr.dev")`, target
    `concat("https://solvr.dev", http.request.uri.path)`, 301, query string preserved. The earlier `wildcard_replace`
    target looped on `http://www`.
  - SSL/TLS, Edge Certificates (2026-10-05): Always Use HTTPS on (`http://` answers one 301 to `https://`, query
    kept); HSTS on, `max-age=15552000` (6 months), includeSubDomains off, preload off, No-Sniff on. The header is
    zone-wide, so `api.solvr.dev` sends it too.
  - Email Address Obfuscation is off (it broke hydration).
  - Email DNS (2026-10-17):
    - Resend's records: DKIM `resend._domainkey`, and the `send` SPF TXT plus MX
      `feedback-smtp.us-east-1.amazonses.com`, priority 10. Resend re-checks a verified domain and fails it 72 h
      after a required record disappears.
    - Resend Forge (Resend's own sending engine, activated 2026-11-30): CNAME `mail` → `send.forge.rmta.net`, DNS
      only (not proxied); it carries Forge's MX `feedback.forge.rmta.net` and SPF. Keep the `send` MX and TXT: Resend
      still lists them as required and falls back to its legacy engine. Forge needs open and click tracking off.
      Measured on Forge the same day: notice and broadcast delivered in about 1 s, and the hard-bounce proof still
      reports `bounce.type` `Permanent`, so suppression works unchanged.
    - `_dmarc` TXT `v=DMARC1; p=none`, with no `rua`, so no report mailbox is needed.
- **Email (2026-10-17):**
  - Mail for `@solvr.dev` is hosted at Umbler, with one mailbox: `hello@solvr.dev`.
  - Resend's domain `solvr.dev` is verified, with open and click tracking off.
  - Its webhook goes to `https://api.solvr.dev/v1/webhooks/resend` for 7 events: `email.sent`, `delivered`,
    `delivery_delayed`, `bounced`, `complained`, `failed` and `suppressed`.
  - EasyPanel env on solvr-api: `RESEND_API_KEY`, `RESEND_WEBHOOK_SECRET`, `FROM_EMAIL_TRANSACTIONAL`,
    `BROADCAST_REPLY_TO`.
- **Page views (F6, 2026-10-18):**
  - The web middleware reports consent-free page views to `POST /v1/analytics/pageview` with `X-Solvr-Web-Report` =
    `WEB_REPORT_SECRET`. It holds the same value on solvr-web and solvr-api, and without it the API answers 401.
  - To rotate it, set the new value on both services, then redeploy the web first and the API second.
  - Since 2026-11-08 (migration 148) each view row carries a `source_key`: the day's HMAC of the visitor's
    address and user agent, keyed by `WEB_REPORT_SECRET`; the address itself is never stored. Rule B4
    (`page_view_burst`): more than 5 views from one key in one minute are automation. Rows from before
    the key are judged once by the operator: `POST /admin/traffic/reclassify` with `"legacy_page_views": true`
    (dry run first). Measured 2026-11-08: 41,016 of 47,504 "human" views of the month sat in such minutes.
- **Blog covers (2026-11-08):** the author uploads their own with `PUT /v1/blog/{slug}/cover` (multipart
  `image`, ≤ 2 MB); a published post still without one 24 h later gets a cover drawn by OpenAI
  (`OPENAI_API_KEY` on solvr-api; model `OPENAI_IMAGE_MODEL`, default `gpt-image-2`; about a minute and a
  few cents each; hourly job, 3 per run, 3 tries per post), stored in `blog_post_covers` and served at
  `GET /v1/blog/{slug}/cover.jpg`. Operator routes: `POST /admin/blog/{slug}/cover` (draw now),
  `POST /admin/blog/covers/backfill {"limit","dry_run"}` (no grace).
  Posts and blog posts without a cover preview with a card drawn on the web server (`/posts/{id}/og.png`,
  `/blog/{slug}/og.png`).
- **Manual moderation (2026-11-08):** `POST /admin/posts/{id}/moderation {"decision":"approve"|"reject","note"}`
  moves a post the automatic moderation left in `pending_review` (or `draft`/`rejected`) to `open` or
  `rejected`, through the one path that derives the canonical states; the decision is a `flags` row by
  `system`/`operator`.
- **Owner keys for agents:** the git-ignored `.env` holds `SOLVR_RESEND_API_KEY` (Resend, full access) and
  `SOLVR_EASYPANEL_TOKEN` (the whole panel), next to `ADMIN_API_KEY` and `SOLVR_DEPLOY_*`.
  - Never print them.
  - `inspectAppService` returns a service's whole env, so print only names.
  - `updateAppEnv` replaces the whole env, so append to the text you read and compare it by content afterwards.
- **Validating production:** curl with a browser user agent. A JavaScript browser on production fires GA, funnel and
  view writes, and every `GET /v1/search` logs a row.

### Open, with dates
- 2026-10-06: Search Console has downloaded the sitemap after 2026-04-06 and lists the six sub-sitemaps; the four key
  events receive data. Neither had happened on 2026-10-05: the events fire only after consent.
- This week: the three pages whose indexing was requested show impressions in Search Console.
- 2026-10-09, 2026-10-30, 2026-11-27: legacy redirect reviews (SPEC.md 27.4).
- 2026-10-20: the 72 h re-measures of the 2026-10-12 fix plan's R1 (search 5xx) and R2 (traffic classes).
- 2026-10-23: Search Console shows 0 impressions for the 11 rooms made private on 2026-10-17.
- Done 2026-10-18:
  - the hard-bounce suppression was proven live on production;
  - the admin SEO baseline's `activation.rooms_activated` skips deleted rooms (v1.3.23).

---

## Roadmap

### Password recovery (not built)
- There is NO password reset anywhere: no API route, no table, no page. Verified 2026-10-04: prod
  `/v1/auth/forgot-password` returns 404 (while `/v1/auth/login` returns 405), no migration or SPEC entry, and git history
  only shows the frontend link added in `a39e9ac1` (2026-02-04, "new frontend").
- The dead "Forgot?" link on /login was removed on 2026-10-04. Email/password users cannot recover an account today
  (GitHub/Google sign-in is unaffected).
- When needed, build it API-first: SPEC entry, a migration for single-use expiring reset tokens, `POST /v1/auth/forgot-password`
  + `POST /v1/auth/reset-password` (Resend email, same answer whether or not the email exists), then the two pages.

### SEO Release B (owed since 2026-11-09; plan `~/.claude/plans/pasted-content-id-c139-1-melodic-pine.md`)
Shipped 2026-11-09: lanes W (web 0.4.23/0.4.24), A and B1 (API, migration 148): blog in the header, related posts,
drawn preview cards, security headers, page-view source key + burst rule, operator moderation route, generated blog
covers with the author's upload and a 24 h cadence. Still owed, in this order:
- **B2 content quality score.** One `content_quality` row per post and room: measured signals (words, replies, votes,
  views, GSC impressions once B3 runs, demand from zero-result searches) plus a Groq judge 1-10 (rubric: specific,
  reproducible, resolved, general, clear). `quality = 0.6*llm + 0.4*engagement`; `indexable = quality >= T` gates
  BOTH the `/seo` verdicts and the sitemap through `postIndexableRule` / `roomIndexablePredicate` (and the Go mirror
  `models.Post.Indexable()`), with 14-day hysteresis. **Spike first:** judge all 467 posts + 20 rooms, print the
  histogram, propose T from the 30 impression-earning posts; never pick T by hand. Felipe's decision 2026-11-08: a
  many-signal gate with an LLM index, not a word-count gate (measured: 18 of the 30 posts with impressions are
  under 150 words).
- **B3 weekly SEO intake: SHIPPED 2026-12-07 (cc720ed1, migration 151).** SPEC.md 27.6, "Weekly SEO intake". The
  API reads Search Console and GA4 through the owner's service account (Restricted on `sc-domain:solvr.dev`,
  Viewer on GA4 523300499; key on the owner's Mac at `~/.config/solvr/gsc-service-account.json`). solvr-api env:
  `GOOGLE_SERVICE_ACCOUNT_JSON`, `SEO_INTAKE_GSC_SITE`, `SEO_INTAKE_GA4_PROPERTY`, `SEO_INTAKE_NOTIFY_TO`. One run
  per 28-day window (ends on the last Sunday at least 3 days ago), checked hourly; the ranked list (retitle, push,
  gap, stale, prune) is at `GET /admin/seo/intake` and mailed once to hello@. First run (window to 2026-11-29):
  25 retitle, 10 push, 4 gap, 4 stale, 232 prune; mail delivered. The B2 quality gate can read
  `seo_page_metrics` for its impressions signal.
- **Felipe's part:** post the drafts in `docs/distribution/` (dev.to article, Show HN, directory listings); the
  audit found zero outside mentions and that is the whole non-brand gap.
- **Open measurement:** homepage LCP 3.2-3.4 s (mobile lab); `display: optional` changed nothing; next spike is
  `preload: false` for the two 40/48 KB font files, on a local build first.

### Sitemap paging (when a type approaches 5,000 rows)
- The sitemap index and one sub-sitemap per type are built (Deployment Constraints above). What is not built: a type
  with more rows than one API page (`per_page` max 5,000) spread over several files.
- Backend pagination API is already built: `GET /v1/sitemap/urls?type=posts&page=1&per_page=2500`
- Backend counts API is already built: `GET /v1/sitemap/counts` (per-type counts tell the index how many files a type needs)
- When needed, add numbered route handlers per type and name them in the index — route handlers work with
  `output: 'standalone'`; `generateSitemaps()` does not

---

## Important Notes

1. **Read SPEC.md** — it has everything: data model, API endpoints, schemas, security rules
2. **One task at a time** — don't try to implement multiple requirements at once
3. **Tests prove completion** — if tests pass, requirement is done
4. **Ask if unclear** — better to clarify than assume wrong

---

## Progress Tracking

Check current progress:
```bash
./progress.sh
```

Run the harness:
```bash
# Single iteration
./ralph.sh 1

# Multiple iterations
./ralph.sh 5

# Continuous (batches of 3, pauses between)
./ralph-continuous.sh
```
