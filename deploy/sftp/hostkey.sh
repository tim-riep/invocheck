#!/bin/sh
# Run by atmoz/sftp before sshd starts: install the pinned host key from
# the mounted secret with the permissions sshd insists on, replacing the
# key the image generated.
set -eu
install -m 600 /run/secrets/sftp_host_ed25519_key /etc/ssh/ssh_host_ed25519_key
install -m 644 /run/secrets/sftp_host_ed25519_key.pub /etc/ssh/ssh_host_ed25519_key.pub
# Only the pinned key: the gateway asks for ed25519 anyway.
rm -f /etc/ssh/ssh_host_rsa_key /etc/ssh/ssh_host_rsa_key.pub
