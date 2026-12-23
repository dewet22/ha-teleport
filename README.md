# Teleport for Home Assistant

<img src="teleport/icon.png" alt="Teleport app icon" width="72" align="right">

Access your Home Assistant dashboard or an existing SSH server from anywhere through your Teleport cluster. The app runs [Teleport Application Service](https://goteleport.com/docs/enroll-resources/application-access/) on Home Assistant OS and connects outbound, so no router port forwarding is required.

[![Latest release](https://img.shields.io/github/v/release/dewet22/ha-teleport?sort=date)](https://github.com/dewet22/ha-teleport/releases/latest)
[![Test](https://github.com/dewet22/ha-teleport/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/dewet22/ha-teleport/actions/workflows/test.yml)

## Get started

You’ll need Home Assistant OS on amd64 or aarch64, a reachable Teleport Proxy with Application Access enabled, and permission to issue an App join token. For SSH access, set up Advanced SSH or another SSH server with key authentication first. [Version compatibility](#versions)

1. Add this repository to Home Assistant, then install **Teleport** from the app store.

   [![Add repository to Home Assistant](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdewet22%2Fha-teleport)

   You can also add `https://github.com/dewet22/ha-teleport` in **Settings → Apps → App store → Repositories**.

2. Create a short-lived token with `tctl tokens add --type=app --ttl=10m`. Configure the app with your proxy address and token. This example starts with SSH.

   ```yaml
   proxy_server: teleport.example.org:443
   name: ha-uk
   host: homeassistant
   web_enabled: false
   http_port: 8123
   ssh_port: 22
   join_token: REPLACE_WITH_SHORT_LIVED_TOKEN
   ```

3. Start the app and confirm `ha-uk-ssh` appears in `tsh apps ls`. Run `tsh proxy app ha-uk-ssh`, then connect with your normal SSH client using the local port it prints. Check the server’s host key using a trusted fingerprint. [SSH access and permissions](teleport/DOCS.md#authorise-and-connect)

For the **Home Assistant dashboard**, configure trusted proxies before enabling web access, then open the app in Teleport. For dashboard-only access, leave `ssh_port` unset. [Web setup](teleport/DOCS.md#optional-web-access)

## Day-to-day operation

- **Diagnostics** — Add readiness, restart count and Teleport version to your HA dashboard using the built-in REST integration. [REST configuration](teleport/DOCS.md#rest-diagnostics-in-home-assistant)
- **Backups** — Home Assistant briefly stops Teleport while backing up its state. Active SSH sessions disconnect. [Backup behaviour](teleport/DOCS.md#backups)
- **Recovery** — SSH access through this app does not depend on Home Assistant Core, so it can keep working while Core is down, as long as this app, Supervisor and your SSH server are running. The guide covers troubleshooting and changing the proxy. [Recovery guide](teleport/DOCS.md#recovery)

<details>
<summary>Install as a local app</summary>

Copy the entire `teleport` directory to `/addons/teleport` on HAOS. Remove the `image` line from its local `config.yaml` to build from source, then reload the app store and install **Teleport** from Local apps. Choose one installation method and keep it. Switching repositories changes the Supervisor app identity.

</details>

## Versions

The first three numbers match the embedded Teleport release exactly. The fourth counts app revisions, starting at zero.

| App | Agent | Reason |
| --- | --- | --- |
| 19.0.3.0 | 19.0.3 | Initial package |
| 19.0.3.1 | 19.0.3 | REST diagnostics |
| 19.0.3.2 | 19.0.3 | Cold backups |
| 19.1.0.0 | 19.1.0 | Teleport 19.1 upgrade |
| 19.1.0.1 | 19.1.0 | Prebuilt images for Home Assistant |
| 19.1.0.2 | 19.1.0 | Correctable proxy address before enrolment |

[Teleport upgrade order](https://goteleport.com/docs/upgrading/overview/) is Auth, then Proxy, then agents. Keep this app's agent at or below your oldest serving Proxy. A Proxy supports agents one major behind. For example, 19.x can serve 18.x, but 18.x cannot serve 19.x. Upgrade one major at a time. Version compatibility does not extend upstream security support.

**Staying on an older version** — leave automatic updates off and decline incompatible updates. For a fresh local installation, copy the folder from the exact published tag you need, for example `v19.0.3.1`. Keep your own copy for rollback. Supervisor's normal repository listing only offers the current build. Do not downgrade a live state directory without a matching backup. This project starts at 19.0.3.0 and supplies no earlier agents.

## Contributing translations

Copy [the English field labels and help text](teleport/translations/en.yaml) to `teleport/translations/<language>.yaml` using the Home Assistant language code, for example `fr.yaml`. Translate only the values of `name` and `description`. Keep the option keys, example hostnames, ports and the literal `-ssh` suffix unchanged. Check the configuration form with that language selected in your Home Assistant profile.

## Maintenance

Run `cd teleport && go test ./... && go vet ./...`. From the repository root build with `docker build -t ha-teleport:local teleport`. Run `tests/smoke.sh` with Docker, OpenSSL 3, jq and GNU timeout. It creates an isolated test cluster, checks both registered apps and watchdog availability and restarts the agent first with an invalid saved token and then without one. The launcher uses the Go standard library. The runtime inherits the official distroless image. Both bases are pinned by digest.

Renovate tracks the build toolchain and groups the Teleport image and manifest update within the current major version (19.x). Review minor and patch PRs and check cluster compatibility before deploying them. For a new major, change the allowed range, image tag and digest, manifest version and changelog together. Use a release branch with its own range if an older line needs ongoing maintenance. For a rebuild without a Teleport version change, increment only the final component manually, including digest-only rebuilds. Tag each release with the full app version prefixed by `v`. A merged dependency change alone does not publish an HA update.

### Scheduled Renovate

The [Renovate workflow](.github/workflows/renovate.yml) checks this repository on Mondays at 06:37 UTC. It opens pull requests for review, and the existing Test workflow runs on them.

For a new installation, register a private GitHub App and install it only on the repository it should manage. Use the repository permissions in [Renovate’s GitHub App guide](https://docs.renovatebot.com/modules/platform/github/#running-as-a-github-app). The app needs write access to contents, pull requests and issues, and to workflows for updates to GitHub Actions. Turn off webhooks for this scheduled setup.

In **Settings → Secrets and variables → Actions**, enter the GitHub App’s **Client ID** as the variable `RENOVATE_APP_CLIENT_ID` and its generated PEM as the secret `RENOVATE_APP_PRIVATE_KEY`. The workflow mints a short-lived token scoped to the current repository on each run.

In **Actions → Renovate → Run workflow**, leave **Dry run** selected the first time to verify authentication and preview updates. Clear it to open pull requests immediately, or wait for the next scheduled run.

### Publishing app images

With the app manifest’s `image` setting enabled, Home Assistant pulls the prebuilt AMD64 or ARM64 image from `ghcr.io/dewet22/ha-teleport`, using the full app version as the tag. The [Publish app image workflow](.github/workflows/publish.yml) builds and smoke-tests each architecture on a native runner before publishing the version tag. A published version tag stays tied to its source commit.

For a new version, push a candidate branch and run **Actions → Publish app image → Run workflow** on that branch. Verify the version is available to anonymous pulls before fast-forwarding the app store’s default branch to that same commit. A manifest update pushed directly to `main` also starts a build, so the version may appear in Home Assistant before its image is ready. The first GHCR package starts private. Set its visibility to **Public** in the package settings before enabling registry pulls in the app manifest. Tag the exact tested commit to publish the GitHub release. The image workflow also runs on version tags.

The packaged Teleport binary is distributed under the [Teleport Community Edition licence](teleport/licenses/Teleport-Community.txt). The image includes a copy of these terms at `/usr/share/doc/teleport/LICENSE`. [Upstream source and licensing](https://github.com/gravitational/teleport#license)
