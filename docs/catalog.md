# Seeding and refreshes

The checked-in demo seed has 15 games, 40 variants, six fictional sellers and three featured banners. It includes game summaries, cover art and curated IGDB screenshots. Applying it again updates game and banner metadata while keeping existing offers and key allocations. `backend/seeds/catalog.sql` supplies the separate fictional integration fixtures.

## Import from IGDB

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

The importer verifies platforms, keeps the full game summaries, and uses the reviewed screenshot IDs for featured games. For an unpinned banner, it tries landscape screenshots before landscape artwork. A failed import leaves the existing seed file in place. Apply the refreshed seed with the same `psql` command from [Windows setup](../README.md#windows-setup). [IGDB API documentation](https://api-docs.igdb.com/) · [Twitch application authentication](https://dev.twitch.tv/docs/authentication/getting-tokens-oauth/#client-credentials-grant-flow)

## Reset a disposable catalog

Use these commands only on a disposable development or test database, with `$config` and `$migrationUrl` set as in [Windows setup](../README.md#windows-setup). The down step deletes the migration-managed tables and their data, including tables from future migrations. It keeps the shared `pg_trgm` extension.

```powershell
docker compose run --rm migrate -database $migrationUrl down -all
if ($LASTEXITCODE -ne 0) { throw 'Catalog rollback failed' }
docker compose run --rm migrate -database $migrationUrl up
if ($LASTEXITCODE -ne 0) { throw 'Catalog migration failed' }
docker compose exec -T -e "PGPASSWORD=$($config.POSTGRES_PASSWORD)" db psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -U $config.POSTGRES_USER -d $config.POSTGRES_DB -f /dev-seeds/demo_catalog.sql
if ($LASTEXITCODE -ne 0) { throw 'Demo seed failed' }
```

To switch to the fictional fixtures on a disposable database, use `/dev-seeds/catalog.sql` in the final command instead.
