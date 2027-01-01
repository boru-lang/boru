module github.com/boru-lang/boru/test/go

go 1.27.0

require (
	github.com/boru-lang/boru/basic/go v0.0.0
	github.com/boru-lang/boru/core/go v0.0.0
	github.com/boru-lang/boru/host/go v0.0.0
	github.com/boru-lang/boru/host/term/go v0.0.0
	github.com/boru-lang/boru/lang/go v0.0.0
	github.com/boru-lang/boru/parser/go v0.0.0
	github.com/boru-lang/boru/praxis/go v0.0.0
	github.com/boru-lang/boru/pure/format/go v0.0.0
	github.com/boru-lang/boru/pure/go v0.0.0
	github.com/boru-lang/boru/pure/query/go v0.0.0
	github.com/boru-lang/boru/test/specfix v0.0.0
	golang.org/x/mod v0.42.0
)

require (
	github.com/antchfx/xpath v1.4.1 // indirect
	github.com/boru-lang/boru/check/go v0.0.0 // indirect
	github.com/boru-lang/boru/praxis/sdk/go v0.0.0 // indirect
	github.com/boru-lang/boru/praxis/sqlite/go v0.0.0 // indirect
	github.com/chzyer/readline v1.5.1 // indirect
	github.com/cockroachdb/apd/v3 v3.2.3 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/itchyny/gojq v0.12.21 // indirect
	github.com/itchyny/timefmt-go v0.1.9 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.2.2 // indirect
	github.com/ohler55/ojg v1.28.10 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/rjrodger/aontu/go v0.1.6 // indirect
	github.com/tabnas/abnf/go v0.5.1 // indirect
	github.com/tabnas/bnf/go v0.1.33 // indirect
	github.com/tabnas/csv/go v0.6.11 // indirect
	github.com/tabnas/directive/go v0.5.13 // indirect
	github.com/tabnas/expr/go v0.6.4 // indirect
	github.com/tabnas/feed/go v0.6.21 // indirect
	github.com/tabnas/hoover/go v0.3.15 // indirect
	github.com/tabnas/ini/go v0.5.24 // indirect
	github.com/tabnas/json/go v0.5.21 // indirect
	github.com/tabnas/json5/go v0.5.20 // indirect
	github.com/tabnas/jsonc/go v0.5.18 // indirect
	github.com/tabnas/jsonic/go v0.7.12 // indirect
	github.com/tabnas/markdown/go v0.7.15 // indirect
	github.com/tabnas/multisource/go v0.7.0 // indirect
	github.com/tabnas/parser/go v0.12.22 // indirect
	github.com/tabnas/path/go v0.3.13 // indirect
	github.com/tabnas/toml/go v0.5.23 // indirect
	github.com/tabnas/xml/go v0.7.20 // indirect
	github.com/tabnas/yaml/go v0.5.35 // indirect
	github.com/tabnas/zon/go v0.5.20 // indirect
	github.com/voxgig/model/go v0.1.3-0.20260622172642-ee04212555c1 // indirect
	github.com/voxgig/struct/go v0.1.2 // indirect
	github.com/voxgig/udk/go v0.1.2 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/term v0.48.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	modernc.org/sqlite v1.64.0 // indirect
)

replace github.com/boru-lang/boru/basic/go => ../../basic/go

replace github.com/boru-lang/boru/lang/go => ../../lang/go

replace github.com/boru-lang/boru/parser/go => ../../parser/go

replace github.com/boru-lang/boru/pure/go => ../../pure/go

replace github.com/boru-lang/boru/pure/format/go => ../../pure/format/go

replace github.com/boru-lang/boru/test/specfix => ../specfix

replace github.com/boru-lang/boru/core/go => ../../core/go

replace github.com/boru-lang/boru/check/go => ../../check/go

replace github.com/boru-lang/boru/pure/query/go => ../../pure/query/go

replace github.com/boru-lang/boru/praxis/go => ../../praxis/go

replace github.com/boru-lang/boru/praxis/sdk/go => ../../praxis/sdk/go

replace github.com/boru-lang/boru/praxis/sqlite/go => ../../praxis/sqlite/go

replace github.com/boru-lang/boru/host/go => ../../host/go

replace github.com/boru-lang/boru/host/term/go => ../../host/term/go
