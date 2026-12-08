#!/usr/bin/env bash
# Load test of the HA stack (compose.ha.yml with compose.load.yml): the
# profile of several tenants (invocheck-server loadtest -profile tenants:
# a noisy tenant, three quiet ones, a burst, sync checks, polled and
# callback jobs) through the balancer on both gateways, then how long
# each gateway takes to apply a changed limit of a tenant (its cache of
# the limits). It needs Go on the host and the image built (deploy/ha/run.sh
# builds it). Results go to stdout.
#
#   deploy/ha/load.sh
#   HA_CLIENTS=16 HA_DURATION=60s HA_WORKERS=4 deploy/ha/load.sh
#
# Environment: HA_PORT (8090), HA_GW1_PORT (8091), HA_GW2_PORT (8092),
# HA_CB_PORT (the callback receiver on the host, 8099), HA_CLIENTS (8),
# HA_DURATION (30s), HA_WORKERS (checks at once per gateway, 2),
# HA_INVOICES (the mix, globs), HA_LARGE (lines of the large invoice,
# 2000), HA_LOAD_FLAGS (more flags of the load test, e.g. "-async 0
# -callback 0" for a noisy tenant of sync checks), HA_SKIP_DRIFT=1 (no
# drift rounds), HA_KEEP=1 (leave the stack running).
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
export HA_PORT=${HA_PORT:-8090} HA_GW1_PORT=${HA_GW1_PORT:-8091} HA_GW2_PORT=${HA_GW2_PORT:-8092}
cbport=${HA_CB_PORT:-8099}
base=http://localhost:$HA_PORT
compose=(docker compose -p invocheck-ha -f "$root/deploy/ha/compose.ha.yml" -f "$root/deploy/ha/compose.load.yml")
tenants=(noisy quiet-1 quiet-2 quiet-3 drift)

down() {
	if [ "${HA_KEEP:-}" = 1 ]; then
		echo "load: stack left running; remove it with: ${compose[*]} down -v" >&2
		return
	fi
	"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
}
"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
trap down EXIT
"${compose[@]}" up -d
for i in $(seq 1 90); do
	if curl -fsS "$base/readyz" >/dev/null 2>&1 && curl -fsS "http://localhost:$HA_GW1_PORT/readyz" >/dev/null 2>&1 &&
		curl -fsS "http://localhost:$HA_GW2_PORT/readyz" >/dev/null 2>&1; then break; fi
	[ "$i" = 90 ] && { echo "load: the stack is not ready" >&2; exit 1; }
	sleep 1
done

keys=""
for t in "${tenants[@]}"; do
	"${compose[@]}" exec -T gw1 /invocheck-server tenant create "$t" >/dev/null
	k=$("${compose[@]}" exec -T gw1 /invocheck-server apikey create "$t" 2>/dev/null | grep -o 'ick_[A-Za-z0-9_-]*' | head -1)
	"${compose[@]}" exec -T gw1 /invocheck-server tenant set-callback-secret "$t" >/dev/null 2>&1
	keys="$keys${keys:+,}$t=$k"
	[ "$t" = drift ] && drift_key=$k
done

ics=$(mktemp -d)/ics
(cd "$root/server" && go build -o "$ics" ./cmd/invocheck-server)
echo "load: ${HA_CLIENTS:-8} noisy clients, ${HA_DURATION:-30s}, ${HA_WORKERS:-2} workers per gateway"
(cd "$root" && "$ics" loadtest -profile tenants -url "$base/{tenant}/api/v1" -keys "$keys" \
	-c "${HA_CLIENTS:-8}" -d "${HA_DURATION:-30s}" ${HA_LOAD_FLAGS:-} -large "${HA_LARGE:-2000}" -lang en \
	-invoices "${HA_INVOICES:-tests/scenarios/*/valid-*.xml,tests/scenarios/*/invalid-*.xml}" \
	-callback-listen "0.0.0.0:$cbport" -callback-url "http://host.docker.internal:$cbport/cb")

# The drift of the limits' caches: each gateway is asked directly every
# 100ms for the tenant "drift" (so each holds its limits in its cache),
# then a limit of one API request a minute is set; the requests before
# count, so a gateway refuses (429) as soon as it knows the limit. The
# time from the change to its first refusal is how stale its limits were.
probe() { # port file: until a 429, then the time of it into file
	local port=$1 out=$2 code
	for _ in $(seq 1 400); do
		code=$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $drift_key" "http://localhost:$port/drift/api/v1/jobs")
		if [ "$code" = 429 ]; then date +%s%3N >"$out"; return; fi
		sleep 0.1
	done
	echo none >"$out"
}
[ "${HA_SKIP_DRIFT:-}" = 1 ] && exit 0
tmp=$(mktemp -d)
declare -A d
for i in 1 2 3; do
	"${compose[@]}" exec -T gw1 /invocheck-server tenant set-limits drift >/dev/null
	sleep 6 # both gateways read the limits without one
	probe "$HA_GW1_PORT" "$tmp/gw1" &
	probe "$HA_GW2_PORT" "$tmp/gw2" &
	sleep $((2 + i)) # the caches warm, read at another point each round
	"${compose[@]}" exec -T gw1 /invocheck-server tenant set-limits -per-minute 1 drift >/dev/null
	start=$(date +%s%3N)
	wait
	for g in gw1 gw2; do
		t=$(cat "$tmp/$g")
		[ "$t" = none ] && d[$g]="never" || d[$g]="$((t - start))ms"
	done
	echo "load: limit drift, round $i: gw1 refused after ${d[gw1]}, gw2 after ${d[gw2]}"
done
rm -rf "$tmp"
