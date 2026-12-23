package tui

import (
	"unicode"

	core "github.com/boru-lang/boru/core/go"
)

// The Tier-2 pure words of design/TUI.0.md §3: nine widget constructors
// (data in, data out — every one TSV-testable by equality), the style
// merge, the input edit fold, the focusable walk, and the quit marker.
// Nothing here touches a terminal; the trees they build are plain
// sendable data the P2 renderer consumes.

// buildWidget assembles a widget map: the canonical fields in canonical
// order, then any options overlaid (known keys replace in place, extra
// keys — size/style/id/… — append).
func buildWidget(kind string, fields []string, values []core.Value, opts core.Value, word string, r *core.Registry) ([]core.Value, error) {
	m := core.NewOrderedMap()
	m.Set("w", core.NewString(kind))
	for i, f := range fields {
		m.Set(f, values[i])
	}
	if opts.Data() != nil {
		om, err := core.RequireConcreteMap(opts, word)
		if err != nil {
			return nil, r.BoruError("tui_error", word+": options must be a Map", word)
		}
		for _, k := range om.Keys() {
			if k == "w" {
				return nil, r.BoruError("tui_error",
					word+": w is reserved (the constructor sets the widget kind)", word)
			}
			v, _ := om.Get(k)
			m.Set(k, v)
		}
	}
	return []core.Value{core.NewMap(m)}, nil
}

// optsArg returns the optional trailing options map (a zero Value when
// the short arity was used).
func optsArg(args []core.Value, at int) core.Value {
	if len(args) > at {
		return args[at]
	}
	return core.Value{}
}

func tuiTextHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	s, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("tui_error", "text: expected a String", "text")
	}
	return buildWidget("text", []string{"text", "wrap"},
		[]core.Value{core.NewString(s), core.NewString("truncate")},
		optsArg(args, 1), "text", r)
}

func tuiRowsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if _, err := core.RequireConcreteList(args[0], "rows"); err != nil {
		return nil, r.BoruError("tui_error", "rows: children must be a List", "rows")
	}
	return buildWidget("rows", []string{"children", "gap"},
		[]core.Value{args[0], core.NewInteger(0)},
		optsArg(args, 1), "rows", r)
}

func tuiColsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if _, err := core.RequireConcreteList(args[0], "cols"); err != nil {
		return nil, r.BoruError("tui_error", "cols: children must be a List", "cols")
	}
	return buildWidget("cols", []string{"children", "gap"},
		[]core.Value{args[0], core.NewInteger(0)},
		optsArg(args, 1), "cols", r)
}

func tuiBoxHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if _, err := core.RequireConcreteMap(args[0], "box"); err != nil {
		return nil, r.BoruError("tui_error", "box: child must be a widget Map", "box")
	}
	return buildWidget("box", []string{"child", "title", "border"},
		[]core.Value{args[0], core.NewString(""), core.NewString("line")},
		optsArg(args, 1), "box", r)
}

func tuiListViewHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if _, err := core.RequireConcreteList(args[0], "list-view"); err != nil {
		return nil, r.BoruError("tui_error", "list-view: items must be a List", "list-view")
	}
	return buildWidget("list-view", []string{"items", "cursor"},
		[]core.Value{args[0], core.NewInteger(0)},
		optsArg(args, 1), "list-view", r)
}

func tuiTableHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if _, err := core.RequireConcreteList(args[0], "table"); err != nil {
		return nil, r.BoruError("tui_error", "table: columns must be a List", "table")
	}
	if _, err := core.RequireConcreteList(args[1], "table"); err != nil {
		return nil, r.BoruError("tui_error", "table: rows must be a List", "table")
	}
	return buildWidget("table", []string{"columns", "rows", "cursor"},
		[]core.Value{args[0], args[1], core.NewInteger(0)},
		optsArg(args, 2), "table", r)
}

func tuiInputHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	s, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("tui_error", "input: expected a String value", "input")
	}
	return buildWidget("input", []string{"value", "cursor", "placeholder", "focus"},
		[]core.Value{core.NewString(s), core.NewInteger(int64(len([]rune(s)))),
			core.NewString(""), core.NewBoolean(false)},
		optsArg(args, 1), "input", r)
}

func tuiViewportHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if _, err := core.RequireConcreteMap(args[0], "viewport"); err != nil {
		return nil, r.BoruError("tui_error", "viewport: child must be a widget Map", "viewport")
	}
	offset := core.NewList([]core.Value{core.NewInteger(0), core.NewInteger(0)})
	return buildWidget("viewport", []string{"child", "offset"},
		[]core.Value{args[0], offset},
		optsArg(args, 1), "viewport", r)
}

func tuiSpacerHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	m := core.NewOrderedMap()
	m.Set("w", core.NewString("spacer"))
	return []core.Value{core.NewMap(m)}, nil
}

// tuiStyleHandler merges overrides over a base style map (§3.3 sugar).
func tuiStyleHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	base, err := core.RequireConcreteMap(args[0], "style")
	if err != nil {
		return nil, r.BoruError("tui_error", "style: base must be a Map", "style")
	}
	over, err := core.RequireConcreteMap(args[1], "style")
	if err != nil {
		return nil, r.BoruError("tui_error", "style: overrides must be a Map", "style")
	}
	m := core.NewOrderedMap()
	for _, k := range base.Keys() {
		v, _ := base.Get(k)
		m.Set(k, v)
	}
	for _, k := range over.Keys() {
		v, _ := over.Get(k)
		m.Set(k, v)
	}
	return []core.Value{core.NewMap(m)}, nil
}

// tuiQuitHandler wraps the final state in the quit marker (§2.5): a
// plain map keyed with the @-metadata convention.
func tuiQuitHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	m := core.NewOrderedMap()
	m.Set("@quit", args[0])
	return []core.Value{core.NewMap(m)}, nil
}

// isQuitMarker unwraps a quit marker's payload.
func isQuitMarker(v core.Value) (core.Value, bool) {
	mp, _ := core.AsMap(v)
	if mp == nil {
		return core.Value{}, false
	}
	payload, ok := mp.Get("@quit")
	return payload, ok
}

// ---- the edit fold (§3.4) ----

// tuiEditHandler folds one key event into an input widget map: the
// standard line-editing moves, value and cursor both rune-indexed.
func tuiEditHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	in, err := core.RequireConcreteMap(args[0], "edit")
	if err != nil {
		return nil, r.BoruError("tui_error", "edit: expected an input widget Map", "edit")
	}
	ev, err := core.RequireConcreteMap(args[1], "edit")
	if err != nil {
		return nil, r.BoruError("tui_error", "edit: expected a key event Map", "edit")
	}
	value := ""
	if v, ok := in.Get("value"); ok {
		if s, sErr := v.AsConcreteString(); sErr == nil {
			value = s
		}
	}
	runes := []rune(value)
	cursor := len(runes)
	if v, ok := in.Get("cursor"); ok {
		if n, nErr := v.AsConcreteInteger(); nErr == nil {
			cursor = int(n)
		}
	}
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(runes) {
		cursor = len(runes)
	}

	key := ""
	if v, ok := ev.Get("key"); ok {
		key, _ = v.AsConcreteString()
	}
	char := ""
	if v, ok := ev.Get("char"); ok {
		char, _ = v.AsConcreteString()
	}
	ctrl := false
	if v, ok := ev.Get("mods"); ok {
		if l, lErr := core.RequireConcreteList(v, "edit"); lErr == nil {
			for i := 0; i < l.Len(); i++ {
				el := l.Get(i)
				if s, sErr := el.AsConcreteString(); sErr == nil && (s == "ctrl" || s == "alt") {
					ctrl = true
				}
			}
		}
	}

	switch {
	case key == "left":
		if cursor > 0 {
			cursor--
		}
	case key == "right":
		if cursor < len(runes) {
			cursor++
		}
	case key == "home":
		cursor = 0
	case key == "end":
		cursor = len(runes)
	case key == "backspace":
		if cursor > 0 {
			runes = append(runes[:cursor-1], runes[cursor:]...)
			cursor--
		}
	case key == "delete":
		if cursor < len(runes) {
			runes = append(runes[:cursor], runes[cursor+1:]...)
		}
	case char != "" && !ctrl && printableChar(char):
		ins := []rune(char)
		tail := append([]rune{}, runes[cursor:]...)
		runes = append(append(runes[:cursor], ins...), tail...)
		cursor += len(ins)
	default:
		// navigation/function keys and chords leave the input unchanged
	}

	out := core.NewOrderedMap()
	for _, k := range in.Keys() {
		v, _ := in.Get(k)
		out.Set(k, v)
	}
	out.Set("value", core.NewString(string(runes)))
	out.Set("cursor", core.NewInteger(int64(cursor)))
	return []core.Value{core.NewMap(out)}, nil
}

func printableChar(s string) bool {
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// ---- the focusable walk (§3.4) ----

func tuiFocusableHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if _, err := core.RequireConcreteMap(args[0], "focusable"); err != nil {
		return nil, r.BoruError("tui_error", "focusable: expected a widget tree Map", "focusable")
	}
	var ids []core.Value
	var w core.ValueWalk
	collectFocusable(&w, args[0], &ids)
	if w.Over() {
		return nil, core.ValueTooDeep("Tui.focusable")
	}
	return []core.Value{core.NewList(ids)}, nil
}

// collectFocusable gathers the ids of the widgets in the tree v, in tree
// order, on the walk w: a widget's child is a level below it, and so is its
// children list, each child a level below that. A tree nested past
// core.MaxValueDepth, or one that holds itself, stops the walk (NUR535).
func collectFocusable(w *core.ValueWalk, v core.Value, ids *[]core.Value) {
	mp, _ := core.AsMap(v)
	if mp == nil {
		return
	}
	if idv, ok := mp.Get("id"); ok {
		if s, err := idv.AsConcreteString(); err == nil {
			*ids = append(*ids, core.NewString(s))
		}
	}
	if child, ok := mp.Get("child"); ok {
		collectFocusableIn(w, child, ids)
	}
	if children, ok := mp.Get("children"); ok {
		if l, err := core.RequireConcreteList(children, "focusable"); err == nil && w.Enter() {
			for i := 0; i < l.Len(); i++ {
				collectFocusableIn(w, l.Get(i), ids)
			}
			w.Leave()
		}
	}
}

// collectFocusableIn is collectFocusable over a widget a level down.
func collectFocusableIn(w *core.ValueWalk, v core.Value, ids *[]core.Value) {
	if !w.Enter() {
		return
	}
	collectFocusable(w, v, ids)
	w.Leave()
}

// tuiWidgetNatives lists the Tier-2 pure words.
func tuiWidgetNatives() []core.NativeFunc {
	T := func(ts ...*core.Type) []*core.Type { return ts }
	two := func(name string, h core.Handler, first *core.Type) core.NativeFunc {
		return core.NativeFunc{Name: name, Signatures: []core.Signature{
			{Args: T(first, core.TMap), Impl: core.Go(h), Returns: T(core.TMap), BarrierPos: -1},
			{Args: T(first), Impl: core.Go(h), Returns: T(core.TMap), BarrierPos: -1},
		}}
	}
	return []core.NativeFunc{
		two("text", tuiTextHandler, core.TString),
		two("rows", tuiRowsHandler, core.TList),
		two("cols", tuiColsHandler, core.TList),
		two("box", tuiBoxHandler, core.TMap),
		two("list-view", tuiListViewHandler, core.TList),
		two("input", tuiInputHandler, core.TString),
		two("viewport", tuiViewportHandler, core.TMap),
		{Name: "table", Signatures: []core.Signature{
			{Args: T(core.TList, core.TList, core.TMap), Impl: core.Go(tuiTableHandler), Returns: T(core.TMap), BarrierPos: -1},
			{Args: T(core.TList, core.TList), Impl: core.Go(tuiTableHandler), Returns: T(core.TMap), BarrierPos: -1},
		}},
		{Name: "spacer", Signatures: []core.Signature{
			{Args: T(), Impl: core.Go(tuiSpacerHandler), Returns: T(core.TMap), BarrierPos: 0},
		}},
		{Name: "style", Signatures: []core.Signature{
			{Args: T(core.TMap, core.TMap), Impl: core.Go(tuiStyleHandler), Returns: T(core.TMap), BarrierPos: -1},
		}},
		{Name: "edit", Signatures: []core.Signature{
			{Args: T(core.TMap, core.TMap), Impl: core.Go(tuiEditHandler), Returns: T(core.TMap), BarrierPos: -1},
		}},
		{Name: "focusable", Signatures: []core.Signature{
			{Args: T(core.TMap), Impl: core.Go(tuiFocusableHandler), Returns: T(core.TList), BarrierPos: -1},
		}},
		{Name: "quit", Signatures: []core.Signature{
			{Args: T(core.TAny), Impl: core.Go(tuiQuitHandler), Returns: T(core.TMap), BarrierPos: -1},
		}},
	}
}
