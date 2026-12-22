# Teleport Application Access

## Before starting

Use a Teleport cluster with Application Access, working application DNS and TLS, and a multiplexed Proxy reachable from the app. Keep the agent version at or below your Proxy version. The first three fields of the app version identify the agent. Leave automatic updates off until you can coordinate them with cluster maintenance.

For SSH, install and configure Advanced SSH separately. Confirm public key login, the listening port, the server host key and HA CLI permissions locally. Restrict its listener at the network boundary, including IPv6. No WAN port forward is required. Keep protection mode enabled on the Teleport app.

## Configure

Start with SSH alone. Replace the example proxy and site name and supply a short-lived token issued for the App role in the target cluster.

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
| proxy_server | Lower-case DNS name and port. Use the same address on every start. The launcher records it on the first attempt |
| name | Unique lower-case DNS label of up to 59 characters. Also the site label |
| host | Single local DNS label or private IPv4 address shared by both targets |
| web_enabled | Expose Core over local HTTP after reviewing proxy trust |
| http_port | Plain HTTP port on the trusted local network, normally 8123 |
| ssh_port | Omit to disable TCP access. Enable at least one route |
| join_token | Masked bootstrap token for first enrolment. Clearing it afterwards is optional |

1. Create a token with `tctl tokens add --type=app --ttl=10m` on an authorised administration machine. Keep it out of tickets, logs and backups.
2. Save the options and start the app. Check the logs, then verify registration with `tsh apps ls` as an authorised user.
3. The agent now uses its saved identity. You can leave the token in the form. No restart is required. The App token created above can enrol multiple agents before expiry. Let it expire or revoke it in Teleport to prevent reuse. Clearing the field only removes the saved option. Supervisor stores masked values on disk and backups may include them.
4. Enable Start on boot and Watchdog. The launcher drops to UID 65532 and keeps identity under `/data/teleport`. Protect encrypted backups like credentials. Never run two copies of the same identity.

## Authorise and connect

Grant access using both app labels. For the example, use `site=ha-uk` and `service=ssh` for operators, and `site=ha-uk` and `service=web` for web users. Audit other roles for wildcard access. Test with an account that must be denied SSH.

After logging into Teleport, run `tsh proxy app ha-uk-ssh`. In another terminal, substitute the printed local port and your SSH username.

```sh
ssh -o HostKeyAlias=ha-uk -p PORT USER@127.0.0.1
```

Check the host key against the trusted local fingerprint. TCP forwarding retains SSH authentication. Teleport cannot record the encrypted terminal session as a native SSH session.

## Optional web access

Teleport supplies forwarded headers. Review [Core reverse proxy configuration](https://www.home-assistant.io/integrations/http/#reverse-proxies) before enabling the route. Enable forwarded header processing and trust only verified immediate proxy sources. Supervisor can change the app address. Trusting its subnet allows every app there to spoof client IPs, affecting logs, bans and IP-based access. Avoid IP-based authentication. If that boundary is unacceptable, keep the web route off. Never copy a guessed subnet.

Enable web_enabled and open the site in Teleport. Keep HA authentication enabled. Test login, dashboard updates over WebSockets and logout after container recreation. Direct HTTPS upstreams and Companion App login are outside the tested scope.

## REST diagnostics in Home Assistant

Add this example to `configuration.yaml` under the existing `rest:` key, or create that key if needed. Replace `REPOSITORY_ID-teleport` with the app's internal hostname. Find its ID with `ha addons list` and replace underscores with hyphens. For a local installation the hostname is `local-teleport`.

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

[Check the configuration](https://www.home-assistant.io/docs/configuration/) and restart Core when convenient to load the entities. The app serves this endpoint over the Supervisor network with no published port or Home Assistant API token. A single REST request updates all three entities.

Readiness reports Teleport's own agent check. It can lag a connection failure and does not check whether a remote client can load the HA frontend or open an SSH session. Restarts count replacement processes launched since the app container started. If the launcher is down, polling fails and the REST entities become unavailable. Keep end-to-end remote access monitoring separate from these diagnostics.

## Backups

Home Assistant stops the app before archiving its state and starts it again afterwards if it was running. This keeps the saved identity and local database consistent. Teleport web and SSH access are interrupted during the app backup, and active SSH sessions disconnect. Use a separate route for maintenance that needs to stay connected during the backup.

Protect backups as credentials. Test restoration with local or independent access available, and keep only one agent running with the restored identity.

## Recovery

The internal watchdog on port 8099 checks launcher availability during retries. It does not verify the tunnel. Check registered app servers from the cluster every five minutes and alert on two missing samples or failed checks. Check end-to-end access separately. Network failures retry with a capped delay. For persistent failures check time, DNS, TLS, version skew and enrolment.

Maintain an independent route such as WireGuard to the SSH server. Allow only the recovery client and an explicitly authorised monitoring host to the SSH port. Alert on stale handshakes, missing metrics and a failed pinned host-key probe. Send a heartbeat outside the cluster. Log in over WireGuard from the actual recovery client monthly and before and after maintenance. Test with Core stopped, and test loss of Teleport. Both SSH routes depend on the same SSH app. A failed host can require local help.

If a proxy change or expired identity requires a clean join, first verify independent access and back up the app securely. Retire the old identity. With explicit authorisation uninstall the app including its data, reinstall the matching version, and enrol with a fresh token. This destroys local state. Rehearse recovery on a spare installation with Core unavailable before depending on it remotely. Do not expect Advanced SSH to have direct access to private app data.
