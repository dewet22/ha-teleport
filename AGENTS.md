# ha-teleport

A Home Assistant OS app (Supervisor add-on) that runs the Teleport Application
Service, publishing the Home Assistant dashboard and an existing SSH server through
a Teleport cluster. Read [`README.md`](README.md) for user-facing behaviour and the
maintenance runbook; this file holds the guardrails for anyone changing the repo.

## Layout

- `teleport/` — the app itself: the directory Supervisor installs.
  - `config.yaml` — app manifest: version, GHCR image, options schema, watchdog.
  - `*.go` — the launcher (`/launcher` entrypoint). Standard library only: it renders
    Teleport's config from the app options, supervises the agent and serves the
    internal status endpoint on port 8099.
  - `Dockerfile` — Go build stage, then the official `teleport-distroless` image.
    Both bases are pinned by digest.
  - `CHANGELOG.md`, `DOCS.md`, `translations/en.yaml` — shown to users in Home
    Assistant.
- `tests/smoke.sh` — builds a throwaway Teleport cluster in Docker and checks
  enrolment, both app registrations, the watchdog and restart behaviour.
- `repository.yaml` — the add-on repository metadata Home Assistant reads.

## A merge to `main` is a release

`main` is the app store's default branch. Changing the version in
`teleport/config.yaml` on `main` starts the image publish workflow, and Home
Assistant offers the new version to users as soon as it sees the manifest, which can
be before the image exists. Follow the release order in the README instead
(candidate branch, publish workflow on that branch, check anonymous pulls, then
fast-forward `main` and tag). Pushing to `main`, pushing tags and running the
publish workflow all need explicit approval.

## Versions

`teleport/config.yaml` carries a four-component version: the first three match the
bundled Teleport release, and the fourth counts app revisions from zero.

- A Teleport update changes the `Dockerfile` image tag and digest and the manifest
  version together. Renovate groups those within the allowed major (`19.x` in
  `renovate.json`).
- Any rebuild without a Teleport change, including a digest-only rebuild, bumps
  only the fourth component.
- Each release adds a `teleport/CHANGELOG.md` section (hand-written, plain English,
  newest first) and a row in the README's Versions table.
- Tags are the full app version prefixed with `v`, for example `v19.1.0.1`.
- A new Teleport major needs a deliberate change to the Renovate range, image,
  manifest and changelog together. Keep the agent at or below the oldest serving
  Proxy.

## Checks

Run these before every commit:

```sh
cd teleport && gofmt -l . && go test ./... && go vet ./...
docker build -t ha-teleport:local teleport   # from the repository root
tests/smoke.sh                               # needs Docker, OpenSSL 3, jq, GNU timeout
prek run --all-files
```

CI runs the Go checks inside the build image named on the first line of the
`Dockerfile`, then the build and smoke test on both amd64 and arm64.

## Conventions

- Conventional commits (`feat:`, `fix:`, `ci:`, `test:`, `docs:`, `chore:`).
- The launcher stays dependency-free. Adding a Go module dependency needs a reason.
- User-facing text (`DOCS.md`, `CHANGELOG.md`, translations, README) uses plain
  British English. When you edit an option in `config.yaml`, update the English
  translation and `DOCS.md` in the same commit.
- This is a public repository. Never commit join tokens, cluster addresses other
  than the `example.org` placeholders, or machine-local paths. Agent wiring that
  holds local paths stays in ignored files (`.claude/settings.local.json`,
  `.codex/`).

## Related repositories

- `ha-energy-conductor` (GitHub) — a Home Assistant custom integration.
- `hass` (private GitLab) — the live instance's configuration.

They share the `home-assistant-ecosystem` memory scope. Cross-repo coordination
between the maintainer's agents goes over the herdmind bus; this repo's sessions
answer `role:ha-teleport`.
