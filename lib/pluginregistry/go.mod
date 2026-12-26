module github.com/garamsh/garam/lib/pluginregistry

go 1.27.4

replace github.com/garamsh/garam/bot/api => ../../bot/api

require (
	github.com/garamsh/garam/bot/api v0.0.0-00010101000000-000000000000
	github.com/opencontainers/go-digest v1.0.0
	github.com/opencontainers/image-spec v1.1.1
	github.com/stretchr/testify v1.12.1
	golang.org/x/sync v0.25.0
	oras.land/oras-go/v2 v2.7.1
)

require go.yaml.in/yaml/v3 v3.0.6 // indirect
