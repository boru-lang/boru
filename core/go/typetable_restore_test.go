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
	program := NewDynamicTypeTable()
	module := NewDynamicTypeTable()
	module.AdoptSeqFrom(program)

	snap := program.Clone()
	program.Restore(snap)

	fromModule := module.MintType("K", TInteger)
	fromProgram := program.MintType("P", TInteger)
	if IDOf(fromModule) == IDOf(fromProgram) {
		t.Errorf("a module's type and its importer's have one identity, %s", IDOf(fromModule))
	}
}

// TestARollbackLeavesTheCountToTheTablesThatShareIt: a table that shares
// the counter mints while another is between its snapshot and its
// restore, as a fork's maker does while a predicate runs on the fork. The
// type so minted stands, so the restore does not put the count back: the
// next type has an identity of its own.
func TestARollbackLeavesTheCountToTheTablesThatShareIt(t *testing.T) {
	maker := NewDynamicTypeTable()
	fork := maker.CloneDynamic()

	snap := fork.Clone()
	first := maker.MintType("First", TInteger)
	fork.Restore(snap)

	second := maker.MintType("Second", TInteger)
	if IDOf(first) == IDOf(second) {
		t.Fatalf("two types the maker holds have one identity, %s: the fork's rollback put the shared count back", IDOf(first))
	}
	if maker.LookupByID(IDOf(first)) != first {
		t.Error("the fork's rollback took a type from its maker's table")
	}
}

// TestRestoreWithNothingToRestore: no table, and no snapshot.
func TestRestoreWithNothingToRestore(t *testing.T) {
	var none *TypeTable
	tt := NewDynamicTypeTable()
	kept := tt.MintType("Kept", TInteger)

	none.Restore(tt.Clone()) // no table to restore
	tt.Restore(nil)          // no snapshot to restore from
	if tt.LookupByID(IDOf(kept)) != kept {
		t.Error("a restore from no snapshot changed the table")
	}
}

// TestACloneCountsOnFromItsTable: a clone has a counter of its own, which
// starts where the table's stands; a clone of a table that has minted
// nothing, and so has no counter, starts from nothing.
func TestACloneCountsOnFromItsTable(t *testing.T) {
	tt := NewDynamicTypeTable()
	last := tt.MintType("Last", TInteger)
	clone := tt.Clone()
	if clone.seq == tt.seq {
		t.Fatal("a clone shares its table's counter")
	}
	if next := clone.MintType("Next", TInteger); IDOf(next) == IDOf(last) {
		t.Errorf("a clone's first mint has the identity of its table's last, %s", IDOf(next))
	}

	bare := &TypeTable{byID: map[string]*Type{}, byName: map[string]*Type{}, parts: map[string]bool{}}
	if c := bare.Clone(); c.seq == nil || c.seq.Load() != 0 {
		t.Error("a clone of a table with no counter is to count from nothing")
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
	// The identity the sandbox's own mint had is not given out again.
	if IDOf(fromModule) == IDOf(inSandbox) || IDOf(fromProgram) == IDOf(inSandbox) {
		t.Errorf("a type minted after the sandbox has the identity %s, which a type minted in it had", IDOf(inSandbox))
	}
}

// TestAPredicateOnAForkLeavesItsMakersCount is the sandbox on a fork that
// runs beside its maker: the maker mints while the fork's predicate runs,
// and again after it. The two types have two identities.
func TestAPredicateOnAForkLeavesItsMakersCount(t *testing.T) {
	maker := newTestRegistry(t)
	fork := maker.ForkConcurrent()

	saved := snapshotPredicateState(fork)
	first := maker.Types.MintType("First", TInteger)
	restorePredicateState(fork, saved)

	second := maker.Types.MintType("Second", TInteger)
	if IDOf(first) == IDOf(second) {
		t.Fatalf("after a predicate ran on a fork, two of its maker's types have one identity, %s", IDOf(first))
	}
}
