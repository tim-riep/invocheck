#!/usr/bin/env bash
# End-to-end test of high availability (deploy/ha/compose.ha.yml): two
# gateways on one PostgreSQL behind Caddy. It submits jobs through the
# balancer, kills one gateway (SIGKILL, no graceful stop) while they run,
# and expects every job to be done, read through the balancer, by the
# surviving gateway once the dead gateway's leases ran out (30 s). Then it
# starts the dead gateway again, stops the other one gracefully (it hands
# its checks back at once) and expects the jobs submitted meanwhile to be
# done as well. Then it puts a load on both gateways with a limit of two
# checks at once for the tenant and expects the limit to hold across
# them. It tears the stack down at the end.
#
#   deploy/ha/run.sh             # builds the image first
#   HA_SKIP_BUILD=1 deploy/ha/run.sh
#   HA_KEEP=1 deploy/ha/run.sh   # leave the stack running
#
# Environment: HA_PORT (8090), HA_BUILD_CA (a CA bundle for the build
# behind a TLS-intercepting proxy), HA_CADDY_IMAGE, HA_POSTGRES_IMAGE, HA_MINIO_IMAGE,
# HA_JOBS (jobs per round, 200), HA_CLIENTS and HA_LOAD (clients and
# checks of the load test of round 3, 12 and 240; it needs Go on the
# host), HA_SKIP_LOAD=1 (no round 3).
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
export HA_PORT=${HA_PORT:-8090}
base=http://localhost:$HA_PORT
jobs=${HA_JOBS:-200}
compose=(docker compose -p invocheck-ha -f "$root/deploy/ha/compose.ha.yml")
invoice=$root/tests/scenarios/advance-payment/valid-ubl.xml

if [ "${HA_SKIP_BUILD:-}" != 1 ]; then
	build=(docker build -f deploy/Dockerfile -t invocheck-server)
	if [ -n "${HA_BUILD_CA:-}" ]; then
		build+=(--secret "id=build_ca,src=$HA_BUILD_CA")
	fi
	(cd "$root" && "${build[@]}" .)
fi

down() {
	if [ "${HA_KEEP:-}" = 1 ]; then
		echo "ha: stack left running; remove it with: ${compose[*]} down -v" >&2
		return
	fi
	"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
}
"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
trap down EXIT
"${compose[@]}" up -d

fail() {
	echo "ha: FAIL: $*" >&2
	"${compose[@]}" logs --tail 40 gw1 gw2 >&2 || true
	exit 1
}

# Both gateways ready through the balancer (the migrations ran once).
for i in $(seq 1 60); do
	if curl -fsS "$base/readyz" >/dev/null 2>&1; then break; fi
	[ "$i" = 60 ] && fail "the balancer is not ready"
	sleep 1
done
"${compose[@]}" exec -T gw1 /invocheck-server tenant create acme >/dev/null
key=$("${compose[@]}" exec -T gw2 /invocheck-server apikey create -name ha acme | grep -o 'ick_[A-Za-z0-9_-]*' | head -1 || true)
[ -n "$key" ] || fail "no API key"

submit() { # submits $jobs jobs, eight at a time, prints their ids
	export key invoice base
	seq 1 "$jobs" | xargs -P 8 -I{} sh -c 'curl -fsS -X POST -H "Authorization: Bearer $key" -H "Content-Type: application/xml" \
		--data-binary "@$invoice" "$base/acme/api/v1/jobs" | grep -o "\"id\":\"[^\"]*\"" | head -1 | cut -d"\"" -f4' || true
}

wait_done() { # waits until every job of $@ is done, through the balancer
	local deadline=$((SECONDS + ${HA_WAIT:-120})) left
	while :; do
		left=0
		for id in "$@"; do
			st=$(curl -sS -H "Authorization: Bearer $key" "$base/acme/api/v1/jobs/$id" | grep -o '"status":"[a-z]*"' | head -1 | cut -d'"' -f4 || true)
			case $st in
			done) ;;
			failed) fail "job $id failed" ;;
			*) left=$((left + 1)) ;;
			esac
		done
		[ $left = 0 ] && return
		[ $SECONDS -gt $deadline ] && fail "$left jobs not done in time"
		sleep 2
	done
}

# Round 1: a gateway dies while the jobs run.
mapfile -t ids < <(submit)
[ ${#ids[@]} = "$jobs" ] || fail "submitted ${#ids[@]} of $jobs jobs"
"${compose[@]}" kill -s SIGKILL gw1 >/dev/null
open=0
for id in "${ids[@]}"; do
	st=$(curl -sS -H "Authorization: Bearer $key" "$base/acme/api/v1/jobs/$id" | grep -o '"status":"[a-z]*"' | head -1 | cut -d'"' -f4 || true)
	[ "$st" = done ] || open=$((open + 1))
done
echo "ha: gw1 killed with ${#ids[@]} jobs submitted, $open not done yet"
[ "$open" -gt 0 ] || fail "every job was done before gw1 died: raise HA_JOBS"
wait_done "${ids[@]}"
echo "ha: PASS all ${#ids[@]} jobs done after gw1 died"

# Round 2: gw1 is back, gw2 stops gracefully mid-run.
"${compose[@]}" start gw1 >/dev/null
for i in $(seq 1 60); do
	if "${compose[@]}" exec -T gw1 /invocheck-server -healthcheck http://127.0.0.1:8080/readyz >/dev/null 2>&1; then break; fi
	[ "$i" = 60 ] && fail "gw1 did not come back"
	sleep 1
done
mapfile -t ids2 < <(submit)
"${compose[@]}" stop -t 1 gw2 >/dev/null
echo "ha: gw2 stopped with ${#ids2[@]} more jobs submitted"
wait_done "${ids2[@]}" "${ids[@]}"
echo "ha: PASS all ${#ids2[@]} jobs done after gw2 stopped"

# The panel's session and the sync check work through the balancer.
code=$(curl -s -o /dev/null -w '%{http_code}' -X POST -H "Authorization: Bearer $key" -H 'Content-Type: application/xml' \
	--data-binary "@$invoice" "$base/acme/api/v1/check")
[ "$code" = 200 ] || fail "sync check through the balancer: $code"

# Both gateways counted their checks in the one measurement database
# (H7): every job and the sync check, once the outboxes sent their
# batches (every 10 s; gw1's after its restart).
want=$((2 * jobs + 1))
for i in $(seq 1 60); do
	n=$("${compose[@]}" exec -T postgres psql -U invocheck -d invocheck_measure -tAc 'SELECT coalesce(sum(checks), 0) FROM daily' 2>/dev/null | tr -d '[:space:]' || true)
	[ "${n:-0}" -ge "$want" ] && break
	[ "$i" = 60 ] && fail "the measurement database counts ${n:-0} checks, want at least $want"
	sleep 1
done
echo "ha: PASS $n checks counted in the shared measurement database"

# Round 3: load through the balancer on both gateways with a limit of
# two checks at once for the tenant, which holds across the gateways:
# the slots in the database (check_slots) never count more than two,
# synchronous checks beyond them are refused (429 too_many_checks), and
# every job is done.
if [ "${HA_SKIP_LOAD:-}" != 1 ]; then
	"${compose[@]}" start gw2 >/dev/null
	for i in $(seq 1 60); do
		if "${compose[@]}" exec -T gw2 /invocheck-server -healthcheck http://127.0.0.1:8080/readyz >/dev/null 2>&1; then break; fi
		[ "$i" = 60 ] && fail "gw2 did not come back"
		sleep 1
	done
	"${compose[@]}" exec -T gw1 /invocheck-server tenant set-limits -concurrent 2 acme >/dev/null
	sleep 6 # the gateways read a tenant's limits again after 5 s
	ics=$(mktemp -d)/ics
	(cd "$root/server" && go build -o "$ics" ./cmd/invocheck-server)
	peak=$(mktemp)
	echo 0 >"$peak"
	(
		while :; do
			n=$("${compose[@]}" exec -T postgres psql -U invocheck -d invocheck -tAc \
				"SELECT coalesce(sum(n), 0) FROM check_slots WHERE until > extract(epoch FROM now())" 2>/dev/null | tr -d '[:space:]' || true)
			[ "${n:-0}" -gt "$(cat "$peak")" ] && echo "$n" >"$peak"
			sleep 0.2
		done
	) &
	sampler=$!
	out=$(cd "$root" && "$ics" loadtest -url "$base/acme/api/v1" -key "$key" -c "${HA_CLIENTS:-12}" -n "${HA_LOAD:-240}" -async 0.5 2>&1) || {
		kill $sampler 2>/dev/null
		fail "loadtest: $out"
	}
	kill $sampler 2>/dev/null || true
	wait $sampler 2>/dev/null || true
	echo "$out" | sed 's/^/ha: loadtest: /'
	if echo "$out" | grep 'failed (' | grep -qv 'sync failed (429 too_many_checks)'; then
		fail "the load test failed otherwise than by the limit of checks at once"
	fi
	p=$(cat "$peak")
	[ "$p" -le 2 ] || fail "$p checks at once counted across the gateways, want at most 2"
	[ "$p" -ge 1 ] || fail "no check slot was ever counted in the database"
	"${compose[@]}" exec -T gw1 /invocheck-server tenant set-limits acme >/dev/null
	echo "ha: PASS at most $p checks at once across the gateways under load"
fi
echo "ha: PASS"
