#!/bin/sh
# Run by atmoz/sftp before sshd starts: hand the upload directory to the
# user. The volume mounted there makes it exist already, owned by root,
# and atmoz/sftp only sets the owner of directories it creates itself, so
# the gateway could not write (mkdir: permission denied).
set -eu
chown 1001:users /home/invocheck/upload
chmod 0755 /home/invocheck/upload
