# The image of a body's adapter container (cmd/body-adapter, ADR 0153): the adapter, and the file
# helper the provider reaches the container's token files and port with. The build context is the
# repository root, admitted by .dockerignore, and `make build-images` is the entry point that builds
# it.

FROM golang:1.27@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
WORKDIR /src

# Layer caching: resolve dependencies before copying source.
COPY go.mod go.sum ./
COPY api/go.mod api/go.sum ./api/
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/body-adapter ./cmd/workspacefile

# Nothing but the two binaries. The Pod mounts the body's volume and the token directory, and needs
# no /tmp.
FROM scratch
ARG REVISION=unknown
LABEL org.opencontainers.image.title="garam-bot-body-adapter" \
      org.opencontainers.image.source="https://github.com/garamsh/garam/bot" \
      org.opencontainers.image.revision="${REVISION}"

COPY --from=build /out/body-adapter /body-adapter
# The path the provider runs the helper at (pkg/podguest).
COPY --from=build /out/workspacefile /.garam-bot/bin/workspacefile

# Numeric, so the kubelet can check runAsNonRoot against it. `make build-images`
# checks the built image's Config.User for this.
USER 65532:65532
ENTRYPOINT ["/body-adapter"]
