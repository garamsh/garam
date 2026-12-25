module github.com/garamsh/garam/lib/versions

go 1.27.4

require (
	github.com/ProtonMail/go-crypto v1.5.2
	github.com/garamsh/garam/lib/errorx v0.0.0-00010101000000-000000000000
	github.com/stretchr/testify v1.12.1
	golang.org/x/mod v0.44.0
)

require (
	github.com/cloudflare/circl v1.6.3 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

replace github.com/garamsh/garam/lib/errorx => ../errorx
