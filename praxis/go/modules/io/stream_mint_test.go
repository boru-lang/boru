package io

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestW4StreamKindMint(t *testing.T) {
	sk := mintStreamKind(core.NewDynamicTypeTable())
	if sk == nil || sk.Name() != "StreamKind" {
		t.Fatalf("NewStreamKind = %v", sk)
	}
	if !addrOf(core.NewAtom("stdout")).Is(sk) || !addrOf(core.NewAtom("stdin")).Is(sk) || !addrOf(core.NewAtom("stderr")).Is(sk) {
		t.Error("standard stream atoms should inhabit StreamKind")
	}
	if addrOf(core.NewAtom("other")).Is(sk) || addrOf(core.NewString("stdout")).Is(sk) {
		t.Error("non-stream values must not inhabit StreamKind")
	}
}
