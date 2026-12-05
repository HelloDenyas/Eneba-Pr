# HTTP API

## Catalog and homepage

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

## Shopping cart

Adding an offer from a product page opens a confirmation modal with the updated item count. **Continue shopping** closes it and keeps you on the product page. **View cart** opens the full cart. The close button and Escape also dismiss the modal and return focus to the add button.

The header cart icon opens a mini-cart with live prices, quantity controls, and a link to `/cart`. The mini-cart fetches quotes only while open, and price increases must be accepted on the full cart page. Checkout becomes available when the current quote confirms stock and all unit prices are accepted. Each seller offer is a separate line. The cart stores offer IDs, quantities and comparison prices in this browser and survives reloads, sign-in and sign-out. Cart edits sync across same-origin tabs through local storage. Live prices and stock refresh on open, cart changes, window focus, and every 15 seconds while visible. If a quote fails, use **Try again**.

A lower price applies automatically with a notice. A higher price requires explicit acceptance, and unavailable or insufficient stock keeps the cart from becoming ready. The order summary shows live EUR totals from the API. Checkout uses simulated payment and does not ask for payment information. The checkout backend independently verifies accepted prices and stock inside the purchase transaction.

`POST /api/cart/quote` is available to guests. Send `Content-Type: application/json` and an `items` array with up to 50 distinct positive offer IDs and quantities from 1 to 10. The body limit is 8 KiB. Duplicate fields, unknown fields, and trailing data are rejected. An empty array returns an empty quote.

```json
{"items":[{"offerId":12,"quantity":2},{"offerId":18,"quantity":1}]}
```

The response preserves the request order and gives each line its current product, seller, unit price, available quantity and line total when available. `offer_not_found` returns a null offer and `insufficient_stock` includes the current offer. Both issues have null line totals and set `canCheckout` to false. `totalCents` sums complete, fulfillable lines in integer EUR cents. The quote does not reserve stock or expose keys.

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

The rate limiter allows five registration attempts and ten login attempts per client in 15 minutes. IPv6 clients share a window per /64. Local development and generic production use the TCP peer and ignore forwarded headers. Render mode uses the [documented ingress checks](deployment.md). Expired sessions are rejected immediately. Successful authentication can trigger one cleanup of up to 500 expired sessions per hour per process.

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

Order detail exposes delivered keys only to the authenticated owner.
