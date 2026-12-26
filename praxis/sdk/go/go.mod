module github.com/boru-lang/boru/praxis/sdk/go

go 1.27.0

require (
	github.com/boru-lang/boru/basic/go v0.0.0
	github.com/boru-lang/boru/check/go v0.0.0
	github.com/boru-lang/boru/core/go v0.0.0
	github.com/boru-lang/boru/parser/go v0.0.0
	github.com/boru-lang/boru/praxis/go v0.0.0
	github.com/boru-lang/boru/pure/go v0.0.0
	github.com/rjrodger/aontu/go v0.1.6
	github.com/voxgig/model/go v0.1.3-0.20260622172642-ee04212555c1
	github.com/voxgig/udk/go v0.1.2
)

require (
	github.com/cockroachdb/apd/v3 v3.2.3 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/tabnas/directive/go v0.5.13 // indirect
	github.com/tabnas/expr/go v0.6.4 // indirect
	github.com/tabnas/json/go v0.5.21 // indirect
	github.com/tabnas/jsonic/go v0.7.12 // indirect
	github.com/tabnas/multisource/go v0.7.0 // indirect
	github.com/tabnas/parser/go v0.12.22 // indirect
	github.com/tabnas/path/go v0.3.13 // indirect
	github.com/voxgig/struct/go v0.1.2 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/term v0.49.0 // indirect
)

replace github.com/boru-lang/boru/core/go => ../../../core/go

replace github.com/boru-lang/boru/praxis/go => ../../../praxis/go

replace github.com/boru-lang/boru/basic/go => ../../../basic/go

replace github.com/boru-lang/boru/check/go => ../../../check/go

replace github.com/boru-lang/boru/parser/go => ../../../parser/go

replace github.com/boru-lang/boru/pure/go => ../../../pure/go

replace github.com/boru-lang/boru/pure/format/go => ../../../pure/format/go
