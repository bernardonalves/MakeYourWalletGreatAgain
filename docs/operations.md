# Operations

How to deploy, back up, upgrade, run CI and release. First-time setup (running the image, creating users and tokens) is in the [README](../README.md); this file covers the work after that, the one-time CI setup, and what to do when CI breaks.

mwga lives in two places (decision 34): a private Gitea, where it is developed and released for the household, and a public GitHub repository that Gitea mirrors `master` to. Both run the same workflows from `.github/workflows`; where they differ, a workflow checks `GITHUB_SERVER_URL`.

## Back up

The database is the `mwga.db` file in `/data` (WAL mode, so `mwga.db-wal` and `mwga.db-shm` may sit beside it). Copy all of them while mwga is stopped:

```sh
docker stop mwga
docker run --rm -v mwga-data:/data -v "$PWD":/backup alpine cp -a /data "/backup/mwga-$(date +%F)"
docker start mwga
```

To restore, stop mwga and copy the files back into the volume.

## Interest that didn't show up

mwga adds interest when it starts and every day at 05:00 in the container's `TZ` (UTC without it). When a run fails, the account's **Account Settings** button gets an amber dot, and the log says why:

```sh
docker logs mwga 2>&1 | grep "adding interest failed"
```

Once the cause is fixed, press **Add missing interest** in that account's settings, restart mwga, or wait for the next 05:00: each adds everything missing, with its own dates, and never a day twice.

## Locked out after failed logins

After 5 failed logins in a row, a username waits 1 minute before the next try, then 2, 4 and so on up to 1 hour (decision 44). Devices already signed in and API tokens keep working. To clear every count at once, restart mwga: the counts live in memory.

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
2. `docker pull ghcr.io/bernardonalves/mwga:<version>`, or the image from your Gitea's registry.
3. Recreate the container with the same `/data` volume and environment.

Migrations run on every start (goose, embedded in the binary). If one fails, `serve` exits with the error, and the database keeps its previous schema, since each migration runs in a transaction. `/mwga version` prints the running version.

## Gitea: one-time setup

In the repository's Settings, Actions:

| Name | Kind | Value |
|---|---|---|
| `IMAGE_OWNER` | variable | the organization that owns the image: Gitea lets only the owner write a user account's packages ([decision 17](decisions.md)) |
| `REGISTRY_USER` | variable | the account that pushes the image; its team in that organization needs **Packages: Write** |
| `RELEASE_TOKEN` | secret | a token of `REGISTRY_USER` with the `write:package` scope |
| `MIRROR_REPO` | variable | the GitHub repository, as `owner/name` |
| `MIRROR_TOKEN` | secret | a GitHub fine-grained token for that one repository with **Contents** and **Workflows** read and write (pushes can change `.github/workflows`) |

Without the two mirror settings, `mirror.yml` fails and names them. Names can't start with `GITHUB_` or `GITEA_`: both platforms keep those for themselves. The tag and release use the workflow's automatic `GITEA_TOKEN`.

## GitHub: one-time setup

Nothing to add: the workflows use the automatic `GITHUB_TOKEN`. After the first release, open the `mwga` package (the profile's Packages tab), **Package settings**, and make it **public**, so `docker pull` works without logging in.

## Gitea CI runner

On Gitea every workflow runs on `raspi_runner_global`, so each of its limits shapes `.github/workflows`:

| Fact | Consequence |
|---|---|
| arm64 Raspberry Pi, Alpine host; jobs run in `docker.gitea.com/runner-images:ubuntu-latest` as root | Workflows install mise themselves: a pinned release binary, checked against its SHA-256 ("Bump mise, a tool or an action"); `jq` and `docker` are already there. |
| It cannot reach gitea.com | Use short-form actions, which it fetches from github.com: `actions/checkout` and Docker's official actions in the release (decision 35), each pinned to a commit (decision 46). Write every other step as shell plus `mise run <task>`. |
| The kernel has a 39-bit address space | `go test -race` fails ("unsupported VMA range"). Gitea CI leaves it out; GitHub CI runs `mise run test-race`. |
| BuildKit fails pulling `gcr.io` over IPv6 | Base images come from Docker Hub only. The final image is `FROM scratch`. |
| The Docker socket is mounted into jobs | The release builds multi-arch images with a `docker-container` buildx builder, removed at the end. |

## Bump mise, a tool or an action

Everything CI downloads is pinned to a version and checked against a checksum or a commit (decision 46).

- **A tool in `mise.toml`:** change its version, run `mise lock` (it writes the URL and checksum for every platform in `lockfile_platforms`) and commit `mise.toml` with `mise.lock`. CI installs with `MISE_LOCKED=1`, so a tool missing from `mise.lock`, or a download that doesn't match it, fails the install step.
- **mise itself:** in `ci.yml`, set `MISE_VERSION` and both `sum=` values to the lines for `linux-x64` and `linux-arm64` in that release's `SHASUMS256.txt` (`https://github.com/jdx/mise/releases/download/<version>/SHASUMS256.txt`). Then run `mise lock` with that version locally, in case the lockfile format changed.
- **An action:** find the commit its tag points to, and replace the SHA and the version comment in every workflow that uses it:

  ```sh
  git ls-remote --tags https://github.com/actions/checkout 'refs/tags/v6*'
  ```

  An annotated tag lists two lines; use the one ending in `^{}`, which is the commit.

## Reading CI results

On Gitea, with the `tea` CLI logged in to your Gitea and `<repo>` as `owner/name`:

```sh
tea api '/repos/<repo>/actions/runs?limit=5' | jq -r '.workflow_runs[] | "\(.id) \(.path) \(.status) \(.conclusion) \(.head_sha[0:7])"'
tea api /repos/<repo>/actions/runs/<run>/jobs | jq -r '.jobs[] | .id, (.steps[] | "  \(.name): \(.conclusion)")'
tea api /repos/<repo>/actions/jobs/<job>/logs > job.log
```

On GitHub, with the `gh` CLI:

```sh
gh run list --limit 5
gh run view <run> --log-failed
```

When the govulncheck step fails, its log names each advisory and the version that fixes it. For the standard library, move the Go pin in `mise.toml`, `go.mod` and the `Dockerfile` together; for a module, `go get <module>@<fixed version>` and `go mod tidy`. Decision 42.

## Publish to GitHub

Pushing to Gitea publishes nothing. To copy `master` to GitHub:

1. Check that nothing private is in the commits GitHub doesn't have yet: all of them go, messages included.
2. On Gitea: Actions tab, **Mirror**, **Run workflow**. It pushes `master` whatever branch is selected.
3. Check GitHub's CI, which runs on what arrived.

## Release

The two places number their releases on their own: Gitea's tags never reach GitHub, and GitHub's start at v1.0.0.

1. For a GitHub release, publish to GitHub first (above): it releases GitHub's `master`, not Gitea's.
2. Check that CI is green for the commit on `master`. A commit that only changed docs has no CI run of its own; the last code commit's run counts.
3. Actions tab, **Release**, **Run workflow**, enter the version (`v1.2.3`, one higher than that place's last tag).
4. Check the result: the release page lists the image, and `docker pull` of it works.

What a Gitea release relies on: the variables and secret in "Gitea: one-time setup", with `REGISTRY_USER`'s team allowed to write the organization's packages. A GitHub release relies only on the workflow's `packages: write` permission.

## When a release fails

| Log line | Cause | Fix |
|---|---|---|
| Gitea: `401 Unauthorized: reqPackageAccess` on a blob upload, after `Login Succeeded` | The account that logged in may not write the image owner's packages. Either the token belongs to another account than `REGISTRY_USER`, the token lacks `write:package`, or that account's team lacks Packages: Write. | In Gitea, open the token list in `REGISTRY_USER`'s Settings, Applications: the token must be there, with package Read and Write. Then check the team's permissions in the organization. |
| Gitea: `Set the IMAGE_OWNER and REGISTRY_USER variables...` | A setting from "Gitea: one-time setup" is missing. | Add it in the repository's Settings, Actions. |
| `network is unreachable` pulling from `gcr.io` | The runner's IPv6 route (see CI runner). | Use a Docker Hub base image. |
| `Tag vX.Y.Z already exists` | The version was released before. | Release the next version. |
| `Job cancelled` / `context canceled` in the middle of a step | Someone cancelled the run, or the runner restarted. | Run it again. |
| Gitea: 403 or 404 from `/releases` in the last step | The workflow token may not create releases here. | Give `REGISTRY_USER` Write access to the repository, add the `write:repository` scope to its token, and use `RELEASE_TOKEN` in that step. |
| Gitea mirror: `rejected` or `non-fast-forward` | `master` on GitHub has commits Gitea doesn't. | Bring them into Gitea (or drop them on GitHub), then push again. Never force-push over GitHub's `master`. |
| Gitea mirror: `refusing to allow ... to create or update workflow` | The GitHub token lacks Workflows write. | Give `MIRROR_TOKEN` Workflows read and write. |

A failure after the image push leaves the image in the registry with no tag or release. Running the release again with the same version pushes the image again and finishes the job.
