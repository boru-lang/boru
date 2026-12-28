module github.com/boru-lang/boru/praxis/sqlite/go

go 1.27.0

require (
	github.com/boru-lang/boru/basic/go v0.0.0
	github.com/boru-lang/boru/core/go v0.0.0
	github.com/boru-lang/boru/parser/go v0.0.0
	github.com/boru-lang/boru/praxis/go v0.0.0
	github.com/boru-lang/boru/pure/go v0.0.0
	modernc.org/sqlite v1.64.0
)

require (
	github.com/boru-lang/boru/check/go v0.0.0 // indirect
	github.com/cockroachdb/apd/v3 v3.2.3 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.2.2 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/tabnas/json/go v0.5.21 // indirect
	github.com/tabnas/jsonic/go v0.7.12 // indirect
	github.com/tabnas/parser/go v0.12.22 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/term v0.48.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

replace github.com/boru-lang/boru/core/go => ../../../core/go

replace github.com/boru-lang/boru/praxis/go => ../../../praxis/go

replace github.com/boru-lang/boru/basic/go => ../../../basic/go

replace github.com/boru-lang/boru/check/go => ../../../check/go

replace github.com/boru-lang/boru/parser/go => ../../../parser/go

replace github.com/boru-lang/boru/pure/go => ../../../pure/go

replace github.com/boru-lang/boru/pure/format/go => ../../../pure/format/go
