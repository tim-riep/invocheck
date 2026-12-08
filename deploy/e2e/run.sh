#!/usr/bin/env bash
# End-to-end test of deploy/docker-compose.yml: builds the image, brings up
# the gateway, two workers, measurement, MinIO and SFTP with fresh
# volumes, runs the S3 conformance test of server/blob against MinIO and
# the end-to-end test in server/e2e (tag e2e: checks of XML and ZUGFeRD
# PDF, jobs, callbacks, archives in MinIO and SFTP, statistics, failover,
# metrics, tenant limits, backup and restore with retention reconcile,
# tenant export and deletion), and tears the stack down.
#
#   deploy/e2e/run.sh            # everything
#   E2E_KEEP=1 deploy/e2e/run.sh # leave the stack running afterwards
#
# Environment:
#   E2E_MINIO=legacy    MinIO from bitnamilegacy/minio (compose.minio-legacy.yml);
#                       chosen by itself when minio/minio cannot be pulled
#   E2E_BUILD_CA=FILE   a CA bundle for the image build behind a
#                       TLS-intercepting proxy (passed as build secret)
#   E2E_PORT            the gateway's port on the host (8080)
#   E2E_MINIO_PORT      MinIO's port on 127.0.0.1 (19000)
#   E2E_MAIL=1          also the e-mail ingestion against GreenMail (the
#                       compose profile "mail", compose.mail.yml)
#   E2E_ENCRYPT=1       the gateway encrypts the archive at rest: its
#                       configuration is compose-server.yaml with
#                       blob.encryption and a random master key added
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root/deploy"

export MEASUREMENT_SECRET=${MEASUREMENT_SECRET:-e2e-measurement-secret-0123456789}
export WORKERS_SECRET=${WORKERS_SECRET:-e2e-workers-secret-0123456789}
export E2E_MINIO_PORT=${E2E_MINIO_PORT:-19000}
port=${E2E_PORT:-8080}

files=(-f "$root/deploy/docker-compose.yml" -f "$root/deploy/e2e/compose.e2e.yml")
if [ "${E2E_MINIO:-}" = "" ] && ! docker image inspect minio/minio >/dev/null 2>&1 &&
	! docker pull -q minio/minio >/dev/null 2>&1; then
	echo "e2e: minio/minio cannot be pulled; using bitnamilegacy/minio" >&2
	E2E_MINIO=legacy
fi
if [ "${E2E_MINIO:-}" = legacy ]; then
	files+=(-f "$root/deploy/e2e/compose.minio-legacy.yml")
fi
if [ "${E2E_ENCRYPT:-}" = 1 ]; then
	enc=$(mktemp -d)
	chmod 755 "$enc"
	key=$(head -c 32 /dev/urandom | base64)
	sed "s|^blob:\$|blob:\n  encryption:\n    active: e2e\n    master_keys:\n      e2e: {key: \"$key\"}|" \
		"$root/deploy/compose-server.yaml" >"$enc/server.yaml"
	grep -q 'active: e2e' "$enc/server.yaml" || { echo "e2e: no blob: in compose-server.yaml" >&2; exit 2; }
	chmod 644 "$enc/server.yaml"
	printf 'services:\n  server:\n    volumes:\n      - %s/server.yaml:/etc/invocheck/server.yaml:ro\n' "$enc" >"$enc/compose.yml"
	files+=(-f "$enc/compose.yml")
	export E2E_ENCRYPTED=1
fi
if [ "${E2E_MAIL:-}" = 1 ]; then
	files+=(-f "$root/deploy/e2e/compose.mail.yml" --profile mail)
	export E2E_MAIL_SMTP=127.0.0.1:13025 E2E_MAIL_IMAP=127.0.0.1:13143
fi
compose=(docker compose -p invocheck-e2e "${files[@]}")
if [ "$port" != 8080 ]; then
	echo "e2e: E2E_PORT other than 8080 needs a port override of the server service" >&2
	exit 2
fi

build=(docker build -f deploy/Dockerfile -t invocheck-server)
if [ -n "${E2E_BUILD_CA:-}" ]; then
	build+=(--secret "id=build_ca,src=$E2E_BUILD_CA")
fi
(cd "$root" && "${build[@]}" .)

down() {
	if [ "${E2E_KEEP:-}" = 1 ]; then
		echo "e2e: stack left running; remove it with:" >&2
		echo "  MEASUREMENT_SECRET=$MEASUREMENT_SECRET WORKERS_SECRET=$WORKERS_SECRET ${compose[*]} down -v" >&2
		return
	fi
	"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
}
"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
trap down EXIT
"${compose[@]}" up -d

status=0
cd "$root/server"
# The S3 conformance test of the storage provider against MinIO.
INVOCHECK_TEST_S3_ENDPOINT=127.0.0.1:$E2E_MINIO_PORT \
	INVOCHECK_TEST_S3_ACCESS_KEY=$(cat "$root/deploy/example-secrets/s3_access_key") \
	INVOCHECK_TEST_S3_SECRET_KEY=$(cat "$root/deploy/example-secrets/s3_secret_key") \
	go test -count=1 -run 'TestS3$' -v ./blob/ || status=1

E2E_BASE_URL=http://localhost:$port \
	E2E_COMPOSE="${compose[*]}" \
	E2E_CALLBACK_HOST=host.docker.internal \
	E2E_S3_ENDPOINT=127.0.0.1:$E2E_MINIO_PORT \
	E2E_METRICS_URL=http://127.0.0.1:9100/metrics \
	E2E_S3_ACCESS_KEY=$(cat "$root/deploy/example-secrets/s3_access_key") \
	E2E_S3_SECRET_KEY=$(cat "$root/deploy/example-secrets/s3_secret_key") \
	go test -tags e2e -count=1 -v -timeout 15m ./e2e/ || status=1

if [ $status -ne 0 ]; then
	echo "e2e: FAILED; logs of the gateway:" >&2
	(cd "$root/deploy" && "${compose[@]}" logs --tail 80 server) >&2 || true
fi
exit $status
