#!/usr/bin/env bash
# Installs a .deb or .rpm of invocheck-server on this host and checks it
# under systemd with the unit's full sandbox: user and modes, an admin
# command as the service's user, a check through the API, the exposure of
# systemd-analyze security, socket activation, and removal. Needs root, a
# running systemd and a throwaway machine (CI): it starts, stops and
# removes the package.
#
#   sudo deploy/linux/smoke-test.sh dist/invocheck-server_0.1.0-1_amd64.deb
set -euo pipefail

pkg=$(realpath "$1")
root=$(cd "$(dirname "$0")/../.." && pwd)
invoice="$root/tests/scenarios/advance-payment/valid-ubl.xml"
cfg=/etc/invocheck/server.yaml
S=(sudo -u invocheck invocheck-server -config "$cfg")

fail() {
	echo "FAIL: $*" >&2
	systemctl status --no-pager invocheck-server.service invocheck-server.socket >&2 || :
	journalctl --no-pager -n 50 -u invocheck-server.service >&2 || :
	exit 1
}
step() { echo "== $*"; }

wait_healthy() { # url
	for _ in $(seq 1 50); do
		curl -fsS "$1" >/dev/null 2>&1 && return 0
		sleep 0.2
	done
	return 1
}

step "install $pkg"
case "$pkg" in
*.deb) apt-get install -y "$pkg" ;;
*.rpm) dnf install -y "$pkg" ;;
*) fail "not a .deb or .rpm: $pkg" ;;
esac

step "user, directories, not enabled"
id invocheck
[[ $(stat -c '%U:%G %a' /etc/invocheck) == "root:invocheck 750" ]] || fail "/etc/invocheck: $(stat -c '%U:%G %a' /etc/invocheck)"
[[ $(stat -c '%U:%G %a' $cfg) == "root:invocheck 640" ]] || fail "$cfg: $(stat -c '%U:%G %a' $cfg)"
[[ $(stat -c '%U:%G %a' /var/lib/invocheck) == "invocheck:invocheck 700" ]] || fail "/var/lib/invocheck: $(stat -c '%U:%G %a' /var/lib/invocheck)"
! systemctl is-enabled --quiet invocheck-server.service || fail "the service is enabled after a fresh install"
! systemctl is-active --quiet invocheck-server.service || fail "the service runs after a fresh install"

step "tenant and API key as the service's user"
"${S[@]}" tenant create smoke
key=$("${S[@]}" apikey create -name smoke smoke)
[[ $key == ick_* ]] || fail "no API key: $key"

step "start and check an invoice"
systemctl start invocheck-server.service
wait_healthy http://127.0.0.1:8080/healthz || fail "no /healthz on :8080"
[[ $(systemctl show -P User invocheck-server.service) == invocheck ]] || fail "not running as invocheck"
code=$(curl -sS -o /tmp/smoke-report.json -w '%{http_code}' -H "Authorization: Bearer $key" \
	-H 'Content-Type: application/xml' --data-binary @"$invoice" http://127.0.0.1:8080/smoke/api/v1/check)
[[ $code == 200 ]] || fail "check answered $code: $(head -c 500 /tmp/smoke-report.json)"
grep -q '"valid":true' /tmp/smoke-report.json || fail "the valid invoice is not valid: $(head -c 500 /tmp/smoke-report.json)"
# The state is the service's.
[[ $(stat -c '%U' /var/lib/invocheck/main.db) == invocheck ]] || fail "main.db is not owned by invocheck"

step "systemd-analyze security"
systemd-analyze security --no-pager invocheck-server.service | tail -1
exposure=$(systemd-analyze security --no-pager invocheck-server.service | sed -n 's/.*exposure level for invocheck-server.service: \([0-9.]*\).*/\1/p')
awk -v e="$exposure" 'BEGIN { exit !(e != "" && e <= 2.0) }' || fail "exposure $exposure above 2.0"

step "socket activation"
systemctl stop invocheck-server.service
mkdir -p /etc/systemd/system/invocheck-server.socket.d
printf '[Socket]\nListenStream=\nListenStream=127.0.0.1:18080\n' >/etc/systemd/system/invocheck-server.socket.d/smoke.conf
systemctl daemon-reload
systemctl start invocheck-server.socket
! systemctl is-active --quiet invocheck-server.service || fail "the service runs before the first connection"
wait_healthy http://127.0.0.1:18080/healthz || fail "no /healthz through the socket"
systemctl is-active --quiet invocheck-server.service || fail "the socket did not start the service"
journalctl --no-pager -u invocheck-server.service --since "-1min" | grep -q '"socket activation"' ||
	fail "the service did not take the passed socket"
! curl -fsS http://127.0.0.1:8080/healthz >/dev/null 2>&1 || fail "http.listen was used besides the socket"
rm -r /etc/systemd/system/invocheck-server.socket.d
systemctl daemon-reload

step "remove"
case "$pkg" in
*.deb) apt-get remove -y invocheck-server ;;
*.rpm) dnf remove -y invocheck-server ;;
esac
! systemctl is-active --quiet invocheck-server.service || fail "the service runs after removal"
! systemctl is-active --quiet invocheck-server.socket || fail "the socket is active after removal"
[[ -f /var/lib/invocheck/main.db ]] || fail "removal deleted the state"
echo "OK"
