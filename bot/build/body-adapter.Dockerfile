# The one image of a body's containers (ADR 0153, ADR 0160 decision 7): Adam's programs as its release
# has them, the adapter (cmd/body-adapter), what starts the core and the launcher on the open
# conversation (cmd/body-hold), and the file helper the provider reaches the adapter's token files and
# port with. The build context is the repository root, admitted by .dockerignore, and
# `make build-images` is the entry point that builds it.

FROM golang:1.27@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
WORKDIR /src

# Layer caching: resolve dependencies before copying source.
COPY go.mod go.sum ./
COPY api/go.mod api/go.sum ./api/
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/body-adapter ./cmd/body-hold ./cmd/workspacefile

# Adam's release, which speaks the Body contract of the module in go.mod: a test holds the two to one
# release, and this digest to the k3s test's (internal/bodyadapter/release_test.go).
FROM registry.garam.sh/adam:v0.2.0-dev.1@sha256:a876e035f2e04832b982bf050724c1e0ce42ce6b60ae79869bdde498b71c1e33
ARG REVISION=unknown
LABEL org.opencontainers.image.title="garam-bot-body-adapter" \
      org.opencontainers.image.source="https://github.com/garamsh/garam/bot" \
      org.opencontainers.image.revision="${REVISION}"

COPY --from=build /out/body-adapter /out/body-hold /
# The path the provider runs the helper at (pkg/podguest).
COPY --from=build /out/workspacefile /.garam-bot/bin/workspacefile

# Numeric, so the kubelet can check runAsNonRoot against it. `make build-images`
# checks the built image's Config.User for this.
USER 65532:65532
ENTRYPOINT ["/body-adapter"]
