# Installing invocheck-server on Linux

Every release has, for `amd64` and `arm64`:

| File | For |
|---|---|
| `invocheck-server_<version>-1_<arch>.deb` | Debian 12+, Ubuntu 22.04+ |
| `invocheck-server-<version>-1.<x86_64\|aarch64>.rpm` | RHEL, Rocky, Alma 9+, Fedora |
| `invocheck-server-<version>-linux-<arch>.tar.gz` | any distribution with systemd (or none) |

The binary is static (no shared libraries, no CGO), so the packages do
not depend on the distribution's libraries. The Docker image is described
in the README (section "Server").

## What the packages install

| Path | |
|---|---|
| `/usr/bin/invocheck-server` | the server and its admin commands |
| `/usr/lib/systemd/system/invocheck-server.service` | the hardened unit |
| `/usr/lib/systemd/system/invocheck-server.socket` | optional socket activation, not enabled |
| `/usr/lib/sysusers.d/invocheck-server.conf` | the system user and group `invocheck` |
| `/usr/lib/tmpfiles.d/invocheck-server.conf` | `/etc/invocheck` (0750 root:invocheck), `/var/lib/invocheck` (0700 invocheck) |
| `/etc/invocheck/server.yaml` | the configuration (0640 root:invocheck), a conffile: your changes survive upgrades |
| `/usr/share/doc/invocheck-server/` | README, this guide, licences |

The post-install script creates the user and the directories, and on an
upgrade restarts a running service. A fresh install does **not** enable or
start the service: configure it first.

## Debian, Ubuntu

```bash
sudo apt install ./invocheck-server_0.1.0-1_amd64.deb
```

`apt` keeps a changed `/etc/invocheck/server.yaml` on upgrade and asks
when the packaged one changed too. `apt remove` stops and disables the
service; `apt purge` also removes `server.yaml`.

## RHEL, Rocky, Alma, Fedora

```bash
sudo dnf install ./invocheck-server-0.1.0-1.x86_64.rpm
```

A changed `server.yaml` is kept (`%config(noreplace)`); a new packaged
version lands next to it as `server.yaml.rpmnew`. SELinux: the binary runs
in the unconfined service domain (`unconfined_service_t`), so neither a
policy module nor a port label is needed.

## Tarball

For other distributions, or without a package manager. As root:

```bash
tar xzf invocheck-server-0.1.0-linux-amd64.tar.gz
cd invocheck-server-0.1.0-linux-amd64
install -m 0755 invocheck-server /usr/local/bin/
install -m 0644 systemd/invocheck-server.sysusers.conf /etc/sysusers.d/invocheck-server.conf
install -m 0644 systemd/invocheck-server.tmpfiles.conf /etc/tmpfiles.d/invocheck-server.conf
systemd-sysusers && systemd-tmpfiles --create invocheck-server.conf
install -m 0640 -g invocheck server.example.yaml /etc/invocheck/server.yaml
sed 's|/usr/bin/invocheck-server|/usr/local/bin/invocheck-server|' systemd/invocheck-server.service \
  > /etc/systemd/system/invocheck-server.service
install -m 0644 systemd/invocheck-server.socket /etc/systemd/system/   # optional
systemctl daemon-reload
```

Without `systemd-sysusers` (very old systems), create the user by hand:
`useradd --system --home-dir /var/lib/invocheck --shell /usr/sbin/nologin invocheck`,
then `install -d -m 0750 -g invocheck /etc/invocheck` and
`install -d -m 0700 -o invocheck -g invocheck /var/lib/invocheck`.

Without systemd at all, run `invocheck-server -config /etc/invocheck/server.yaml`
as the user `invocheck` under your supervisor; the hardening of the unit is
then yours to provide.

## Configure and start

1. Edit `/etc/invocheck/server.yaml` (every key is listed with its
   default; README, "Configuration"). `data_dir` is `/var/lib/invocheck`.
2. Secrets go into `/etc/invocheck/server.env` as `INVOCHECK_*` variables
   (e.g. `INVOCHECK_WORKERS_SHARED_SECRET=...`), mode 0600 owned by root:
   systemd reads it before dropping privileges, the service never sees the
   file.
   ```bash
   sudo install -m 0600 /dev/null /etc/invocheck/server.env
   ```
3. Create the first tenant, owner and API key, as the service's user so
   that the database is owned by it:
   ```bash
   sudo -u invocheck invocheck-server -config /etc/invocheck/server.yaml tenant create acme
   sudo -u invocheck invocheck-server -config /etc/invocheck/server.yaml user create -role owner acme ann@example.com
   sudo -u invocheck invocheck-server -config /etc/invocheck/server.yaml apikey create -name ci acme
   ```
   If the configuration needs the secrets of `server.env`, run the
   commands through systemd instead, which reads the file as root:
   ```bash
   sudo systemd-run --quiet --wait --pipe -p User=invocheck \
     -p EnvironmentFile=-/etc/invocheck/server.env \
     invocheck-server -config /etc/invocheck/server.yaml tenant list
   ```
4. Start it:
   ```bash
   sudo systemctl enable --now invocheck-server
   curl -s http://127.0.0.1:8080/healthz
   ```

Local changes to the unit go into a drop-in, which upgrades keep:
`sudo systemctl edit invocheck-server` (e.g. `[Service]` `MemoryMax=4G`
for more `jobs.workers`).

## Socket activation (optional)

`invocheck-server.socket` lets systemd hold the listening socket: it can
bind a port below 1024 (e.g. 443 without a reverse proxy) although the
service has no capabilities, and the socket accepts connections while the
service restarts. The socket's `ListenStream=` replaces `http.listen`
(`workers.listen`, `measurement.listen` in those roles); the metrics
listener is not affected. One socket only, and a TCP one (a port or an
address and port): the server refuses a Unix socket, whose clients have
no address for the login limits and `http.trust_proxy`.

```bash
sudo systemctl edit invocheck-server.socket   # [Socket] ListenStream= / ListenStream=127.0.0.1:8080
sudo systemctl enable --now invocheck-server.socket
sudo systemctl restart invocheck-server
```

## Logs

The server logs JSON (or text, `log.format`) to stderr, which systemd
hands to the journal; journald rotates and caps it
(`SystemMaxUse=` in `journald.conf`), so there is no log file and no
logrotate configuration:

```bash
journalctl -u invocheck-server -f
journalctl -u invocheck-server -o cat --since today | jq 'select(.level=="ERROR")'
```

## Hardening

The unit runs as the unprivileged user `invocheck` with no capabilities
(`CapabilityBoundingSet=`), `NoNewPrivileges=`, `ProtectSystem=strict`
(the only writable path is `/var/lib/invocheck`), `ProtectHome=`,
`PrivateTmp=`, `PrivateDevices=`, `PrivateUsers=`, the kernel, clock and
control groups protected, `RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX`,
`MemoryDenyWriteExecute=`, `SystemCallFilter=@system-service` minus
`@privileged @resources` (failing calls return `EPERM`), `UMask=0077` and
`MemoryMax=2G`, `TasksMax=512`. `systemd-analyze security invocheck-server`
rates it 1.1 ("OK"); what remains is network access, which a server needs.
A storage provider on a network filesystem must be mounted outside
`/home`; add `ReadWritePaths=` for a `fs` provider outside
`/var/lib/invocheck` in a drop-in.

## Upgrade, uninstall

Upgrades with `apt`/`dnf` restart a running service; the database
migrates itself on start. A tarball install is upgraded by replacing the
binary and `systemctl restart invocheck-server`.

Removing the package stops and disables the service but keeps
`/var/lib/invocheck` (tenants, keys, buffered invoices, the `fs` archive)
and the user, also on `apt purge`. To remove them too:

```bash
sudo rm -rf /var/lib/invocheck /etc/invocheck
sudo userdel invocheck
```

## Building the packages

```bash
deploy/linux/package.sh 0.1.0 amd64        # dist/: tar.gz, .deb, .rpm
deploy/linux/package.sh 0.1.0 arm64 /tmp/out
```

The script builds the static binary and runs [nfpm](https://nfpm.goreleaser.com)
with `deploy/linux/nfpm.yaml` (nfpm from `$NFPM` or `PATH`, else `go run`
of the pinned version). The archives are reproducible: every timestamp is
that of the last commit (`SOURCE_DATE_EPOCH`), so two builds of one
commit are identical. The release workflow runs it for both
architectures.

`deploy/linux/smoke-test.sh PACKAGE` installs a package on a throwaway
host with systemd (as root), and checks the user and modes, an admin
command, a check of an invoice through the API under the full sandbox,
the exposure of `systemd-analyze security` (at most 2.0), socket
activation and removal. CI runs it with the .deb on every push.
