module github.com/garamsh/garam/lib/space

go 1.27.5

replace (
	github.com/garamsh/garam/lib/errorx => ../errorx
	github.com/garamsh/garam/lib/task => ../task
)

require (
	github.com/garamsh/garam/lib/errorx v0.0.0-00010101000000-000000000000
	github.com/garamsh/garam/lib/task v0.0.0-00010101000000-000000000000
	github.com/stretchr/testify v1.12.1
)

require go.yaml.in/yaml/v3 v3.0.6 // indirect
