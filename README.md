# mwga

Make Your Wallet Great Again. It’s huge. Really huge.
Self-hosted, server-first budgeting app replacing Actual Budget. Spec: [docs/specs/phase-1.md](docs/specs/phase-1.md).

## Develop

```sh
mise install                 # Go, sqlc, templ, Tailwind CLI at pinned versions
mise run test
MWGA_DEV=1 mise run run      # http://127.0.0.1:8080, MWGA_DEV=1 allows login over plain http
```

`mise run generate` regenerates sqlc and templ code; `mise run css` rebuilds Tailwind. Both outputs are committed.

## Run

```sh
mise exec -- go build -o mwga ./cmd/mwga     # cross-compile with GOOS=linux GOARCH=amd64 (pure Go, no C compiler)
./mwga create-user <username>
./mwga import-actual <actual-export.zip>     # optional, empty database only; must end with "0 mismatches"
./mwga create-token iphone-shortcuts         # for the JSON API
./mwga serve
```

Environment: `MWGA_DB` (default `./mwga.db`), `MWGA_ADDR` (default `127.0.0.1:8080`). Put it behind a TLS proxy that forwards the `Host` header.
