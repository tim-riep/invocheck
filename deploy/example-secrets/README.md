# Example secrets: for a local try-out only

These keys and passwords are public (they are in the repository). They
let `docker compose -f deploy/docker-compose.yml up` start MinIO and the
SFTP server with storage providers that work out of the box. Replace every
file before the compose file holds anything that matters:

- `s3_access_key`, `s3_secret_key`: MinIO's root user and the gateway's
  S3 credentials (`openssl rand -hex 24`).
- `sftp_key`, `sftp_key.pub`: the gateway's SSH key and the key the SFTP
  server accepts (`ssh-keygen -t ed25519 -N '' -f sftp_key`).
- `sftp_host_ed25519_key`, `.pub`: the SFTP server's host key
  (`ssh-keygen -t ed25519 -N '' -f sftp_host_ed25519_key`); put the new
  `.pub` line into `host_key` of `deploy/compose-server.yaml`, since the
  gateway refuses any host key but the pinned one.

The files are mounted read-only; Compose (without Swarm) mounts them with
the permissions they have here, so they must be readable by the gateway's
user (65532).
