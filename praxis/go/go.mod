module github.com/boru-lang/boru/praxis/go

go 1.27.0

require (
	github.com/boru-lang/boru/basic/go v0.0.0
	github.com/boru-lang/boru/check/go v0.0.0
	github.com/boru-lang/boru/core/go v0.0.0
	github.com/boru-lang/boru/parser/go v0.0.0
	github.com/boru-lang/boru/pure/format/go v0.0.0
	github.com/boru-lang/boru/pure/go v0.0.0
	github.com/fsnotify/fsnotify v1.10.1
	github.com/tabnas/jsonic/go v0.7.12
	github.com/tabnas/multisource/go v0.7.0
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
	golang.org/x/text v0.44.0
)

require (
	github.com/cockroachdb/apd/v3 v3.2.3 // indirect
	github.com/tabnas/csv/go v0.6.11 // indirect
	github.com/tabnas/directive/go v0.5.13 // indirect
	github.com/tabnas/feed/go v0.6.21 // indirect
	github.com/tabnas/hoover/go v0.3.15 // indirect
	github.com/tabnas/ini/go v0.5.24 // indirect
	github.com/tabnas/json/go v0.5.21 // indirect
	github.com/tabnas/json5/go v0.5.20 // indirect
	github.com/tabnas/jsonc/go v0.5.18 // indirect
	github.com/tabnas/markdown/go v0.7.15 // indirect
	github.com/tabnas/parser/go v0.12.22 // indirect
	github.com/tabnas/toml/go v0.5.23 // indirect
	github.com/tabnas/xml/go v0.7.20 // indirect
	github.com/tabnas/yaml/go v0.5.35 // indirect
	github.com/tabnas/zon/go v0.5.20 // indirect
)

replace github.com/boru-lang/boru/core/go => ../../core/go

replace github.com/boru-lang/boru/parser/go => ../../parser/go

replace github.com/boru-lang/boru/pure/go => ../../pure/go

replace github.com/boru-lang/boru/basic/go => ../../basic/go

replace github.com/boru-lang/boru/check/go => ../../check/go

replace github.com/boru-lang/boru/pure/format/go => ../../pure/format/go
