# Build the connector binary (cmd/connector). The build context is the module root, operator/.
# Both digests are the multi-platform index, not one platform's manifest, so the
# build's target platform still selects each base.
# Dependabot moves both lines (`.github/dependabot.yml`, the `/build` entry), rewriting
# tag and digest together.
# go.mod's go directive is 1.27.4 (the api module it requires is), so the builder is that release.
FROM mirror.gcr.io/library/golang:1.27.5-alpine3.24@sha256:b06f2e2c1335c73a9a528db388690cf5190e2d93d1352bfe962ddd2cfc21b968 AS builder
ARG TARGETOS
ARG TARGETARCH
# The end-to-end suite builds with GOTAGS=e2e, which adds its stub model issuer; a release leaves it empty.
ARG GOTAGS=

WORKDIR /workspace
COPY go.mod go.sum ./
COPY api/go.mod api/go.sum ./api/
COPY operator/go.mod operator/go.sum ./operator/
RUN go -C operator mod download

# bot/.dockerignore filters the source: the context is bot/, which the module requires by replace.
COPY . .

RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go -C operator build -a -tags "${GOTAGS}" -o /workspace/connector ./cmd/connector

FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
# The Makefile's docker target passes the commit checked out; nothing checks it against the tree.
ARG REVISION=unknown
LABEL org.opencontainers.image.title="garam-bot-operator-connector" \
      org.opencontainers.image.source="https://github.com/garamsh/garam/bot" \
      org.opencontainers.image.revision="${REVISION}"
WORKDIR /
COPY --from=builder /workspace/connector .
USER 65532:65532

ENTRYPOINT ["/connector"]
