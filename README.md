# Keyframe

**[Open the live demo](https://keyframe-marketplace.onrender.com)**

Keyframe is a non-commercial software engineering internship demonstration of a digital game marketplace. It is an independent assignment project with no affiliation with Eneba or any game publisher.

## Marketplace functionality

- Browse scheduled homepage banners, best sellers and deals. Search with popular terms, live product suggestions and typo tolerance. The store supports shareable URL filters for platform, region and price, plus sorting and pagination.
- Compare seller ratings, prices, discounts and availability on product pages. Add offers from product cards or seller listings. Use the mini-cart or full cart to change quantities, remove offers and review live quotes. Price increases require acceptance and price decreases update automatically.
- Register, sign in and sign out. A guest cart survives sign-in, and protected routes resume after authentication.
- Review a simulated checkout, recover an interrupted purchase, then browse paginated order history. Order detail is owner-only and provides reveal and copy controls for non-redeemable demo keys.

## Screenshots

![Desktop homepage with the featured banner and best sellers](docs/screenshots/home-desktop.jpg)

| View | Desktop | Mobile |
| --- | --- | --- |
| Homepage | [Desktop](docs/screenshots/home-desktop.jpg) | [Mobile](docs/screenshots/home-mobile.jpg) |
| Store | [Desktop](docs/screenshots/store-desktop.jpg) | [Mobile](docs/screenshots/store-mobile.jpg) |
| Product detail | [Desktop](docs/screenshots/product-desktop.jpg) | [Mobile](docs/screenshots/product-mobile.jpg) |
| Checkout review | [Desktop](docs/screenshots/checkout-desktop.jpg) | [Mobile](docs/screenshots/checkout-mobile.jpg) |

The homepage, store and product views are from the live deployment. The checkout review uses a disposable local demo account and seeded inventory.

## Architecture

| Layer | Stack |
| --- | --- |
| Browser | React, TypeScript, Vite, Tailwind CSS, React Router and TanStack Query |
| API | Go, Chi, pgx/v5 and parameterized SQL |
| Data | PostgreSQL 17, `pg_trgm` and golang-migrate |
| Deployment | One non-root Docker image on Render Free, with Neon PostgreSQL over verified TLS |

```mermaid
flowchart LR
    B["Browser · React"] -->|HTTPS| E["Render public ingress"]
    subgraph D["Single Docker service"]
        S["Go HTTP server"]
        U["Vite static build"]
        A["Chi REST API"]
        F["Health · homepage · catalog · auth · cart · orders"]
        S --> U
        S --> A --> F
    end
    E --> S
    F -->|pgx and SQL over TLS| P[("Neon PostgreSQL 17")]
    B -->|Artwork| CDN["IGDB CDN"]
    I["Standalone IGDB importer"] -->|Writes demo seed| Q["Versioned migrations and demo SQL"]
    Q -->|Applied separately| P
```

### Engineering decisions

- **Modular monolith.** Feature packages keep handlers and SQL together behind a single API. One process and database keep deployment and checkout coordination simple. Feature throughput shares the process and database pool.
- **Search.** PostgreSQL ranks exact and partial title matches ahead of trigram-based fuzzy matches. Word and token similarity help with mistyped or multiword queries. Very short queries use literal matching. PostgreSQL keeps search and stock-aware pricing in one query path without a separate index service.
- **Homepage.** The client loads banners, best sellers and deals independently, so each section can render or retry separately. PostgreSQL schedules banners and deduplicates ranked games and deals by name before taking the top eight. Seeded popularity is a ranking fixture.
- **Sessions.** Argon2id hashes passwords and PostgreSQL stores SHA-256 hashes of random session tokens. The browser holds a seven-day HttpOnly cookie. Same-origin mutation checks and account-scoped caches protect private views. The database makes sessions revocable across restarts at the cost of a lookup for signed-in requests.
- **Live inventory and prices.** Unallocated key rows determine stock. An indexed lateral lookup selects the cheapest offer with an available key, so browsing and quoting reflect purchases without maintaining counters. Cart quotes can change until checkout commits.
- **Checkout.** One PostgreSQL transaction takes a per-user idempotency lock, checks the normalized request hash, then locks offers in ID order and locks available keys. It rechecks stock and accepted integer-cent prices before storing order snapshots and assigning keys. A retry of a committed request returns the same order. Contending purchases may wait for a lock and recheck availability.
- **Recovery and tab coordination.** A 25-second timeout leaves one shared, account-bound purchase attempt with the original payload and key. Web Locks coordinate retries and cart updates. A receipt prevents duplicate cart deductions, storage events synchronize cart and recovery state, and BroadcastChannel prompts session revalidation across tabs.
- **Single origin.** Go serves the compiled SPA and API from one hostname, which simplifies cookie and CSRF handling. A frontend release rebuilds the same Docker image. During local development, Vite proxies `/api` to Go.

### Database relationships

The diagram shows all application tables and the fields that connect them. A key belongs to one offer and may be linked to an order item. The composite foreign key `digital_keys(order_item_id, offer_id)` enforces that the key and item reference the same offer. Order items retain product and seller snapshots.

```mermaid
erDiagram
    PRODUCTS ||--o{ OFFERS : has
    SELLERS ||--o{ OFFERS : lists
    PRODUCTS ||--o{ BANNERS : promoted_by
    OFFERS ||--o{ DIGITAL_KEYS : owns
    USERS ||--o{ SESSIONS : signs_in_with
    USERS ||--o{ ORDERS : places
    ORDERS ||--o{ ORDER_ITEMS : contains
    OFFERS ||--o{ ORDER_ITEMS : purchased_as
    ORDER_ITEMS o|--o{ DIGITAL_KEYS : allocates
    PRODUCTS {
        bigint id PK
        text slug UK
        text name
        integer popularity_rank
    }
    SELLERS {
        bigint id PK
        numeric rating
    }
    OFFERS {
        bigint id PK
        bigint product_id FK
        bigint seller_id FK
        integer price_cents
    }
    BANNERS {
        bigint id PK
        bigint target_product_id FK
    }
    USERS {
        bigint id PK
        text email UK
    }
    SESSIONS {
        bytea token_hash PK
        bigint user_id FK
        timestamptz expires_at
    }
    ORDERS {
        bigint id PK
        bigint user_id FK
        text idempotency_key
        bytea request_hash
    }
    ORDER_ITEMS {
        bigint id PK
        bigint order_id FK
        bigint offer_id FK
        jsonb product_snapshot
        jsonb seller_snapshot
    }
    DIGITAL_KEYS {
        bigint id PK
        bigint offer_id FK
        bigint order_item_id FK
        timestamptz allocated_at
    }
```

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

## Deployment and project references

The Neon seed command runs the temporary PostgreSQL 17 container as root, installs `ca-certificates` if needed and uses `PGSSLROOTCERT=system` with `sslmode=verify-full`. The deployment guide also gives a clipboard alternative to masked PowerShell input.

- [HTTP API and request examples](docs/api.md)
- [PowerShell deployment and Neon initialization](docs/deployment.md)
- [Catalog import, seeding and local reset](docs/catalog.md)

## Verification

Run from the repository root. Use the disposable PostgreSQL recipe to exercise database integration cases, which skip when their test database URLs are unset. Importer tests use mocked responses.

```powershell
Push-Location frontend
npm.cmd ci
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

### Public deployment verification

An earlier browser regression on the public deployment covered desktop and mobile layouts, discovery, account flows, cart, one simulated purchase, key delivery, order ownership and production headers. The project author separately confirmed the production rate-limit fix from two networks:

1. Login attempts one through ten returned HTTP 401. Attempt eleven returned HTTP 429 with `Retry-After`.
2. Forged forwarding headers could not bypass the limit. A forged `CF-Connecting-IP` was rejected with HTTP 403.
3. A verified different public IP received HTTP 401. Returning to the original network still returned HTTP 429.

These are prior live results. The submission checks used a fresh local clone. All 15 frontend tests, the frontend build, the Docker build, Go tests with disposable PostgreSQL integration enabled, and `go vet` passed. The optional Go race test and a repeat of the live purchase or rate-limit tests were outside this submission run.

## Attribution and limitations

Game metadata and artwork are attributed to IGDB. The catalog is a checked-in snapshot, with browser images served by the IGDB CDN and local fallbacks when artwork is unavailable. Sellers, prices, stock and payments are simulated, and delivered keys cannot be redeemed. There is no email verification or password recovery. Checkout requires a recent browser with Web Locks, writable local storage and `AbortSignal.timeout`. The cart and pending purchase are local to the browser. [IGDB](https://www.igdb.com/)

Render Free and Neon compute can suspend when idle, so the first request can be slow. The deployment uses one web instance, and in-memory rate-limit windows reset on restart. [Render Free limits](https://render.com/docs/free) · [Neon scale to zero](https://neon.com/docs/introduction/scale-to-zero)

## AI-assisted development

ChatGPT assisted with architectural planning, implementation guidance, debugging and code reviews. Codex assisted with implementation, automated tests, browser verification and documentation. The verification section records the checks performed and distinguishes local results from earlier live observations. Keep the full assignment chat transcripts privately and share them through the assignment's designated submission channel. Use the chat export or copy controls when available, and verify that the export includes the first prompt and final reply. Save the transcript outside the repository or under the ignored `assignment-logs/` directory. [ChatGPT export guidance](https://help.openai.com/en/articles/7260999-exporting-your-chatgpt-history-and-data)
