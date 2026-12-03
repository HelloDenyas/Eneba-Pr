# Eneba-inspired marketplace

A marketplace foundation with a React and TypeScript frontend and a Go REST API. The landing page displays API and database connectivity. The REST API provides health and read-only catalog endpoints.

## Local setup on Windows

Use PowerShell with Node.js 22.15.0, npm 11.4.2, Go 1.27.4, and Docker Desktop running with Linux containers. Run the following from the repository root:

```powershell
Copy-Item .env.example .env
docker compose up -d --wait db
```

If your Docker installation exposes the standalone Compose command, substitute `docker-compose` for `docker compose` throughout. PostgreSQL 17 is published on local port `55432` and uses a named volume that persists across restarts.

In a PowerShell tab at the repository root, start the API:

```powershell
$config = Get-Content .env -Raw | ConvertFrom-StringData
$env:DATABASE_URL = $config.DATABASE_URL
$env:API_ADDR = $config.API_ADDR
Set-Location backend
go run ./cmd/api
```

In a second PowerShell tab at the repository root, start the frontend:

```powershell
Set-Location frontend
npm.cmd ci
npm.cmd run dev
```

Open [the frontend](http://127.0.0.1:5173). Vite reads `API_PROXY_TARGET` from the root `.env` and forwards `/api` requests to the Go server. Restart Vite and the API after changing their settings. If you change the database port or credentials, update `DATABASE_URL` to match and URL-encode any reserved characters in credentials. PostgreSQL uses the initialization credentials when it first creates the data volume. Keep local credentials in the ignored `.env` file.

## Verification

Run the connectivity and HTTP checks from the repository root while the services are running:

```powershell
$config = Get-Content .env -Raw | ConvertFrom-StringData
docker compose exec -e "PGPASSWORD=$($config.POSTGRES_PASSWORD)" db psql -h 127.0.0.1 -U $config.POSTGRES_USER -d $config.POSTGRES_DB -c 'SELECT 1;'
Invoke-RestMethod "http://$($config.API_ADDR)/api/health"
Invoke-RestMethod http://127.0.0.1:5173/api/health
```

The API returns HTTP 200 with `{"status":"ok","database":"up"}` when PostgreSQL is reachable and HTTP 503 with `{"status":"unavailable","database":"down"}` when the ping fails or times out.

```powershell
Push-Location frontend
npm.cmd run build
Pop-Location

Push-Location backend
go test ./...
Pop-Location
```

Stop the API and frontend with Ctrl+C in their respective tabs. Stop PostgreSQL with `docker compose down` from the repository root.

## Catalog database

Use parameterized raw SQL through pgx. Keep paired, versioned `.up.sql` and `.down.sql` files in `backend/migrations/`. Run migrations explicitly with the Compose `migrate` service, which uses the [golang-migrate CLI](https://github.com/golang-migrate/migrate).

### Migrate and seed

Run from the repository root in PowerShell after creating `.env`. The migration container connects to PostgreSQL at `db:5432` on the Compose network. The API still uses the host-facing `DATABASE_URL` from `.env`.

```powershell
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
```

Load the optional development fixtures after migration succeeds. The seed contains fictional sellers and fake keys. Cover and banner URLs are local paths reserved for future assets. Re-running it against the same seed data leaves existing fixture rows and key allocations in place.

```powershell
docker compose exec -T -e "PGPASSWORD=$($config.POSTGRES_PASSWORD)" db psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -U $config.POSTGRES_USER -d $config.POSTGRES_DB -f /dev-seeds/catalog.sql
```

### Reset a disposable catalog database

The `down -all` command rolls back every applied migration and removes the entire migration-managed development schema, including tables added by future migrations and all their data. Use these commands only against a disposable development or test database with `$config` and `$migrationUrl` set as above for that database.

```powershell
docker compose run --rm migrate -database $migrationUrl down -all
if ($LASTEXITCODE -ne 0) { throw 'Catalog rollback failed' }
docker compose run --rm migrate -database $migrationUrl up
if ($LASTEXITCODE -ne 0) { throw 'Catalog migration failed' }
docker compose exec -T -e "PGPASSWORD=$($config.POSTGRES_PASSWORD)" db psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -U $config.POSTGRES_USER -d $config.POSTGRES_DB -f /dev-seeds/catalog.sql
if ($LASTEXITCODE -ne 0) { throw 'Catalog seed failed' }
```

The down migration leaves the `pg_trgm` extension installed so other database objects can keep using it.

### Catalog queries

A product is one named game on a particular platform and in a particular region. Each seller can list one offer per product. Prices are integer EUR cents. An offer is in stock when at least one of its keys has a null `allocated_at`. A ranked product uses a positive, unique `popularity_rank`, with 1 first.

Use a lateral lookup to get each product's cheapest in-stock offer. The ordered offer index supports walking prices from lowest to highest, and the partial key index supports the availability check. The offer ID breaks ties, and the left join keeps sold-out products with null offer and price values.

```sql
SELECT p.id, p.name, cheapest.offer_id, cheapest.price_cents
FROM products AS p
LEFT JOIN LATERAL (
    SELECT o.id AS offer_id, o.price_cents
    FROM offers AS o
    WHERE o.product_id = p.id
      AND EXISTS (
          SELECT 1
          FROM digital_keys AS k
          WHERE k.offer_id = o.id AND k.allocated_at IS NULL
      )
    ORDER BY o.price_cents, o.id
    LIMIT 1
) AS cheapest ON true;
```

For homepage best sellers, filter to products with a popularity rank and an available offer, then order by `p.popularity_rank`. For future fuzzy search, the GIN index on `products.name` supports the `pg_trgm` similarity operator `%`.

## Catalog API

Apply the catalog migrations before calling these endpoints. They are read-only and return camelCase JSON.

| Endpoint | Response |
| --- | --- |
| `GET /api/products` | `{ products, page, limit, total }`, where `total` counts all matches before pagination |
| `GET /api/products/{slug}` | Product summary, description, and `offers` with seller ID, slug, name, rating, and `availableQuantity` |
| `GET /api/products/filters` | `{ platforms, regions }` with distinct, alphabetically sorted values |

A product summary contains `id`, `slug`, `name`, `platform`, `region`, `coverUrl`, `popularityRank`, `inStock`, and `cheapestOffer`. Each offer reports `id`, `priceCents`, and `originalPriceCents`. Sold-out products have `inStock: false` and `cheapestOffer: null`. Detail offers with stock appear first, with each group ordered by price and offer ID. Empty collections are JSON arrays. Key codes are private.

| List parameter | Behavior |
| --- | --- |
| `q` | Case-insensitive product-name search, up to 200 characters. Relevance ranks exact names before literal substrings, then fuzzy word matches. Terms shorter than three characters use exact and substring matching. |
| `platform`, `region` | Repeat a parameter to match any of its values. When both are provided, a product must match both groups. |
| `min_price`, `max_price` | Inclusive nonnegative integer EUR cents. Both bounds apply to the cheapest in-stock offer, and either bound excludes sold-out products. |
| `sort` | `popularity`, `relevance`, `price_asc`, `price_desc`, or `name_asc`. The default is popularity for browsing and relevance for search. Default sorts and price sorts put sold-out products last. Explicit `sort=relevance` ranks matches across stock states. |
| `page`, `limit` | Positive integers. Defaults are page 1 and 20 products per page. The maximum limit is 100. |

Invalid list parameters or malformed slugs return HTTP 400. An unknown product slug returns HTTP 404. Requests for pages beyond the last page return an empty product array and the matching total.

```powershell
$api = 'http://127.0.0.1:8080/api'
Invoke-RestMethod "$api/products?q=astral&platform=steam&platform=xbox&region=EU&region=NA&max_price=4000&sort=price_asc&page=1&limit=10"
Invoke-RestMethod "$api/products/astral-cartographers-steam-global"
Invoke-RestMethod "$api/products/filters"
```

### Homepage collections

Each endpoint returns a JSON array, including `[]` when no rows qualify. These endpoints take no query parameters. Best sellers and deals group game names case-insensitively before sorting and limiting the results.

| Endpoint | Response |
| --- | --- |
| `GET /api/homepage/banners` | Active banners ordered by position. Each includes `id`, `slug`, `title`, `subtitle`, `imageUrl`, `targetProductSlug`, and `position`. Start times are inclusive, end times are exclusive, and a missing time leaves that end of the schedule open. |
| `GET /api/homepage/best-sellers` | Up to 8 distinct games. Each game is represented by its highest-ranked in-stock variant, with the lowest popularity rank first. |
| `GET /api/homepage/deals` | Up to 8 distinct games. Each game is represented by the variant with the largest percentage discount on its cheapest in-stock offer. Savings are ordered by `(originalPriceCents - priceCents) / originalPriceCents` descending, with product ID ascending for ties. |

```powershell
Invoke-RestMethod "$api/homepage/banners"
Invoke-RestMethod "$api/homepage/best-sellers"
Invoke-RestMethod "$api/homepage/deals"
```

### PostgreSQL integration tests

Run the following from the repository root in a fresh PowerShell tab. The disposable Compose project gets its own database volume and a randomly assigned host port. The catalog and homepage tests use the development seed and temporarily allocate fixture keys to verify live pricing.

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
    docker compose @testCompose run --rm migrate -database $testUrl up
    if ($LASTEXITCODE -ne 0) { throw 'Test migration failed' }
    docker compose @testCompose exec -T -e "PGPASSWORD=$env:POSTGRES_PASSWORD" db psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -U $env:POSTGRES_USER -d $env:POSTGRES_DB -f /dev-seeds/catalog.sql
    if ($LASTEXITCODE -ne 0) { throw 'Test seed failed' }
    $address = docker compose @testCompose port db 5432
    if ($LASTEXITCODE -ne 0) { throw 'Could not resolve the database port' }
    $env:CATALOG_TEST_DATABASE_URL = $testUrl.Replace('db:5432', $address.Trim())
    Push-Location backend
    try {
        go test -p 1 -count=1 ./...
        if ($LASTEXITCODE -ne 0) { throw 'Go tests failed' }
    } finally { Pop-Location }
} finally {
    Remove-Item Env:CATALOG_TEST_DATABASE_URL -ErrorAction SilentlyContinue
    docker compose @testCompose down --volumes
}
```

Without `CATALOG_TEST_DATABASE_URL`, `go test ./...` runs the handler tests and skips the PostgreSQL integration test.

## AI conversation logs for submission

Keep a complete transcript of each assignment chat. In Codex Desktop, look for **Copy conversation** or **Copy as Markdown** in the chat menu after the final response, then save the copied transcript under the ignored `assignment-logs/` directory or another private location. If the menu entry is unavailable and the same session appears in Codex CLI, resume it with `codex resume` and run `/export`. [Codex CLI export instructions](https://learn.chatgpt.com/docs/developer-commands?surface=cli)

For eligible ChatGPT accounts, use **Settings ā†’ Data Controls ā†’ Export Data** and verify that the downloaded archive contains the relevant chat. If an export is unavailable, copy the full visible conversation, including prompts and replies, into a local file before submission. Open the saved file and check that it includes the first prompt and the last reply. [ChatGPT data export instructions](https://help.openai.com/en/articles/7260999-exporting-your-chatgpt-history-and-data)

