module github.com/boru-lang/boru/pure/format/go

go 1.27.0

require (
	github.com/boru-lang/boru/check/go v0.0.0
	github.com/boru-lang/boru/core/go v0.0.0
	github.com/boru-lang/boru/parser/go v0.0.0
	github.com/boru-lang/boru/pure/go v0.0.0
	github.com/tabnas/abnf/go v0.5.1
	github.com/tabnas/csv/go v0.6.11
	github.com/tabnas/feed/go v0.6.21
	github.com/tabnas/ini/go v0.5.24
	github.com/tabnas/json/go v0.5.21
	github.com/tabnas/json5/go v0.5.20
	github.com/tabnas/jsonc/go v0.5.18
	github.com/tabnas/jsonic/go v0.7.12
	github.com/tabnas/markdown/go v0.7.15
	github.com/tabnas/multisource/go v0.7.0
	github.com/tabnas/parser/go v0.12.22
	github.com/tabnas/toml/go v0.5.23
	github.com/tabnas/xml/go v0.7.20
	github.com/tabnas/yaml/go v0.5.34
	github.com/tabnas/zon/go v0.5.20
	golang.org/x/text v0.44.0
)

require (
	github.com/cockroachdb/apd/v3 v3.2.3 // indirect
	github.com/tabnas/bnf/go v0.1.33 // indirect
	github.com/tabnas/directive/go v0.5.13 // indirect
	github.com/tabnas/hoover/go v0.3.15 // indirect
)

replace github.com/boru-lang/boru/core/go => ../../../core/go

replace github.com/boru-lang/boru/check/go => ../../../check/go

replace github.com/boru-lang/boru/parser/go => ../../../parser/go

replace github.com/boru-lang/boru/pure/go => ../../../pure/go
