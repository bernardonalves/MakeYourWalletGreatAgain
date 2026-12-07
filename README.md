# mwga

Make Your Wallet Great Again. It’s huge. Really huge.
Self-hosted, server-first budgeting app replacing Actual Budget. Specs: [phase 1](docs/specs/phase-1.md), [phase 2](docs/specs/phase-2.md).

## Develop

```sh
mise install                 # Go, sqlc, templ, Tailwind CLI, golangci-lint at pinned versions
mise run test
MWGA_DEV=1 mise run run      # http://127.0.0.1:8080, MWGA_DEV=1 allows login over plain http
```

`mise run generate` regenerates sqlc and templ code; `mise run css` rebuilds Tailwind. Both outputs are committed.

The checks CI runs, also runnable locally:

| Task | What |
|---|---|
| `mise run lint` | golangci-lint (`.golangci.yml`): vet, staticcheck, errcheck, gofmt and more |
| `mise run check-generated` | regenerates code and CSS, fails if that changes committed files |
| `mise run coverage` | tests with the race detector; fails below `COVERAGE_MIN` (70%) of hand-written code |

## Run with Docker

The image is distroless (static, nonroot): just the binary, CA certificates and tzdata, about 7 MB. Data lives in `/data`.

```sh
docker run -d --name mwga -p 8080:8080 -v mwga-data:/data git.example.com/example/mwga:latest
docker exec -it mwga /mwga create-user <username>
docker exec mwga /mwga create-token iphone-shortcuts      # for the JSON API

# Optional, into an empty database only; must end with "0 mismatches":
docker cp actual-export.zip mwga:/data/actual-export.zip
docker exec mwga /mwga import-actual /data/actual-export.zip
```

Put it behind a TLS proxy that forwards the `Host` header. Set `TZ` (for example `-e TZ=Europe/Lisbon`) so "today" and the current budget month follow your time zone.

## Run the binary

```sh
mise exec -- go build -o mwga ./cmd/mwga     # cross-compile with GOOS=linux GOARCH=amd64 (pure Go, no C compiler)
./mwga create-user <username>
./mwga import-actual <actual-export.zip>
./mwga serve
```

Environment: `MWGA_DB` (default `./mwga.db`), `MWGA_ADDR` (default `127.0.0.1:8080`, the image uses `0.0.0.0:8080`), `MWGA_DEV=1` for plain-http development.

## CI and releases (Gitea Actions)

Workflows live in `.gitea/workflows`:

- `lint.yml` and `test.yml` run on pushes to `master` and on pull requests.
- `release.yml` runs by hand (Actions tab, "Release", enter a version like `v0.1.0`). It lints and tests the commit, pushes `git.example.com/example/mwga:<version>` and `:latest` for linux/amd64 and linux/arm64, then creates the `v0.1.0` tag and a Gitea release with the changes since the previous tag.

Setup, once:

1. Create a personal access token (User settings, Applications) with the `write:package` and `write:repository` scopes.
2. Add it to this repository as an Actions secret named `RELEASE_TOKEN`. The release logs in to the registry as whoever runs the workflow, so use your own token and run it yourself.
3. The runner needs the Docker socket in job containers (act_runner mounts it by default) and must run jobs as root (the default runner images do), because the workflows install mise and, if missing, `gcc` and `jq`.
