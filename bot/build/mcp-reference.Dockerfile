# The reference MCP server's image (api/agent/v1alpha1/mcpfake/cmd/mcp-reference): mcpfake's echo tool
# behind a bearer token, over HTTPS or plain HTTP, to try a tool proxy against. It is built from the api module of
# this commit. The build context is the repository root, admitted by .dockerignore, and
# `make build-images` is the entry point that builds it.

FROM golang:1.27@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS build
WORKDIR /src

# Layer caching: resolve dependencies before copying source.
COPY api/go.mod api/go.sum ./
RUN go mod download

COPY api/ .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mcp-reference ./agent/v1alpha1/mcpfake/cmd/mcp-reference

# Nothing but the binary: the token, and the certificate and key where it serves TLS, are mounted.
FROM scratch
ARG REVISION=unknown
LABEL org.opencontainers.image.title="garam-bot-mcp-reference" \
      org.opencontainers.image.source="https://github.com/garamsh/garam/bot" \
      org.opencontainers.image.revision="${REVISION}"

COPY --from=build /out/mcp-reference /mcp-reference

# Numeric, so the kubelet can check runAsNonRoot against it. `make build-images`
# checks the built image's Config.User for this.
USER 65532:65532
ENTRYPOINT ["/mcp-reference"]
