module github.com/boru-lang/boru/pure/query/go

go 1.27.0

require (
	github.com/antchfx/xpath v1.3.9
	github.com/boru-lang/boru/check/go v0.0.0
	github.com/boru-lang/boru/core/go v0.0.0
	github.com/boru-lang/boru/parser/go v0.0.0
	github.com/boru-lang/boru/pure/go v0.0.0
	github.com/itchyny/gojq v0.12.20
	github.com/ohler55/ojg v1.28.10
	github.com/tabnas/expr/go v0.6.4
	github.com/tabnas/jsonic/go v0.7.12
)

require (
	github.com/cockroachdb/apd/v3 v3.2.3 // indirect
	github.com/itchyny/timefmt-go v0.1.9 // indirect
	github.com/tabnas/json/go v0.5.21 // indirect
	github.com/tabnas/parser/go v0.12.22 // indirect
)

replace github.com/boru-lang/boru/core/go => ../../../core/go

replace github.com/boru-lang/boru/check/go => ../../../check/go

replace github.com/boru-lang/boru/parser/go => ../../../parser/go

replace github.com/boru-lang/boru/pure/go => ../../../pure/go
