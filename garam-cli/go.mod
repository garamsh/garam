module github.com/garamsh/garam/garam-cli

go 1.27.4

require (
	github.com/garamsh/garam/lib/errorx v0.0.0-00010101000000-000000000000
	github.com/garamsh/garam/lib/grn v0.0.0-00010101000000-000000000000
	github.com/garamsh/garam/lib/platform-sdk-go v0.0.0-00010101000000-000000000000
	github.com/garamsh/garam/lib/session v0.0.0-00010101000000-000000000000
	github.com/google/uuid v1.6.0
	github.com/spf13/cobra v1.10.2
	github.com/stretchr/testify v1.12.1
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/apapsch/go-jsonmerge/v2 v2.0.0 // indirect
	github.com/go-jose/go-jose/v4 v4.1.9 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/kr/pretty v0.3.1 // indirect
	github.com/oapi-codegen/runtime v1.10.0 // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	github.com/spf13/pflag v1.1.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/sys v0.51.0 // indirect
	gopkg.in/check.v1 v1.0.0-20201130134442-10cb98267c6c // indirect
)

replace (
	github.com/garamsh/garam/lib/errorx => ../lib/errorx
	github.com/garamsh/garam/lib/grn => ../lib/grn
	github.com/garamsh/garam/lib/platform-sdk-go => ../lib/platform-sdk-go
	github.com/garamsh/garam/lib/session => ../lib/session
)
