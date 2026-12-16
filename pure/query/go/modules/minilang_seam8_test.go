package modules

import (
	core "github.com/boru-lang/boru/core/go"
	"testing"
)

// (The micron grammar-map / grammar-builder / finalize seams died with the
// MiniLang.micron tombstone — the +m literal grammar is fixed to the
// builtin Micron leaves; TestMiniCovMicronTombstone pins the frozen
// surface.)

// TestW8MicronHandlerSrcError drives miniMicronHandler's src compile failure.
func TestW8MicronHandlerSrcError(t *testing.T) {
	r := testRegistry(t)
	if _, err := testMiniLang(t, MiniLangHost{}).micronHandler([]core.Value{core.NewTypeLiteral(core.TString)}, nil, nil, r); err == nil {
		t.Error("micron handler: a non-concrete src should error")
	}
}
