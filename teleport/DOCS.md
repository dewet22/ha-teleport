# Teleport Application Access

This app runs the Teleport Application Service on Home Assistant OS. It connects out to your Teleport cluster and publishes the Home Assistant dashboard, an existing SSH server, or both, as Teleport applications. No router port forwarding is needed.

## Before starting

You need a Teleport cluster with Application Access enabled, working application DNS and TLS, and a Proxy that this app can reach. The app's agent must not be newer than your Proxy: the first three numbers of the app version are the bundled Teleport version. Leave automatic updates off so that you can upgrade the cluster first.

For SSH access, install and configure an SSH server such as Advanced SSH first. Check locally that key-based login works, and note its port and host key fingerprint. The SSH server does not need to be exposed outside your network.

## Configure

Start with SSH alone. Replace the example proxy and name, and supply a short-lived join token for the App role in your cluster.

```yaml
proxy_server: teleport.example.org:443
name: ha-uk
host: homeassistant
web_enabled: false
http_port: 8123
ssh_port: 22
join_token: REPLACE_WITH_SHORT_LIVED_TOKEN
```

| Option | Meaning |
| --- | --- |
| proxy_server | Your Teleport Proxy's DNS name and port, in lower case. The app keeps this address once it has joined the cluster. Until then you can correct it here; afterwards, changing it means re-enrolling (see [Recovery](#recovery)). |
| name | A unique lower-case name of up to 59 characters. It becomes the web app's name and the `site` label; the SSH app adds `-ssh`. |
| host | The local hostname or private IPv4 address of Home Assistant. Both routes use it. |
| web_enabled | Publish the Home Assistant frontend. Read [Optional web access](#optional-web-access) first. |
| http_port | Home Assistant's local HTTP port, normally 8123. |
| ssh_port | The SSH server's port. Leave it empty to turn SSH access off. At least one of web or SSH must be on. |
| join_token | A short-lived token, used only for the first enrolment. The field is masked. |

1. Create a token with `tctl tokens add --type=app --ttl=10m`. Treat it like a password until it expires.
2. Save the options and start the app. Check the log, then confirm the app appears in `tsh apps ls`.
3. From now on the agent uses its saved identity, so the token is no longer needed. You can clear the field, but the token itself stays valid until it expires or you revoke it in Teleport. Supervisor keeps saved options on disk and in backups.
4. Turn on Start on boot and Watchdog, and leave Protection mode on.

The agent's identity is stored in the app's data folder. Run only one copy of it at a time.

## Authorise and connect

Each app carries two labels: `site` (the name you chose) and `service` (`web` or `ssh`). Use them in Teleport roles to grant web and SSH access separately. For the example, give operators `site=ha-uk` and `service=ssh`, and dashboard users `site=ha-uk` and `service=web`. Check that no existing role grants access through wildcards, and test with an account that should be refused SSH.

To connect over SSH, log in to Teleport and run `tsh proxy app ha-uk-ssh`. In another terminal, use the local port it prints and your SSH username:

```sh
ssh -o HostKeyAlias=ha-uk -p PORT USER@127.0.0.1
```

Check the host key against the fingerprint you noted earlier. Teleport carries the connection, and your SSH server still handles authentication. Because the session is encrypted end to end, Teleport cannot record it as a native SSH session.

## Optional web access

Teleport sends forwarded headers to Home Assistant, so Home Assistant has to be told to trust them. Read the [reverse proxy settings](https://www.home-assistant.io/integrations/http/#reverse-proxies) for the HTTP integration, turn on `use_x_forwarded_for`, and list only the address this app connects from in `trusted_proxies`. Be aware that Supervisor can change that address, and that trusting a whole subnet lets every app in it claim any client IP, which affects logs, IP bans and IP-based access. If that matters to you, leave the web route off.

Then turn on `web_enabled` and open the app from Teleport. Keep Home Assistant's own login enabled. The app always connects to Home Assistant over plain HTTP on your local network; Teleport secures the connection from there to the user. Login, live dashboard updates and logout have been tested. Companion App login has not.

## REST diagnostics in Home Assistant

The app serves a small status endpoint on the Supervisor network. To show it in Home Assistant, add this under the `rest:` key in `configuration.yaml`, creating the key if needed. Replace `REPOSITORY_ID-teleport` with the app's hostname: find its ID with `ha addons list` and replace underscores with hyphens. For a local installation the hostname is `local-teleport`.

```yaml
rest:
  - resource: http://REPOSITORY_ID-teleport:8099/status
    scan_interval: 30
    timeout: 5
    binary_sensor:
      - name: Teleport agent ready
        unique_id: ha_teleport_agent_ready
        value_template: "{{ value_json.ready }}"
    sensor:
      - name: Teleport agent restarts
        unique_id: ha_teleport_agent_restarts
        value_template: "{{ value_json.restarts }}"
      - name: Teleport agent version
        unique_id: ha_teleport_agent_version
        value_template: "{{ value_json.version }}"
```

[Check the configuration](https://www.home-assistant.io/docs/configuration/) and restart Home Assistant to load the entities. No published port or API token is needed.

- **Ready** is Teleport's own readiness check. It can lag behind a lost connection, and it does not prove that a remote user can open the dashboard or an SSH session.
- **Restarts** counts how often the launcher has restarted Teleport since the app started.
- **Version** is the bundled Teleport version.

If the app itself is stopped, the entities become unavailable.

## Backups

Home Assistant stops the app while it backs up the app's data, then starts it again. This keeps the saved identity consistent. Web and SSH access through Teleport pause during that time, and open SSH sessions disconnect.

Backups contain the agent's identity and may contain the join token, so protect them accordingly. After restoring a backup, make sure only one copy of the app is running with that identity.

## Recovery

The app's watchdog only checks that the launcher is running; it does not check the connection to Teleport. If Teleport is unreachable, the launcher keeps retrying with an increasing delay. For persistent failures, check the log for clock, DNS, TLS, version or enrolment errors.

If you rely on Teleport for remote access to this Home Assistant, it is worth having another way in for when Teleport or this app is down. How you do that is up to you.

### Changing the proxy or re-enrolling

The app refuses to start if `proxy_server` differs from the address it enrolled with, and the log names both. Restoring the original address is enough to start it again. To move to a different proxy, or to replace an expired identity:

1. Make sure you can reach the machine another way, and take a backup.
2. Remove the old agent from Teleport.
3. Uninstall the app including its data, reinstall it, and enrol with a new token.

Uninstalling deletes the app's saved identity. Versions up to 19.1.0.1 recorded the proxy before enrolment, so an install that first started with a mistyped address on one of those versions also needs these steps.
