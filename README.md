# Eneba-inspired marketplace

A marketplace foundation with a React and TypeScript frontend and a Go REST API. The landing page displays API and database connectivity. The only endpoint is `GET /api/health`.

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

## Database changes

Use parameterized raw SQL through pgx. When the first schema change is needed, add paired `.up.sql` and `.down.sql` files in `backend/migrations/` and apply them with the [golang-migrate CLI](https://github.com/golang-migrate/migrate). Run migrations explicitly as a separate step from API startup.

## AI conversation logs for submission

Keep a complete transcript of each assignment chat. In Codex Desktop, look for **Copy conversation** or **Copy as Markdown** in the chat menu after the final response, then save the copied transcript under the ignored `assignment-logs/` directory or another private location. If the menu entry is unavailable and the same session appears in Codex CLI, resume it with `codex resume` and run `/export`. [Codex CLI export instructions](https://learn.chatgpt.com/docs/developer-commands?surface=cli)

For eligible ChatGPT accounts, use **Settings → Data Controls → Export Data** and verify that the downloaded archive contains the relevant chat. If an export is unavailable, copy the full visible conversation, including prompts and replies, into a local file before submission. Open the saved file and check that it includes the first prompt and the last reply. [ChatGPT data export instructions](https://help.openai.com/en/articles/7260999-exporting-your-chatgpt-history-and-data)
