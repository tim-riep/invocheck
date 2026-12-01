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

# The Go minor version of GO_VERSION in .github/workflows/release.yml.
ARG GO_VERSION=1.27

# The build stage runs on the platform of the builder and cross-compiles
# for the target (docker buildx --platform linux/arm64 on an amd64 host
# needs no emulation): the binary is static and the final image has no
# programs to run.
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
# The modules first, so they are cached apart from the sources.
COPY go.mod go.sum ./
COPY server/go.mod server/go.sum server/
# A build behind a TLS-intercepting proxy passes its CA as the secret
# build_ca (docker build --secret id=build_ca,src=ca.crt); it is not kept
# in any layer.
RUN --mount=type=secret,id=build_ca,required=false \
    if [ -s /run/secrets/build_ca ]; then export SSL_CERT_FILE=/run/secrets/build_ca; fi; \
    cd server && go mod download
COPY . .
RUN cd server && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -buildid=" \
      -o /out/invocheck-server ./cmd/invocheck-server
# The directories the server writes to, owned by the user it runs as.
# They are copied as part of a tree: COPY of a directory copies its
# contents and creates the target with mode 0755 owned by root, and a
# tmpfs mounted on /tmp (docker run --tmpfs, compose tmpfs:) takes the
# mode of the directory below it, so /tmp would not be writable.
RUN mkdir -p /out/root/var/lib/invocheck /out/root/tmp && \
    chown 65532:65532 /out/root/var/lib/invocheck && chmod 0700 /out/root/var/lib/invocheck && \
    chmod 1777 /out/root/tmp

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/invocheck-server /invocheck-server
COPY --from=build /out/root/ /
USER 65532:65532
ENV INVOCHECK_DATA_DIR=/var/lib/invocheck TMPDIR=/tmp
VOLUME ["/var/lib/invocheck"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=6s --start-period=10s \
  CMD ["/invocheck-server", "-healthcheck", "http://127.0.0.1:8080/healthz"]
STOPSIGNAL SIGTERM
ENTRYPOINT ["/invocheck-server"]
