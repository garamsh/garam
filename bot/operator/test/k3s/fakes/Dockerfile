# The test's stand-ins (main.go), built from the commit under test for that run alone. The base is the
# peers image's, by the same digest.
FROM mirror.gcr.io/library/golang:1.27.5-alpine3.24@sha256:73ccbb50bd7aee45389a12248d61e76f144a841429551fd6208201b535b09868 AS build
WORKDIR /src
COPY main.go .
RUN CGO_ENABLED=0 go build -o /fakes main.go

FROM scratch
COPY --from=build /fakes /fakes
ENTRYPOINT ["/fakes"]
