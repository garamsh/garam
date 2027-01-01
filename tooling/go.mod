// The repository's Go tools (#3014). The tool directives every module's
// Makefile runs through `go tool` (tooling/make/go.mk, tooling/Makefile)
// are declared here; go.work makes them every module's. Its go.sum
// records each tool's version and Dependabot's gomod ecosystem
// proposes their bumps. Its one program is skills-catalog/.
module github.com/garamsh/garam/tooling

go 1.27.5

tool (
	github.com/loeffel-io/ls-lint/v2/cmd/ls_lint
	github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen
	github.com/rhysd/actionlint/cmd/actionlint
	golang.org/x/tools/cmd/goimports
	mvdan.cc/sh/v3/cmd/shfmt
)

require (
	github.com/garamsh/garam/lib/skilltext v0.0.0-00010101000000-000000000000
	github.com/stretchr/testify v1.12.1
	go.yaml.in/yaml/v3 v3.0.6
)

require (
	github.com/bmatcuk/doublestar/v4 v4.10.2 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/fatih/color v1.19.0 // indirect
	github.com/garamsh/garam/lib/errorx v0.0.0-00010101000000-000000000000 // indirect
	github.com/getkin/kin-openapi v0.153.0 // indirect
	github.com/go-openapi/jsonpointer v1.0.2 // indirect
	github.com/google/renameio/v2 v2.0.2 // indirect
	github.com/loeffel-io/ls-lint/v2 v2.3.2 // indirect
	github.com/mattn/go-colorable v0.1.14 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/mattn/go-runewidth v0.0.21 // indirect
	github.com/mattn/go-shellwords v1.0.12 // indirect
	github.com/oapi-codegen/oapi-codegen/v2 v2.9.0 // indirect
	github.com/oasdiff/yaml v0.1.3 // indirect
	github.com/oasdiff/yaml3 v0.0.16 // indirect
	github.com/rhysd/actionlint v1.7.12 // indirect
	github.com/robfig/cron/v3 v3.0.1 // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	github.com/theory/jsonpath v0.12.3 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/telemetry v0.0.0-20261209163622-71384a4e5764 // indirect
	golang.org/x/term v0.48.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
	mvdan.cc/editorconfig v0.3.0 // indirect
	mvdan.cc/sh/v3 v3.15.0 // indirect
)

replace (
	github.com/garamsh/garam/lib/errorx => ../lib/errorx
	github.com/garamsh/garam/lib/skilltext => ../lib/skilltext

	// actionlint 1.7.12, the newest release, compiles only against
	// go.yaml.in/yaml/v4's pre-4.0.0 API, while oapi-codegen 2.9.0
	// raises kin-openapi to v0.153.0, which needs v4.0.0. Hold both at
	// the last versions the linter compiles against until actionlint
	// supports v4.0.0; the generated output is the same either way.
	github.com/getkin/kin-openapi => github.com/getkin/kin-openapi v0.152.0
	go.yaml.in/yaml/v4 => go.yaml.in/yaml/v4 v4.0.0-rc.3
)
