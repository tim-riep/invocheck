# syntax=docker/dockerfile:1
#
# The invocheck server as a static binary in an empty image.
# Build from the root of the repository:
#
#   docker build -f deploy/Dockerfile -t invocheck-server .
#   docker run -d --name invocheck -p 8080:8080 --read-only --tmpfs /tmp \
#     --cap-drop ALL --security-opt no-new-privileges \
#     -v invocheck-data:/var/lib/invocheck invocheck-server
#   docker exec invocheck /invocheck-server tenant create acme
#
# The checker unpacks its stylesheets to a temporary directory at start,
# so /tmp must be writable (a tmpfs with a read-only root filesystem).

ARG GO_VERSION=1.25

FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
# The modules first, so they are cached apart from the sources.
COPY go.mod go.sum ./
COPY server/go.mod server/go.sum server/
RUN cd server && go mod download
COPY . .
RUN cd server && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -buildid=" \
      -o /out/invocheck-server ./cmd/invocheck-server
# The directories the server writes to, owned by the user it runs as.
RUN mkdir -p /out/data /out/tmp && chown 65532:65532 /out/data && chmod 1777 /out/tmp

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/invocheck-server /invocheck-server
COPY --from=build --chown=65532:65532 /out/data /var/lib/invocheck
COPY --from=build /out/tmp /tmp
USER 65532:65532
ENV INVOCHECK_DATA_DIR=/var/lib/invocheck TMPDIR=/tmp
VOLUME ["/var/lib/invocheck"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=6s --start-period=10s \
  CMD ["/invocheck-server", "-healthcheck", "http://127.0.0.1:8080/healthz"]
STOPSIGNAL SIGTERM
ENTRYPOINT ["/invocheck-server"]
