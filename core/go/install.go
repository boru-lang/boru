package core

import "fmt"

// A registry is built from sets of words. A set is installed with Install,
// which runs the set's install function once per registry: a set installs
// the sets it builds on through Install as well, so a host may name the sets
// it wants in any order, and name one twice.
//
// Some registration needs every set in place first: def's keyword forms
// mirror the constructors' signatures, and the scalar defaults attach to the
// arithmetic words. Each such step is a finishing step (AddFinisher). It runs
// when the registry is marked ready, after every set installed by then, and
// again after each set installed later, so it finds the words it works on
// whatever order the sets came in.

// finisher is a finishing step: its name and the function that runs it.
type finisher struct {
	name string
	run  func(*Registry) error
}

// Install installs the set of words called name on the registry by running
// install, the first time the name is installed. A later Install of the
// name does nothing and returns nil. The name is recorded before install
// runs, so two sets that install each other end.
//
// An error install returns is recorded with the registry's registration
// errors (Err) and returned. A set installed after the registry is marked
// ready is followed by the finishing steps, so they reach the words it
// added.
func (r *Registry) Install(name string, install func(*Registry) error) error {
	if r.installed[name] {
		return nil
	}
	if r.installed == nil {
		r.installed = make(map[string]bool)
	}
	r.installed[name] = true
	if err := install(r); err != nil {
		err = fmt.Errorf("install %s: %w", name, err)
		r.errs = append(r.errs, err)
		return err
	}
	if r.ready {
		return r.finish()
	}
	return nil
}

// Installed reports whether the set of words called name has been installed
// on the registry.
func (r *Registry) Installed(name string) bool {
	return r != nil && r.installed[name]
}

// AddFinisher adds the finishing step called name. finish runs when the
// registry is marked ready, and again after each set installed later, so it
// runs on a registry it has already finished: it keeps its own record of
// what it has done, and does only what is new. Adding a name already added
// does nothing. A step added after the registry is ready runs at once.
//
// An error finish returns is recorded with the registry's registration
// errors (Err).
func (r *Registry) AddFinisher(name string, finish func(*Registry) error) {
	for i := range r.finishers {
		if r.finishers[i].name == name {
			return
		}
	}
	r.finishers = append(r.finishers, finisher{name: name, run: finish})
	if r.ready {
		_ = r.runFinisher(len(r.finishers) - 1)
	}
}

// finish runs every finishing step, in the order they were added, and
// returns the first error one of them returned.
func (r *Registry) finish() error {
	var first error
	for i := 0; i < len(r.finishers); i++ {
		if err := r.runFinisher(i); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// runFinisher runs the i-th finishing step, recording its error.
func (r *Registry) runFinisher(i int) error {
	f := r.finishers[i]
	if err := f.run(r); err != nil {
		err = fmt.Errorf("finish %s: %w", f.name, err)
		r.errs = append(r.errs, err)
		return err
	}
	return nil
}
