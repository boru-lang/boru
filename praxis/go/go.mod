module github.com/boru-lang/boru/praxis/go

go 1.27.0

require (
	github.com/boru-lang/boru/parser/go v0.0.0
	github.com/fsnotify/fsnotify v1.10.1
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
)

require (
	github.com/boru-lang/boru/core/go v0.0.0 // indirect
	github.com/cockroachdb/apd/v3 v3.2.3 // indirect
	github.com/tabnas/json/go v0.5.21 // indirect
	github.com/tabnas/jsonic/go v0.7.12 // indirect
	github.com/tabnas/parser/go v0.12.22 // indirect
)

replace github.com/boru-lang/boru/core/go => ../../core/go

replace github.com/boru-lang/boru/parser/go => ../../parser/go
