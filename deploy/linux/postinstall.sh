#!/bin/sh
# After installing or upgrading the package (deb: configure; rpm: %post
# with 1 on install, 2 or more on upgrade). Creates the system user and
# the directories, gives the configuration to the service's group and, on
# an upgrade, restarts a running service. A fresh install is neither
# enabled nor started: configure /etc/invocheck/server.yaml first.
set -e

case "$1" in
configure) [ -n "$2" ] && upgrade=1 || upgrade= ;;  # deb: $2 is the old version
[0-9]*) [ "$1" -ge 2 ] && upgrade=1 || upgrade= ;;  # rpm
*) exit 0 ;;
esac

if command -v systemd-sysusers >/dev/null 2>&1; then
	systemd-sysusers invocheck-server.conf
else
	getent group invocheck >/dev/null || groupadd --system invocheck
	shell=/usr/sbin/nologin
	[ -x "$shell" ] || shell=/sbin/nologin
	[ -x "$shell" ] || shell=/bin/false
	getent passwd invocheck >/dev/null ||
		useradd --system --gid invocheck --home-dir /var/lib/invocheck \
			--no-create-home --shell "$shell" --comment "invocheck server" invocheck
fi

if command -v systemd-tmpfiles >/dev/null 2>&1; then
	systemd-tmpfiles --create invocheck-server.conf
else
	install -d -m 0750 -o root -g invocheck /etc/invocheck
	install -d -m 0700 -o invocheck -g invocheck /var/lib/invocheck
fi
# The package installs the configuration as root:root; the service reads
# it as invocheck.
if [ -f /etc/invocheck/server.yaml ]; then
	chgrp invocheck /etc/invocheck/server.yaml
	chmod 0640 /etc/invocheck/server.yaml
fi

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload >/dev/null 2>&1 || :
	if [ -n "$upgrade" ]; then
		systemctl try-restart invocheck-server.service >/dev/null 2>&1 || :
	fi
fi
exit 0
