# Operations

How to deploy, back up, upgrade, run CI and release. First-time setup (running the image, creating users and tokens, the one-time release setup) is in the [README](../README.md); this file covers the work after that, plus what to do when CI breaks.

## Back up

The database is the `mwga.db` file in `/data` (WAL mode, so `mwga.db-wal` and `mwga.db-shm` may sit beside it). Copy all of them while mwga is stopped:

```sh
docker stop mwga
docker run --rm -v mwga-data:/data -v "$PWD":/backup alpine cp -a /data "/backup/mwga-$(date +%F)"
docker start mwga
```

To restore, stop mwga and copy the files back into the volume.

## Delete an old account

`delete-account` permanently deletes a closed off-budget account, with its cards and transactions. Without `--yes` it only shows what would go:

```sh
docker exec mwga /mwga delete-account "Old Broker"
docker exec mwga /mwga delete-account "Old Broker" --yes
```

- **Transfers:** the other side of each transfer stays in its account, as a plain transaction paid to "Old Broker", so other balances and the budget don't change.
- **Money left:** accounts closed in mwga hold nothing, but ones imported closed from Actual can; the preview says how much goes with it.
- **Locked transactions** go too; the preview says how many.
- **Backup:** with `--yes` it first writes `mwga.db.before-delete-<name>-<date>-<time>` next to the database, while mwga keeps running. To undo, stop mwga and put that file back as `mwga.db` (removing `mwga.db-wal` and `mwga.db-shm`). Delete the backup once you're sure.
- **Refused:** open accounts and on-budget accounts.

## Upgrade

1. Back up (above).
2. `docker pull git.example.com/example/mwga:<version>`
3. Recreate the container with the same `/data` volume and environment.

Migrations run on every start (goose, embedded in the binary). If one fails, `serve` exits with the error, and the database keeps its previous schema, since each migration runs in a transaction. `/mwga version` prints the running version.

## CI runner

Every workflow runs on `raspi_runner_global`, so each of its limits shapes `.gitea/workflows`:

| Fact | Consequence |
|---|---|
| arm64 Raspberry Pi, Alpine host; jobs run in `docker.gitea.com/runner-images:ubuntu-latest` as root | Workflows install mise themselves (`curl https://mise.run`); `jq` and `docker` are already there. |
| It cannot reach gitea.com | Use the short form `actions/checkout@v6`. Write every other step as shell plus `mise run <task>`. |
| The kernel has a 39-bit address space | `go test -race` fails ("unsupported VMA range"). The race detector is the local `mise run test-race` task only. |
| BuildKit fails pulling `gcr.io` over IPv6 | Base images come from Docker Hub only. The final image is `FROM scratch`. |
| The Docker socket is mounted into jobs | The release builds multi-arch images with a `docker-container` buildx builder, removed at the end. |

## Reading CI results

With the `tea` CLI logged in to git.example.com:

```sh
tea api '/repos/<owner>/<repo>/actions/runs?limit=5' | jq -r '.workflow_runs[] | "\(.id) \(.path) \(.status) \(.conclusion) \(.head_sha[0:7])"'
tea api /repos/<owner>/<repo>/actions/runs/<run>/jobs | jq -r '.jobs[] | .id, (.steps[] | "  \(.name): \(.conclusion)")'
tea api /repos/<owner>/<repo>/actions/jobs/<job>/logs > job.log
```

## Release

1. Check that CI is green for the commit on `master`. A commit that only changed docs has no CI run of its own; the last code commit's run counts.
2. Actions tab, **Release**, **Run workflow**, enter the version (`v1.2.3`, one higher than the last tag).
3. Check the result: the release page lists the image, and `docker pull git.example.com/example/mwga:<version without v>` works.

What the release relies on:
- **Image owner:** the image is owned by the `Example` organization, because Gitea only lets the owner write a user account's packages ([decision 17](decisions.md)).
- **Registry login:** `release-bot` logs in with `RELEASE_TOKEN`, which must be the bot's own token with `write:package`.
- **Team permission:** the bot's org team (`Deployers`) needs **Packages: Write**.
- **Tag and release:** created with the workflow's automatic `GITEA_TOKEN`.

## When a release fails

| Log line | Cause | Fix |
|---|---|---|
| `401 Unauthorized: reqPackageAccess` on a blob upload, after `Login Succeeded` | The account that logged in may not write the image owner's packages. Either the token belongs to another account than `REGISTRY_USER`, the token lacks `write:package`, or the bot's team lacks Packages: Write. | In Gitea, open the token list in `release-bot`'s Settings, Applications: the token must be there, with package Read and Write. Then check the team's permissions in the org. |
| `network is unreachable` pulling from `gcr.io` | The runner's IPv6 route (see CI runner). | Use a Docker Hub base image. |
| `Tag vX.Y.Z already exists` | The version was released before. | Release the next version. |
| `Job cancelled` / `context canceled` in the middle of a step | Someone cancelled the run, or the runner restarted. | Run it again. |
| 403 or 404 from `/releases` in the last step | The workflow token may not create releases here. | Give `release-bot` Write access to the repository, add the `write:repository` scope to its token, and use `RELEASE_TOKEN` in that step. |

A failure after the image push leaves the image in the registry with no tag or release. Running the release again with the same version pushes the image again and finishes the job.
