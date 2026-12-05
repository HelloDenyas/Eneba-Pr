# Deploy Keyframe to Render and Neon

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

Store the database URL in Render's environment settings. The application uses up to five PostgreSQL connections, opens them on demand, and closes idle connections after one minute. Render Free can take about a minute to resume after 15 minutes without traffic, and Neon compute can suspend when idle. Expect temporary slow responses on wake-up. Render Free is a single instance with an ephemeral filesystem. Rate limits reset on process restarts. [Render Free limits](https://render.com/docs/free) · [Render environment variables](https://render.com/docs/environment-variables) · [Neon scale to zero](https://neon.com/docs/introduction/scale-to-zero)

`APP_ENV=render` trusts the public Cloudflare ingress for a Render Free web service on its assigned `onrender.com` hostname. Render documents that Cloudflare adds `CF-Connecting-IP` to public requests and rejects client-supplied values. The application port is inaccessible directly from the public internet, and Free web services cannot receive Render private-network traffic. Keyframe requires the request host to match the configured hostname and accepts a single valid public unicast IP from `CF-Connecting-IP`. If the hostname or header check fails, the request uses one shared rate-limit bucket. Keyframe ignores `X-Forwarded-For`, `Forwarded`, and `True-Client-IP`. [Render client IP guidance](https://render.com/articles/host-pocketbase-on-render) · [Render private network](https://render.com/docs/private-network) · [Render web services](https://render.com/docs/web-services)

Use Render mode only with this public Free service configuration and no additional proxy or route to the app port. Render's private network bypasses Cloudflare, so switch to `APP_ENV=production` before using a service that can receive private-network traffic or another ingress path. That mode uses the TCP peer for rate limiting, so clients behind a proxy may share its limit. After deploying on Render, verify that exhausting the login limit on one network leaves a second network able to sign in.

## Initialize the Neon database with PowerShell

From the repository root, paste the direct Neon URL at the masked prompt. The migration image uses its bundled trust store. The temporary PostgreSQL 17 image runs as root so it can install the CA bundle if needed. PostgreSQL uses the system trust store and verifies the server certificate and hostname. The URL is held temporarily in the process environment and passed through to each short-lived container. Run this on a trusted machine with Docker Desktop. Output is suppressed so connection errors cannot accidentally print connection details. Check the URL, encoded password, and destination database if either step fails.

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
    docker run --rm --user 0:0 --env NEON_DIRECT_URL --mount "type=bind,source=$seeds,target=/seeds,readonly" --entrypoint /bin/sh postgres:17 -ec 'if [ ! -s /etc/ssl/certs/ca-certificates.crt ]; then apt-get update && apt-get install -y --no-install-recommends ca-certificates; fi; export PGSSLROOTCERT=system; exec psql "$NEON_DIRECT_URL" -X -v ON_ERROR_STOP=1 -f /seeds/demo_catalog.sql' *> $null
    if ($LASTEXITCODE -ne 0) { throw 'Neon demo seed failed' }
    Write-Output 'Neon migrations and demo seed completed.'
} finally {
    Remove-Item Env:NEON_DIRECT_URL -ErrorAction SilentlyContinue
    Remove-Variable neonAddress, neonSecret -ErrorAction SilentlyContinue
}
```

If the masked prompt cannot accept pasted text, copy the direct URL to the clipboard. Omit the `Read-Host` line and replace the first assignment inside `try` with `$env:NEON_DIRECT_URL = (Get-Clipboard -Raw).Trim()`. Run the same validation, commands, and cleanup. Clear the clipboard afterward and avoid clipboard history or sync for credentials.

Run only the migration command for later schema releases. The seed can refresh demo metadata and retains existing stock allocations and orders. Keep the disposable database reset commands out of this deployment workflow.

## Replenish demo inventory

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
