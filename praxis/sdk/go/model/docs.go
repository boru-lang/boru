package model

// docs returns boru:model's one-line export docs, keyed by export name:
// what `describe` shows for each word.
func docs() map[string]string {
	return map[string]string{
		"new": "Construct a system model from a spec Map: `Model.new {src:'…'}` (inline " +
			".jsonic) or `{path:'model.jsonic', base:'model'}` (file). Other spec keys: `args` " +
			"(Map), `dryrun` (Boolean), `order` (List of action names), `watch` ({mod,add,rem}), " +
			"and `actions` (a Map of name → Function, or name → {run:Function, step:'pre'|'post'|'all'}). " +
			"Returns a Model value. Wraps github.com/voxgig/model (Go); the model is resolved via " +
			"aontu unification. All file I/O goes through the boru:io FileOps capability, so an " +
			"in-memory FileOps (tests) runs the whole model with no disk access — but for an " +
			"aontu include (`@\"path\"`), which aontu reads from the disk itself: a source with one " +
			"fails to build (errs) unless the run's file access is unrestricted. A relative include " +
			"is read against the model's base.",
		"run": "Build the model once: `Model.run <Model>` resolves the .jsonic source into one " +
			"unified model (via aontu), runs the registered actions, and returns a result Map " +
			"{ok:Boolean, errs:[String], runlog:[String], model:Map}. Each action Function receives " +
			"the unified model Map; a Boolean result sets ok, a {ok,reload} Map supplies both.",
		"start": "Build once, then watch the source and rebuild on change: `Model.start <Model>` " +
			"returns the initial result Map (same shape as Model.run) and begins watching in the " +
			"background until Model.stop. Watch rebuilds run their boru actions on an isolated fork " +
			"of the registry (taken at start time), so they never race the foreground interpreter.",
		"stop": "Stop watching a model started with Model.start: `Model.stop <Model>`.",
		"model": "The unified model Map after a build: `Model.model <Model>`. Errors if the model " +
			"has not been built yet (call Model.run or Model.start first).",
	}
}

// examples returns boru:model's authored examples, keyed by export name.
// The lifecycle is the API here — make a model from a spec, then build it
// once or watch it — and which word to reach for is not visible in
// signatures that all take a Model, so each word shows its step.
func examples() map[string][]string {
	return map[string][]string{
		"new": {
			`def m (Model.new {src:'service: name: "orders"'})   ;# a model from inline .jsonic source`,
			`def f (Model.new {path:'model/model.jsonic'})        ;# or from a file, its includes read against its directory`,
		},
		"run":   {`(Model.run m) get 'ok'                              ;# build once: the result is {ok errs runlog model}`},
		"model": {`(Model.model m) get 'service'                       ;# the unified model, once a build has run`},
		"start": {`Model.start m                                       ;# build, then rebuild in the background on each change`},
		"stop":  {`Model.stop m                                        ;# end the watch Model.start began`},
	}
}
