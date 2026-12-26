# The two stand-ins the connector's end-to-end suite runs in containers beside its kind cluster: the
# cluster-connection reference server (the api module's, standing in for garam) and the stub model
# gateway (test/e2e/connector/stubgateway). The build context is the module root, operator/. The image
# is built for that run alone and no release carries it. A kind node cannot reach a process on the host,
# so these run as containers on the kind network, where it reaches them as it reaches the registry.
# The base is the connector Dockerfile's builder, by the same digest, because the entry
# point needs a shell to name the container's own address as the reference server's host.
FROM mirror.gcr.io/library/golang:1.27.5-alpine3.24@sha256:73ccbb50bd7aee45389a12248d61e76f144a841429551fd6208201b535b09868
WORKDIR /workspace
COPY go.mod go.mod
COPY go.sum go.sum
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /usr/local/bin/cluster-connection-reference github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1/reference/cmd/cluster-connection-reference \
 && CGO_ENABLED=0 go build -o /usr/local/bin/stubgateway ./test/e2e/connector/stubgateway
WORKDIR /
