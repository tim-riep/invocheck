#!/bin/sh
# After removing the package. The state in /var/lib/invocheck (database,
# buffered invoices, archive) and the user invocheck are kept, also on
# purge: remove them by hand (docs/install-linux.md, Uninstall).
set -e

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload >/dev/null 2>&1 || :
fi
exit 0
