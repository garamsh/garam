# The conformance image of interface 3 (api/workspace/v1alpha1/conformance.md):
# true, false, cat and connect on the PATH, and an echo on TCP port 7. It exists for the
# Pod and container providers' suites and is never released, so `make build-images`
# does not build it; `make test-podworkspace` does, and loads it into kind, and
# `make test-containerworkspace` does, and pushes it to a local registry.
# The build context is the repository root, admitted by .dockerignore.
# naru's guest refuses a non-root bind below port 1024 until a coming mvmd change,
# so today the naru run uses a copy of this image whose user is 0:0.

FROM golang:1.27@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY api/go.mod api/go.sum ./api/
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -buildid=" -o /out/conformanceimage ./internal/podworkspace/conformanceimage \
    && mkdir -p /out/bin \
    && for command in true false cat connect; do ln /out/conformanceimage /out/bin/$command; done

FROM scratch
COPY --from=build /out/conformanceimage /conformanceimage
COPY --from=build /out/bin/ /bin/
ENV PATH=/bin
USER 65532:65532
ENTRYPOINT ["/conformanceimage"]
