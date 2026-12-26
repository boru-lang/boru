package core

import "testing"

// A rollback puts a type table's indexes back into the table. It does not
// put the snapshot in the table's place, which is what these tests hold:
// the modules a registry has loaded mint from the table's counter, and a
// registry given another table would count apart from them.

// TestRestorePutsTheIndexesBackInPlace: the types minted after the
// snapshot are the table's no longer, the ones before it still are, and
// the table and its counter are the ones they were.
func TestRestorePutsTheIndexesBackInPlace(t *testing.T) {
	tt := NewDynamicTypeTable()
	kept := tt.MintType("Kept", TInteger)
	counter := tt.seq

	snap := tt.Clone()
	dropped := tt.MintType("Dropped", TInteger)
	tt.parts["dropped-part"] = true
	tt.byName["Dropped"] = dropped
	tt.MintOwner = "someone-else"

	tt.Restore(snap)

	if tt.LookupByID(IDOf(kept)) != kept {
		t.Error("a type minted before the snapshot is to stay the table's")
	}
	if got := tt.LookupByID(IDOf(dropped)); got != nil {
		t.Errorf("a type minted after the snapshot is still the table's: %v", got)
	}
	if tt.parts["dropped-part"] || tt.byName["Dropped"] != nil {
		t.Error("the name and part indexes are to go back with the identities")
	}
	if tt.MintOwner != OwnerProgram {
		t.Errorf("MintOwner = %q, want it back as the snapshot has it", tt.MintOwner)
	}
	if tt.seq != counter {
		t.Fatal("Restore gave the table another counter: its modules count on the one it had")
	}
}

// TestRestoreGivesNoIdentityOutTwice: the count stays where it stands, so
// the type minted next has an identity no rolled-back type had.
func TestRestoreGivesNoIdentityOutTwice(t *testing.T) {
	tt := NewDynamicTypeTable()
	snap := tt.Clone()
	rolledBack := tt.MintType("RolledBack", TInteger)
	tt.Restore(snap)

	next := tt.MintType("Next", TString)
	if IDOf(next) == IDOf(rolledBack) {
		t.Fatalf("the type minted after a rollback has the identity %s, which a rolled-back type had", IDOf(next))
	}
}

// TestAModuleCountsWithItsImporterAcrossARollback is the defect the
// in-place restore closes. A module's table draws from its importer's
// counter. After the importer rolls back, each mints a type: they are two
// types, with two identities. With the snapshot put in the table's place
// the importer counted on a counter of its own, and the two had one.
func TestAModuleCountsWithItsImporterAcrossARollback(t *testing.T) {
	for _, rewound := range []bool{false, true} {
		program := NewDynamicTypeTable()
		module := NewDynamicTypeTable()
		module.AdoptSeqFrom(program)

		snap := program.Clone()
		program.Restore(snap)
		if rewound {
			program.rewind(snap)
		}

		fromModule := module.MintType("K", TInteger)
		fromProgram := program.MintType("P", TInteger)
		if IDOf(fromModule) == IDOf(fromProgram) {
			t.Errorf("rewound=%v: a module's type and its importer's have one identity, %s", rewound, IDOf(fromModule))
		}
	}
}

// TestRewindPutsTheCountBack: a sandbox's mints are discarded, and the
// type minted after it has the identity it would have had with no sandbox.
func TestRewindPutsTheCountBack(t *testing.T) {
	tt := NewDynamicTypeTable()
	snap := tt.Clone()
	inSandbox := tt.MintType("InSandbox", TInteger)
	tt.Restore(snap)
	tt.rewind(snap)

	after := tt.MintType("After", TInteger)
	if IDOf(after) != IDOf(inSandbox) {
		t.Errorf("after a rewind the next identity is %s, want the sandbox's own first, %s", IDOf(after), IDOf(inSandbox))
	}
}

// TestRestoreAndRewindWithNothingToRestore: no table, no snapshot, and a
// table that has no counter because it has minted nothing.
func TestRestoreAndRewindWithNothingToRestore(t *testing.T) {
	var none *TypeTable
	tt := NewDynamicTypeTable()
	kept := tt.MintType("Kept", TInteger)

	none.Restore(tt.Clone()) // no table to restore
	none.rewind(tt.Clone())
	tt.Restore(nil) // no snapshot to restore from
	tt.rewind(nil)
	if tt.LookupByID(IDOf(kept)) != kept {
		t.Error("a restore from no snapshot changed the table")
	}

	bare := &TypeTable{byID: map[string]*Type{}}
	snap := bare.Clone()
	bare.rewind(snap) // no counter: nothing was minted, and there is no count to put back
	if bare.seq != nil {
		t.Error("rewind gave a table that has minted nothing a counter")
	}
}

// TestAPredicatesSandboxLeavesTheRegistrysTable: the sandbox a predicate
// runs in puts the registry's types back into the registry's own table.
func TestAPredicatesSandboxLeavesTheRegistrysTable(t *testing.T) {
	r := newTestRegistry(t)
	table, counter := r.Types, r.Types.seq
	module := NewDynamicTypeTable()
	module.AdoptSeqFrom(r.Types)

	saved := snapshotPredicateState(r)
	inSandbox := r.Types.MintType("InSandbox", TInteger)
	restorePredicateState(r, saved)

	if r.Types != table || r.Types.seq != counter {
		t.Fatal("a predicate's sandbox gave the registry another type table or counter")
	}
	if got := r.Types.LookupByID(IDOf(inSandbox)); got != nil {
		t.Errorf("a type the sandbox minted is still the registry's: %v", got)
	}
	fromModule := module.MintType("K", TInteger)
	fromProgram := r.Types.MintType("P", TInteger)
	if IDOf(fromModule) == IDOf(fromProgram) {
		t.Errorf("after a predicate ran, a module's type and the program's have one identity, %s", IDOf(fromModule))
	}
	// The sandbox's own mints leave no trace in the identities after it.
	if IDOf(fromModule) != IDOf(inSandbox) {
		t.Errorf("the first identity after the sandbox is %s, want the one its discarded mint had, %s", IDOf(fromModule), IDOf(inSandbox))
	}
}
