# ha-teleport

A Home Assistant OS app that runs [Teleport Application Service](https://goteleport.com/docs/enroll-resources/application-access/) under Supervisor. Publish the frontend, an existing SSH server, or both through an outbound Teleport connection. No port forwarding on the home router is required.

The app starts in the services phase. An SSH session can reach Advanced SSH while Core is down, provided Supervisor, networking and the SSH server are healthy. A separate recovery path still matters.

## Installation

This repository builds locally on amd64 and aarch64. Copy the entire `teleport` directory to `/addons/teleport` on HAOS, reload the app store, then install **Teleport** from Local apps. For a published repository, add its Git URL under **Settings → Apps → App store → Repositories** instead. Choose one installation method and keep it. Switching repositories changes the Supervisor app identity.

Read the [configuration and recovery guide](teleport/DOCS.md) before starting. The web route is off by default. This is an initial build for testing with a recovery path available.

## Versions

The first three numbers match the embedded Teleport release exactly. The fourth counts app revisions, starting at zero.

| App | Agent | Reason |
| --- | --- | --- |
| 19.0.3.0 | 19.0.3 | Initial package |
| 19.0.3.1 | 19.0.3 | Example packaging fix |
| 19.0.4.0 | 19.0.4 | Example upstream patch |

[Teleport upgrade order](https://goteleport.com/docs/upgrading/overview/) is Auth, then Proxy, then agents. Keep this app's agent at or below your oldest serving Proxy. A Proxy supports agents one major behind. For example, 19.x can serve 18.x, but 18.x cannot serve 19.x. Upgrade one major at a time. Version compatibility does not extend upstream security support.

**Staying on an older version** — leave automatic updates off and decline incompatible updates. For a fresh local installation, copy the folder from the exact published tag you need, for example `v19.0.3.0` once available. Keep your own copy for rollback. Supervisor's normal repository listing only offers the current build. Do not downgrade a live state directory without a matching backup. This project starts at 19.0.3.0 and supplies no earlier agents.

## Contributing translations

Copy [the English field labels and help text](teleport/translations/en.yaml) to `teleport/translations/<language>.yaml` using the Home Assistant language code, for example `fr.yaml`. Translate only the values of `name` and `description`. Keep the option keys, example hostnames, ports and the literal `-ssh` suffix unchanged. Check the configuration form with that language selected in your Home Assistant profile.

## Maintenance

Run `cd teleport && go test ./... && go vet ./...`. From the repository root build with `docker build -t ha-teleport:local teleport`. Run `tests/smoke.sh` with Docker, OpenSSL 3, jq and GNU timeout. It creates an isolated test cluster, checks both registered apps and watchdog availability and restarts the agent first with an invalid saved token and then without one. The launcher uses the Go standard library. The runtime inherits the official distroless image. Both bases are pinned by digest.

Renovate tracks the build toolchain and groups the Teleport image and manifest update within 19.0.x. Review every change. When moving to a new minor or major, preserve the old line on a maintenance branch such as `release/19.0`, then change the allowed range, image tag and digest, manifest version and changelog together. Configure Renovate's base branches explicitly when maintaining multiple lines. For a rebuild without a Teleport version change, increment only the final component manually, including digest-only rebuilds. Tag each release with the full app version prefixed by `v`. A merged dependency change alone does not publish an HA update.
