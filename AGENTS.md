# Project guidance

## Architecture

- `frontend/` is a React and TypeScript application built with Vite. Use React Router for routes, Tailwind CSS for styling, and TanStack Query for server state. Keep feature code in `src/features/<feature>/`.
- `backend/` is a Go modular monolith with a Chi REST API. Wire configuration, dependencies, and routes in `cmd/api/`. Give each feature an `internal/<feature>/` package and keep its HTTP handlers and database queries close to its behavior. Pass dependencies explicitly.
- Use the shared pgx connection pool and parameterized raw SQL. Put future schema changes in `backend/migrations/` as versioned SQL pairs for golang-migrate. Apply migrations outside API startup.

## Coding conventions

- Format Go files with `gofmt`. Use context-aware database calls and bounded timeouts for external work. Keep database and internal error details out of HTTP responses.
- Keep TypeScript strict. Use relative `/api` URLs in browser code. Keep secrets in server-side environment variables and document local configuration in `.env.example`.
- Track `frontend/package-lock.json`, `backend/go.mod`, and `backend/go.sum` when dependencies change. Keep new dependencies and abstractions proportional to the feature.

## Incremental development

- Deliver one small, verifiable feature at a time. Add a migration, API behavior, and UI only where the feature needs them. Update the README when setup or verification changes.
- Run `go test ./...` in `backend/` and `npm.cmd run build` in `frontend/`. Check changed API behavior against local PostgreSQL when it depends on database access.
- Preserve full assignment chat transcripts privately and follow the README export steps at the end of each session.
