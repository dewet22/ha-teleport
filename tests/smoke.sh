#!/bin/sh
# Run from the repository root with a local app image and OpenSSL 3.
set -eu
image=${1:-ha-teleport:local}
read -r _ tools _ < teleport/Dockerfile
agent_version=$(sed -n 's/^FROM .*teleport-distroless:\([^@]*\)@.*/\1/p' teleport/Dockerfile)
lab="ha-teleport-test-$$"
dir=$(mktemp -d)
echo "Temporary lab at $dir"
cleanup() {
  result=$?
  if [ "$result" != 0 ]; then
    docker logs --tail 20 "$lab-agent" 2>&1 || true
    docker logs --tail 10 "$lab-proxy" 2>&1 || true
  fi
  docker stop -t 10 "$lab-agent" "$lab-proxy" >/dev/null 2>&1 || true
  docker rm "$lab-agent" "$lab-proxy" >/dev/null 2>&1 || true
  docker network rm "$lab" >/dev/null
}
docker network create --internal "$lab" >/dev/null
trap cleanup EXIT
mkdir "$dir/data"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=proxy.test' \
  -addext 'subjectAltName=DNS:proxy.test,DNS:*.proxy.test' \
  -keyout "$dir/key" -out "$dir/cert" 2>/dev/null
chmod 644 "$dir/cert"
cat > "$dir/proxy.yaml" <<'PROXY'
version: v3
teleport:
  nodename: lab
  data_dir: /var/lib/teleport
auth_service:
  enabled: yes
  cluster_name: proxy.test
  proxy_listener_mode: multiplex
  tokens:
    - "app:abc123456789abc123456789abc12345"
proxy_service:
  enabled: yes
  web_listen_addr: 0.0.0.0:443
  public_addr: proxy.test:443
  https_keypairs:
    - key_file: /lab/key
      cert_file: /lab/cert
ssh_service:
  enabled: no
PROXY

docker run -d --name "$lab-proxy" --network "$lab" --network-alias proxy.test \
  -v "$dir:/lab:ro" --entrypoint /usr/local/bin/teleport "$image" start -c /lab/proxy.yaml >/dev/null
read_pin() {
  docker run --rm -v "$dir/data:/data:ro" "$tools" cat /data/teleport/ha-proxy 2>/dev/null
}
# A mistyped proxy_server must not be pinned, so the owner can correct it.
cat > "$dir/data/options.json" <<'OPTIONS'
{"proxy_server":"typo.test:443","name":"ha-test","host":"homeassistant","http_port":8123,"web_enabled":true,"ssh_port":22,"join_token":"abc123456789abc123456789abc12345"}
OPTIONS
docker run -d --name "$lab-agent" --network "$lab" \
  -v "$dir/data:/data" -v "$dir/cert:/etc/ssl/certs/ca-certificates.crt:ro" "$image" >/dev/null
sleep 5
docker stop "$lab-agent" >/dev/null
docker rm "$lab-agent" >/dev/null
if read_pin >/dev/null; then
  echo "proxy_server pinned before enrolment" >&2
  exit 1
fi
# Versions up to 19.1.0.1 pinned the first attempt; such a stale pin must not block the correction.
docker run --rm -v "$dir/data:/data" "$tools" \
  sh -c 'printf typo.test:443 > /data/teleport/ha-proxy && chown 65532:65532 /data/teleport/ha-proxy'
cat > "$dir/data/options.json" <<'OPTIONS'
{"proxy_server":"proxy.test:443","name":"ha-test","host":"homeassistant","http_port":8123,"web_enabled":true,"ssh_port":22,"join_token":"abc123456789abc123456789abc12345"}
OPTIONS
# The local startup log can precede both app heartbeats reaching Auth.
wait_for_apps() {
  for attempt in 1 2 3 4 5 6 7 8 9 10; do
    timeout 5 docker exec "$lab-proxy" /usr/local/bin/tctl --config=/lab/proxy.yaml get app_server --format=json > "$dir/apps.json"
    if jq -e 'map(.spec.app.spec.uri) | sort == ["http://homeassistant:8123", "tcp://homeassistant:22"]' "$dir/apps.json" >/dev/null; then
      return 0
    fi
    if [ "$attempt" != 10 ]; then sleep 1; fi
  done
  echo "Expected both Home Assistant and SSH registrations. Last app_server response:" >&2
  cat "$dir/apps.json" >&2
  return 1
}
start_agent() {
  docker run -d --name "$lab-agent" --network "$lab" \
    -v "$dir/data:/data" -v "$dir/cert:/etc/ssl/certs/ca-certificates.crt:ro" "$image" >/dev/null
  timeout 60 docker logs -f "$lab-agent" 2>&1 | grep -m1 'All applications successfully started' >/dev/null
  docker run --rm --network "$lab" "$tools" wget -q -T 5 -O - "http://$lab-agent:8099/health"
  wait_for_apps
  docker run --rm --network "$lab" "$tools" wget -q -T 5 -O - "http://$lab-agent:8099/status" > "$dir/status.json"
  jq -e --arg version "$agent_version" '.ready == true and .version == $version and .restarts == 0' "$dir/status.json"
  if docker logs "$lab-agent" 2>&1 | grep -Eq 'abc123456789abc123456789abc12345|invalid-retained-token'; then
    echo "token in log" >&2
    exit 1
  fi
}
start_agent
for attempt in 1 2 3 4 5 6 7 8 9 10; do
  if [ "$(read_pin)" = proxy.test:443 ]; then break; fi
  if [ "$attempt" = 10 ]; then echo "proxy_server not pinned after enrolment" >&2; exit 1; fi
  sleep 1
done
docker stop "$lab-agent" >/dev/null
docker rm "$lab-agent" >/dev/null
# An unusable token must not prevent a restart with an enrolled identity.
sed 's/abc123456789abc123456789abc12345/invalid-retained-token/' "$dir/data/options.json" > "$dir/restart.json"
cat "$dir/restart.json" > "$dir/data/options.json"
start_agent
docker stop "$lab-agent" >/dev/null
docker rm "$lab-agent" >/dev/null
cat > "$dir/data/options.json" <<'OPTIONS'
{"proxy_server":"proxy.test:443","name":"ha-test","host":"homeassistant","http_port":8123,"web_enabled":true,"ssh_port":22}
OPTIONS
start_agent
echo "Proxy correction before enrolment, registration and restarts with an invalid token and no token passed"
