# Keyframe

Keyframe is an Eneba-inspired demo game marketplace. The storefront shows featured games, distinct best sellers and deals, a filterable catalog, and seller offer comparisons. Prices, regions, stock, sellers and popularity ranks are simulated.

## Architecture

- `frontend/` uses React, TypeScript, Vite, Tailwind CSS, React Router and TanStack Query. The storefront lives at `/`, the URL-driven catalog at `/store`, and product details at `/products/:slug`.
- `backend/cmd/api` runs the Go API. Chi routes call feature packages in `backend/internal/`, which use pgx and parameterized SQL against PostgreSQL 17. Prices are EUR cents, and stock comes from unallocated fake keys.
- `backend/cmd/importcatalog` is a standalone IGDB importer. It generates `backend/seeds/demo_catalog.sql` without modifying the database. The runtime API reads PostgreSQL, and browsers fetch artwork directly from the IGDB CDN.
- `backend/migrations/` holds paired golang-migrate files. The Compose migration container runs separately from API startup.

## Windows setup

Use PowerShell, Docker Desktop with Linux containers, Go 1.27.4, and Node.js 22.15.0 with npm 11.4.2. If your installation provides `docker-compose` instead of `docker compose`, use the standalone command in the examples.

From the repository root, create a local config if needed, migrate PostgreSQL, and seed the demo catalog.

```powershell
if (!(Test-Path .env)) { Copy-Item .env.example .env }
$config = Get-Content .env -Raw | ConvertFrom-StringData
$migrationUrl = 'postgres://{0}:{1}@db:5432/{2}?sslmode=disable' -f (
    [Uri]::EscapeDataString($config.POSTGRES_USER)
), (
    [Uri]::EscapeDataString($config.POSTGRES_PASSWORD)
), (
    [Uri]::EscapeDataString($config.POSTGRES_DB)
)
docker compose up -d --wait db
docker compose run --rm migrate -database $migrationUrl up
docker compose exec -T -e "PGPASSWORD=$($config.POSTGRES_PASSWORD)" db psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -U $config.POSTGRES_USER -d $config.POSTGRES_DB -f /dev-seeds/demo_catalog.sql
```

In a PowerShell tab at the repository root, start the API.

```powershell
$config = Get-Content .env -Raw | ConvertFrom-StringData
$env:DATABASE_URL = $config.DATABASE_URL
$env:API_ADDR = $config.API_ADDR
$env:AUTH_ORIGIN = $config.AUTH_ORIGIN
$env:AUTH_COOKIE_SECURE = $config.AUTH_COOKIE_SECURE
Set-Location backend
go run ./cmd/api
```

In a second tab at the repository root, start the frontend.

```powershell
Set-Location frontend
npm.cmd ci
npm.cmd run dev
```

Open [Keyframe](http://127.0.0.1:5173). Stop each local server with Ctrl+C. From the repository root, `docker compose down` stops PostgreSQL and keeps its data volume.

### Environment variables

| Variable | Purpose |
| --- | --- |
| `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD` | Compose PostgreSQL initialization. An existing volume retains the credentials it was created with. |
| `POSTGRES_PORT` | PostgreSQL's published host port, normally `55432`. The migration container uses `db:5432`. |
| `DATABASE_URL` | Go API connection string on the host. Keep it aligned with the published port and URL-encode credentials. |
| `API_ADDR` | Go API listen address, normally `127.0.0.1:8080`. |
| `AUTH_ORIGIN` | Exact public browser origin, normally `http://127.0.0.1:5173`. Set the public HTTPS origin in production. |
| `AUTH_COOKIE_SECURE` | Set `false` for local HTTP or `true` for production HTTPS. When omitted, defaults to the scheme of `AUTH_ORIGIN`. |
| `API_PROXY_TARGET` | Vite proxy target for `/api`, normally `http://127.0.0.1:8080`. |
| `TWITCH_CLIENT_ID`, `TWITCH_CLIENT_SECRET` | Optional app credentials used only by the standalone importer. |

Keep secrets in the ignored root `.env`. Restart the affected local service after changing its configuration.

## Deploy Keyframe to Render and Neon

The root Dockerfile packages the Vite build and Go API in one non-root image. It serves the storefront and the API from the same HTTPS origin. PostgreSQL holds the catalog, sessions, inventory, and orders. The application starts with the existing schema and uses the committed IGDB snapshot. Twitch and IGDB API credentials are only needed to regenerate that snapshot.

1. Create a Free Neon project on PostgreSQL 17 and a database for Keyframe. Choose a region near the Render service. In the Neon Connect dialog, turn off connection pooling to obtain the direct connection URL. Set the URL query to `?sslmode=verify-full` for the commands below. Keep the password encoded in the URL. [Neon connection instructions](https://neon.com/docs/connect/connect-from-any-app)
2. Apply migrations and the checked-in demo seed from PowerShell as shown below. This is a separate operation before starting the service.
3. In Render, create a **Free Web Service** from the repository with **Docker** as the runtime and the root Dockerfile. Use `/api/health` as the health check path and retain the assigned `onrender.com` hostname. Set the environment values below. Render terminates TLS and redirects browser HTTP to HTTPS. [Render web services](https://render.com/docs/web-services) · [Render health checks](https://render.com/docs/health-checks)

| Variable | Render setting |
| --- | --- |
| `APP_ENV` | `render` for the public Free service on its default hostname. The image defaults to `production` for direct use elsewhere. Native Go development defaults to `development`. |
| `DATABASE_URL` | Secret direct Neon PostgreSQL URL with `sslmode=verify-full`. The image includes the system CA bundle. |
| `AUTH_ORIGIN` | Exact public HTTPS origin, for example `https://my-keyframe.onrender.com`. Omit the trailing slash. |
| `AUTH_COOKIE_SECURE` | `true`. Required in production. |
| `PORT` | Render supplies this automatically. The image defaults to `10000` and listens on `0.0.0.0`. |
| `STATIC_DIR` | Set by the image to `/app/public`. |
| `RENDER`, `RENDER_SERVICE_TYPE`, `RENDER_EXTERNAL_HOSTNAME` | Set by Render. Used to check the selected ingress mode and public hostname. |

Store the database URL in Render's environment settings. The application uses up to five PostgreSQL connections, opens them on demand, and closes idle connections after one minute. Checkout handles an interrupted response as an uncertain purchase and lets the customer retry the saved request. Recent browsers with Web Locks, writable local storage, and `AbortSignal.timeout` support are required for checkout. Render Free can take about a minute to resume after 15 minutes without traffic, and Neon compute can suspend when idle. Expect temporary slow responses on wake-up. Render Free is a single instance with an ephemeral filesystem. Rate limits reset on process restarts. [Render Free limits](https://render.com/docs/free) · [Render environment variables](https://render.com/docs/environment-variables) · [Neon scale to zero](https://neon.com/docs/introduction/scale-to-zero)

`APP_ENV=render` trusts the public Cloudflare ingress for a Render Free web service on its assigned `onrender.com` hostname. Render documents that Cloudflare adds `CF-Connecting-IP` to public requests and rejects client-supplied values. The application port is inaccessible directly from the public internet, and Free web services cannot receive Render private-network traffic. Keyframe requires the request host to match the configured hostname and accepts a single valid public unicast IP from `CF-Connecting-IP`. If the hostname or header check fails, the request uses one shared rate-limit bucket. Keyframe ignores `X-Forwarded-For`, `Forwarded`, and `True-Client-IP`. [Render client IP guidance](https://render.com/articles/host-pocketbase-on-render) · [Render private network](https://render.com/docs/private-network) · [Render web services](https://render.com/docs/web-services)

Use Render mode only with this public Free service configuration and no additional proxy or route to the app port. Render's private network bypasses Cloudflare, so switch to `APP_ENV=production` before using a service that can receive private-network traffic or another ingress path. That mode uses the TCP peer for rate limiting, so clients behind a proxy may share its limit. After deploying on Render, verify that exhausting the login limit on one network leaves a second network able to sign in.

### Initialize the Neon database with PowerShell

From the repository root, paste the direct Neon URL at the masked prompt. The example uses the trusted CA bundles inside the migration and PostgreSQL images. The URL is held temporarily in the process environment and passed through to each short-lived container. Run this on a trusted machine with Docker Desktop. Output is suppressed so connection errors cannot accidentally print connection details. Check the URL, encoded password, and destination database if either step fails.

```powershell
$neonSecret = Read-Host 'Direct Neon PostgreSQL URL with sslmode=verify-full' -AsSecureString
try {
    $env:NEON_DIRECT_URL = [System.Net.NetworkCredential]::new('', $neonSecret).Password
    $neonAddress = $null
    if (![Uri]::TryCreate($env:NEON_DIRECT_URL, [UriKind]::Absolute, [ref]$neonAddress) -or
        $neonAddress.Scheme -notin @('postgres', 'postgresql') -or
        $neonAddress.Host -notlike '*.neon.tech' -or $neonAddress.Host -like '*-pooler.*' -or
        $neonAddress.Query -cne '?sslmode=verify-full') { throw 'Expected a direct Neon URL with sslmode=verify-full' }
    $migrations = (Resolve-Path backend/migrations).Path
    $seeds = (Resolve-Path backend/seeds).Path
    docker run --rm --env NEON_DIRECT_URL --mount "type=bind,source=$migrations,target=/migrations,readonly" --entrypoint /bin/sh migrate/migrate:v4.19.1 -ec 'exec migrate -path /migrations -database "$NEON_DIRECT_URL" up' *> $null
    if ($LASTEXITCODE -ne 0) { throw 'Neon migrations failed' }
    docker run --rm --env NEON_DIRECT_URL --mount "type=bind,source=$seeds,target=/seeds,readonly" --entrypoint /bin/sh postgres:17 -ec 'PGSSLROOTCERT=/etc/ssl/certs/ca-certificates.crt exec psql "$NEON_DIRECT_URL" -X -v ON_ERROR_STOP=1 -f /seeds/demo_catalog.sql' *> $null
    if ($LASTEXITCODE -ne 0) { throw 'Neon demo seed failed' }
    Write-Output 'Neon migrations and demo seed completed.'
} finally {
    Remove-Item Env:NEON_DIRECT_URL -ErrorAction SilentlyContinue
    Remove-Variable neonAddress, neonSecret -ErrorAction SilentlyContinue
}
```

Run only the migration command for later schema releases. The seed can refresh demo metadata and retains existing stock allocations and orders. Keep the disposable database reset commands out of this deployment workflow.

### Replenish demo inventory

The initial demo has 40 variants, 120 fictional offers and 386 fake keys. Of those keys, 266 are available on a fresh seed. Successful simulated purchases permanently consume available keys. Reapplying the seed does not refill consumed inventory. Check availability in the Neon SQL Editor and choose a specific offer ID to replenish. The example raises that offer to five free keys, if needed, and preserves existing allocations and order snapshots. Use a demo offer ID in place of `123`.

```sql
BEGIN;
SELECT id FROM offers WHERE id = 123 FOR NO KEY UPDATE;
INSERT INTO digital_keys (offer_id, code)
SELECT o.id, 'DEMO-RESTOCK-' || gen_random_uuid()::text
FROM offers AS o
CROSS JOIN LATERAL generate_series(1, GREATEST(0, 5 - (
    SELECT count(*)::integer FROM digital_keys AS k
    WHERE k.offer_id = o.id AND k.allocated_at IS NULL
))) AS new_key
WHERE o.id = 123;
COMMIT;
```


## Seeding and refreshes

The checked-in demo seed has 15 games, 40 variants, six fictional sellers and three featured banners. It includes game summaries, cover art and curated IGDB screenshots. Applying it again updates game and banner metadata while keeping existing offers and key allocations. `backend/seeds/catalog.sql` supplies the separate fictional integration fixtures.

### Import from IGDB

With bare `KEY=value` entries for the Twitch application in `.env`, run this from the repository root in PowerShell.

```powershell
$localConfig = Get-Content .env -Raw | ConvertFrom-StringData
try {
    $env:TWITCH_CLIENT_ID = $localConfig.TWITCH_CLIENT_ID
    $env:TWITCH_CLIENT_SECRET = $localConfig.TWITCH_CLIENT_SECRET
    Push-Location backend
    try {
        go run ./cmd/importcatalog -out seeds/demo_catalog.sql
        if ($LASTEXITCODE -ne 0) { throw 'IGDB catalog import failed' }
    } finally { Pop-Location }
} finally {
    Remove-Item Env:TWITCH_CLIENT_ID, Env:TWITCH_CLIENT_SECRET -ErrorAction SilentlyContinue
    Remove-Variable localConfig -ErrorAction SilentlyContinue
}
```

The importer verifies platforms, keeps the full game summaries, and uses the reviewed screenshot IDs for featured games. For an unpinned banner, it tries landscape screenshots before landscape artwork. A failed import leaves the existing seed file in place. Apply the refreshed seed with the same `psql` command from setup. [IGDB API documentation](https://api-docs.igdb.com/) · [Twitch application authentication](https://dev.twitch.tv/docs/authentication/getting-tokens-oauth/#client-credentials-grant-flow)

### Reset a disposable catalog

Use these commands only on a disposable development or test database, with `$config` and `$migrationUrl` set as in setup. The down step deletes the migration-managed tables and their data, including tables from future migrations. It keeps the shared `pg_trgm` extension.

```powershell
docker compose run --rm migrate -database $migrationUrl down -all
if ($LASTEXITCODE -ne 0) { throw 'Catalog rollback failed' }
docker compose run --rm migrate -database $migrationUrl up
if ($LASTEXITCODE -ne 0) { throw 'Catalog migration failed' }
docker compose exec -T -e "PGPASSWORD=$($config.POSTGRES_PASSWORD)" db psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -U $config.POSTGRES_USER -d $config.POSTGRES_DB -f /dev-seeds/demo_catalog.sql
if ($LASTEXITCODE -ne 0) { throw 'Demo seed failed' }
```

To switch to the fictional fixtures on a disposable database, use `/dev-seeds/catalog.sql` in the final command instead.

## Read-only catalog API

| Endpoint | Returns |
| --- | --- |
| `GET /api/health` | API and database connectivity. HTTP 503 when the database ping fails. |
| `GET /api/products` | Products, page, limit and total. Supports `q`, repeatable `platform` and `region`, inclusive cent-based `min_price` and `max_price`, `sort`, `page`, and `limit`. |
| `GET /api/products/filters` | Available platform and region values. |
| `GET /api/products/{slug}` | Full description, best available offer and seller offers with available quantities. Missing products return HTTP 404. |
| `GET /api/homepage/banners` | Active banners with subtitles, images and target product slugs. |
| `GET /api/homepage/best-sellers` and `GET /api/homepage/deals` | Up to eight distinct in-stock games ranked by popularity or by the percentage saved on their cheapest available offer. |

The default list page size is 20 and the maximum is 100. Sort values are `popularity`, `relevance`, `price_asc`, `price_desc`, and `name_asc`. Search matches exact titles, substrings, and, for terms of at least three characters, fuzzy matches. Sold-out products have `cheapestOffer: null`. Digital key codes stay server-side.

```powershell
$api = 'http://127.0.0.1:8080/api'
Invoke-RestMethod "$api/health"
Invoke-RestMethod "$api/products?q=elden&platform=pc&platform=playstation-5&region=GLOBAL&region=EU&max_price=5000&sort=price_asc"
Invoke-RestMethod "$api/products/elden-ring-pc-global"
Invoke-RestMethod "$api/products/filters"
Invoke-RestMethod "$api/homepage/banners"
Invoke-RestMethod "$api/homepage/best-sellers"
Invoke-RestMethod "$api/homepage/deals"
```

## Storefront discovery

Featured banners link to their featured games. The arrows and selectors change banners independently. Product cards offer **View deals**, which opens the seller offers section, and **Add to cart**, which validates the displayed seller offer and desired quantity with a live quote before adding. A higher price requires review before adding, and an unavailable offer is never replaced automatically.

Focusing the empty header search shows up to eight distinct titles ranked by PostgreSQL at `GET /api/products/popular-searches`. The live dropdown waits about 250 ms before querying the same catalog search used by the store. It shows matching titles and product variants. Use the arrow keys to select, Enter to open, or Escape to dismiss. Catalog ranking favors exact, prefix, and substring matches before fuzzy matches. The fuzzy fallback combines trigram title and word scores to handle misspellings.

## Shopping cart

Adding an offer from a product page opens a confirmation modal with the updated item count. **Continue shopping** closes it and keeps you on the product page. **View cart** opens the full cart. The close button and Escape also dismiss the modal and return focus to the add button.

The header cart icon opens a mini-cart with live prices, quantity controls, and a link to `/cart`. The mini-cart fetches quotes only while open, and price increases must be accepted on the full cart page. Checkout becomes available when the current quote confirms stock and all unit prices are accepted. Each seller offer is a separate line. The cart stores offer IDs, quantities and comparison prices in this browser and survives reloads, sign-in and sign-out. Cart edits sync across same-origin tabs through local storage. Live prices and stock refresh on open, cart changes, window focus, and every 15 seconds while visible. If a quote fails, use **Try again**.

A lower price applies automatically with a notice. A higher price requires explicit acceptance, and unavailable or insufficient stock keeps the cart from becoming ready. The order summary shows live EUR totals from the API. Checkout uses simulated payment and does not ask for payment information. The checkout backend independently verifies accepted prices and stock inside the purchase transaction.

`POST /api/cart/quote` is available to guests. Send `Content-Type: application/json` and an `items` array with up to 50 distinct positive offer IDs and quantities from 1 to 10. The body limit is 8 KiB. Duplicate fields, unknown fields, and trailing data are rejected. An empty array returns an empty quote.

```json
{"items":[{"offerId":12,"quantity":2},{"offerId":18,"quantity":1}]}
```

The response preserves the request order and gives each line its current product, seller, unit price, available quantity and line total when available. `offer_not_found` returns a null offer and `insufficient_stock` includes the current offer. Both issues have null line totals and set `canCheckout` to false. `totalCents` sums complete, fulfillable lines in integer EUR cents. The quote does not reserve stock or expose keys.

## Storefront authentication

With PostgreSQL migrated and both dev servers running, open `http://127.0.0.1:5173` or the exact origin configured in `AUTH_ORIGIN`. The storefront proxies `/api` through Vite. Register at `/register` or sign in at `/login`. The header links to `/account` and offers sign-out after authentication. Opening `/account` while signed out takes you to sign-in and returns you to the protected page after success.

The browser manages the HttpOnly cookie. The storefront keeps the current user in the TanStack Query cache and checks `/api/auth/me` on reload. An expired or missing session shows the guest header. If the session check fails for another reason, the header offers a retry. The store and catalog stay available independently of authentication.

To smoke-test the flow, open `/account` while signed out, follow the registration link, and create a disposable test account. Reload on the account page, sign out, retry registration with the same email, and then try signing in with a wrong password and the correct one. Repeat at a narrow viewport to check layout and keyboard access.

## Authentication API

The backend issues PostgreSQL-backed sessions. Session cookies expire after seven days and use HttpOnly and SameSite=Lax. HTTPS deployments use Secure cookies with a `__Host-` prefix. Register, login and logout require an `Origin` header exactly matching `AUTH_ORIGIN`, including for scripted requests. Use the same public origin for the storefront and API.

| Endpoint | Success |
| --- | --- |
| `POST /api/auth/register` | HTTP 201 with `{ id, email }` and a session cookie. Accepts JSON with `email` and `password`. |
| `POST /api/auth/login` | HTTP 200 with `{ id, email }` and a new session cookie. Revokes the incoming session, if any. |
| `GET /api/auth/me` | HTTP 200 with the signed-in user or HTTP 401 when the session is missing, invalid, or expired. |
| `POST /api/auth/logout` | HTTP 204. Revokes the incoming session and clears its cookie. A request without a session also succeeds. |

Email addresses are trimmed, lowercased, and limited to standard ASCII email syntax. Duplicate registrations return HTTP 409. Passwords must be at least 12 characters and at most 128 UTF-8 bytes. Incorrect logins share a generic HTTP 401 response. Request bodies are limited to 4 KiB. PostgreSQL stores salted Argon2id password hashes and SHA-256 session token hashes.

From PowerShell with the local Vite proxy and API running:

```powershell
$authApi = 'http://127.0.0.1:5173/api/auth'
$origin = @{ Origin = 'http://127.0.0.1:5173' }
$demoEmail = Read-Host 'Demo email'
$demoPassword = Read-Host 'Demo password' -AsSecureString
try {
    $payload = @{
        email = $demoEmail
        password = [System.Net.NetworkCredential]::new('', $demoPassword).Password
    } | ConvertTo-Json
    Invoke-RestMethod "$authApi/register" -Method Post -Headers $origin -ContentType 'application/json' -Body $payload -SessionVariable keyframeSession
    Invoke-RestMethod "$authApi/login" -Method Post -Headers $origin -ContentType 'application/json' -Body $payload -WebSession $keyframeSession
    Invoke-RestMethod "$authApi/me" -WebSession $keyframeSession
    Invoke-RestMethod "$authApi/logout" -Method Post -Headers $origin -WebSession $keyframeSession
} finally {
    Remove-Variable payload, demoPassword -ErrorAction SilentlyContinue
}
```

The rate limiter allows five registration attempts and ten login attempts per client in 15 minutes. IPv6 clients share a window per /64. Local development and generic production use the TCP peer and ignore forwarded headers. Render mode uses the ingress checks above. Expired sessions are rejected immediately. Successful authentication can trigger one cleanup of up to 500 expired sessions per hour per process.

## Storefront checkout

Open **Checkout** from the cart or mini-cart. If you need to sign in or register, the storefront keeps your cart and returns you to checkout. Checkout rechecks prices and stock before you can confirm a simulated purchase. Price increases still require acceptance on the full cart. Review any changes before confirming again.

Checkout requests time out after 25 seconds. If the response is interrupted or times out, choose **Recover purchase** from the cart, mini-cart, or account page. Recovery is available even when the cart is empty or its live quote has changed. **Retry saved purchase** sends the original selections and idempotency key. A single shared record in local storage survives reloads and is cleared across tabs when the outcome is resolved. Sign in with the account that started the purchase. If the API reports that the key was used for different selections, the saved record stays blocked and directs the owner to review order history. Checkout requires a secure context with Web Locks and writable browser storage. A saved cart receipt prevents the same order from removing its quantities twice, including after reloads or recovery in another tab.

Successful purchases open the order detail page. Use **My orders** on the account page to return to past purchases. The order detail offers reveal and copy controls for non-redeemable demo keys. The storefront keeps key codes out of browser storage.

## Checkout and orders API

Checkout, history, and order detail require a session cookie. Checkout also requires an `Origin` header matching `AUTH_ORIGIN`. The storefront sends an optional `X-Expected-Account-ID` header so the API can reject a request if another tab changed the signed-in account.

| Endpoint | Success |
| --- | --- |
| `POST /api/checkout` | HTTP 201 and the committed order, including its assigned digital keys. An identical retry returns HTTP 200 with the same order. |
| `GET /api/orders?page=1&limit=20` | HTTP 200 with `orders`, `page`, `limit`, and `hasMore`. Newest orders are first. Each summary contains the ID, timestamp, currency, total in cents, and payment status. The list omits keys. |
| `GET /api/orders/{id}` | HTTP 200 with purchase-time product and seller data, line totals, and assigned keys for the owner. Missing orders and orders owned by someone else both return HTTP 404. |

Send `Content-Type: application/json` and an `Idempotency-Key` header with 1–128 ASCII letters, digits, periods, underscores, or hyphens. Generate a fresh key for each new purchase. The 8 KiB JSON body accepts 1–50 distinct positive offer IDs and quantities from 1 to 10. Include an accepted unit price in integer EUR cents for each offer. Page ranges from 1 to 10000 and limit from 1 to 100.

```json
{"items":[{"offerId":12,"quantity":2,"acceptedPriceCents":1499}]}
```

A committed purchase is scoped to the current user and normalized by offer ID, so reordering items does not change the meaning of a retry. If the response is interrupted, retry with the same key and selections. Reusing the same key with different items, quantities, or accepted prices returns HTTP 409 with `idempotency_key_reused`. A price or inventory conflict returns HTTP 409 with `conflicts` and a fresh `quote` in the cart quote format. Conflict codes include `price_changed`, `insufficient_stock`, and `offer_not_found`. Review the quote before submitting updated selections. A conflict creates no order and allocates no keys.

Checkout records simulated successful payment and uses locked inventory and database prices in one transaction. Order detail exposes assigned keys only after commit and only to the owner. Migration `000003` adds orders and links allocated keys directly to order items. Rolling back that migration drops order history and the key links. The allocated timestamps remain set, including for previously allocated seed keys.

## Verification

Run the build and Go tests from the repository root. The importer tests mock Twitch and IGDB responses.

```powershell
Push-Location frontend
npm.cmd run build
node --experimental-strip-types --test tests/*.test.mjs
Pop-Location

Push-Location backend
go test ./...
go vet ./...
Pop-Location
```

### PostgreSQL integration tests

Run the following from the repository root in a fresh PowerShell tab. The disposable Compose project gets its own database volume and a randomly assigned host port. The catalog and homepage tests use the fictional test seed and temporarily allocate fixture keys to verify live pricing. Cart tests create temporary offers and exercise live prices and stock. Authentication tests create test users and sessions. Order tests create temporary buyers and inventory, check key ownership and rollback, and run concurrent purchases. Run order tests only in a disposable database. Importer tests use mocked HTTP responses.

```powershell
$testCompose = @('--env-file', '.env.example', '--project-name', ('eneba-catalog-api-test-' + [Guid]::NewGuid().ToString('N').Substring(0, 10)))
$env:POSTGRES_PORT = '0'
$env:POSTGRES_DB = 'marketplace_catalog_api_test'
$env:POSTGRES_USER = 'marketplace_test'
$env:POSTGRES_PASSWORD = 'catalog_api_test_local'
$testUrl = 'postgres://marketplace_test:catalog_api_test_local@db:5432/marketplace_catalog_api_test?sslmode=disable'

try {
    docker compose @testCompose up -d --wait db
    if ($LASTEXITCODE -ne 0) { throw 'Test database failed to start' }
    docker compose @testCompose run --rm migrate -database $testUrl up 2
    if ($LASTEXITCODE -ne 0) { throw 'Catalog and auth migrations failed' }
    docker compose @testCompose exec -T -e "PGPASSWORD=$env:POSTGRES_PASSWORD" db psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -U $env:POSTGRES_USER -d $env:POSTGRES_DB -f /dev-seeds/catalog.sql
    if ($LASTEXITCODE -ne 0) { throw 'Test seed failed' }
    foreach ($steps in @('up', 'down 1', 'up')) {
        $migrationArgs = $steps -split ' '
        docker compose @testCompose run --rm migrate -database $testUrl @migrationArgs
        if ($LASTEXITCODE -ne 0) { throw 'Order migration verification failed' }
    }
    $address = docker compose @testCompose port db 5432
    if ($LASTEXITCODE -ne 0) { throw 'Could not resolve the database port' }
    $env:CATALOG_TEST_DATABASE_URL = $testUrl.Replace('db:5432', $address.Trim())
    $env:AUTH_TEST_DATABASE_URL = $env:CATALOG_TEST_DATABASE_URL
    $env:CART_TEST_DATABASE_URL = $env:CATALOG_TEST_DATABASE_URL
    $env:ORDERS_TEST_DATABASE_URL = $env:CATALOG_TEST_DATABASE_URL
    Push-Location backend
    try {
        go test -p 1 -count=1 ./...
        if ($LASTEXITCODE -ne 0) { throw 'Go tests failed' }
        go vet ./...
        if ($LASTEXITCODE -ne 0) { throw 'Go vet failed' }
    } finally { Pop-Location }
} finally {
    Remove-Item Env:CATALOG_TEST_DATABASE_URL, Env:AUTH_TEST_DATABASE_URL, Env:CART_TEST_DATABASE_URL, Env:ORDERS_TEST_DATABASE_URL -ErrorAction SilentlyContinue
    docker compose @testCompose down --volumes
}
```

The catalog and homepage integration tests require `CATALOG_TEST_DATABASE_URL`, the authentication integration tests require `AUTH_TEST_DATABASE_URL`, the cart integration tests require `CART_TEST_DATABASE_URL`, and the order integration tests require `ORDERS_TEST_DATABASE_URL`. With cgo and a compatible C compiler enabled, run `go test -race -count=1 ./internal/orders` from `backend` while the disposable database is up. Unit tests and mocked importer tests run without PostgreSQL.

## Attribution and limitations

Game metadata and artwork are attributed to [IGDB](https://www.igdb.com/). Artwork depends on CDN availability, with local CSS fallbacks. Keyframe is a demo marketplace with a read-only product catalog, session-backed accounts, and a browser-local cart with live price and stock quotes. Quotes do not reserve inventory. Checkout and order history are available in the storefront with simulated payment. Real payments and external key redemption are unavailable. Email validation checks syntax only. Account verification and recovery are unavailable.

## AI conversation logs for submission

Keep a complete transcript of each assignment chat. In Codex Desktop, look for **Copy conversation** or **Copy as Markdown** in the chat menu after the final response, then save the copied transcript under the ignored `assignment-logs/` directory or another private location. If the menu entry is unavailable and the same session appears in Codex CLI, resume it with `codex resume` and run `/export`. [Codex CLI export instructions](https://learn.chatgpt.com/docs/developer-commands?surface=cli)

For eligible ChatGPT accounts, use **Settings → Data Controls → Export Data** and verify that the downloaded archive contains the relevant chat. If an export is unavailable, copy the full visible conversation, including prompts and replies, into a local file before submission. Open the saved file and check that it includes the first prompt and the last reply. [ChatGPT data export instructions](https://help.openai.com/en/articles/7260999-exporting-your-chatgpt-history-and-data)

