#!/bin/sh
# Before removing the package (deb: remove, not upgrade; rpm: %preun with
# 0 on erase): stops and disables the service and its socket.
set -e

case "$1" in
remove | 0) ;;
*) exit 0 ;;
esac
if [ -d /run/systemd/system ]; then
	systemctl disable --now invocheck-server.service invocheck-server.socket >/dev/null 2>&1 || :
fi
exit 0
