package sdk

import (
	"fmt"
	"strings"
	"testing"

	udk "github.com/voxgig/udk/go"
)

// The words as a program reaches them, on a registry built the way the
// language builds its own (helpers_test.go): the entity words over an
// Entity value, with an options map and without one, and over a table;
// prepare and direct through boru:net with this package's API words
// (NetWords); and an SDK a host plants with SetSDK.

// recCall is one thing an SDK was asked: an entity's op with its request,
// or prepare or direct with the fetch arguments.
type recCall struct {
	entity, op string
	req        map[string]any
}

func (c recCall) String() string { return fmt.Sprintf("%s %s %v", c.entity, c.op, c.req) }

// recSDK is an SDK a host plants (SetSDK) that records what the words ask
// of it.
type recSDK struct{ asked []recCall }

func (s *recSDK) Entity(name string, _ map[string]any) udk.UniversalEntity {
	return &recEntity{sdk: s, name: name}
}

func (s *recSDK) Prepare(args map[string]any) (map[string]any, error) {
	s.asked = append(s.asked, recCall{op: "prepare", req: args})
	return map[string]any{"method": args["method"], "url": "http://example.test/probes"}, nil
}

func (s *recSDK) Direct(args map[string]any) (map[string]any, error) {
	s.asked = append(s.asked, recCall{op: "direct", req: args})
	return map[string]any{"ok": true, "status": 200}, nil
}

// recEntity is one of recSDK's entities: each op records its request and
// answers it back (no request is an empty one), but list, which answers
// two rows — one a udk entity, as
// udk's own SDK answers its rows, whose data the words read, and one a
// plain map.
type recEntity struct {
	sdk  *recSDK
	name string
}

func (e *recEntity) GetName() string  { return e.name }
func (e *recEntity) Make() udk.Entity { return e }
func (e *recEntity) Data(...any) any  { return nil }
func (e *recEntity) Match(...any) any { return nil }

func (e *recEntity) ask(op string, req map[string]any) (any, error) {
	e.sdk.asked = append(e.sdk.asked, recCall{entity: e.name, op: op, req: req})
	return req, nil
}

func (e *recEntity) Load(req, _ map[string]any) (any, error)   { return e.ask("load", req) }
func (e *recEntity) Create(req, _ map[string]any) (any, error) { return e.ask("create", req) }
func (e *recEntity) Update(req, _ map[string]any) (any, error) { return e.ask("update", req) }
func (e *recEntity) Remove(req, _ map[string]any) (any, error) { return e.ask("remove", req) }

func (e *recEntity) List(req, _ map[string]any) (any, error) {
	_, _ = e.ask("list", req)
	return []any{&recRow{data: map[string]any{"id": "one"}}, map[string]any{"id": "two"}}, nil
}

// recRow is a row as udk answers one: an entity holding its data.
type recRow struct{ data map[string]any }

func (r *recRow) GetName() string  { return "probe" }
func (r *recRow) Make() udk.Entity { return r }
func (r *recRow) Data(...any) any  { return r.data }
func (r *recRow) Match(...any) any { return nil }

// probeEntity binds p to the Entity the programs below name: the entity
// probe of the API whose spec is probe.
const probeEntity = `def p (make Entity {kind:"api" spec:"probe" entity:"probe"}) `

// Each entity word over an Entity value asks the SDK planted for its spec,
// in the name of its entity, and an options map is the request: the query
// of list, load and remove, the data of create and update. A row udk
// answers as an entity is its data.
func TestEntityWordsOverAnEntity(t *testing.T) {
	cases := []struct {
		src, want, asked string
	}{
		{`list p`, `[{id:'one'} {id:'two'}]`, `probe list map[]`},
		{`list {id:"one"} p`, `[{id:'one'} {id:'two'}]`, `probe list map[id:one]`},
		{`load p`, `{}`, `probe load map[]`},
		{`load {id:"one"} p`, `{id:'one'}`, `probe load map[id:one]`},
		{`create p`, `{}`, `probe create map[]`},
		{`create {name:"b"} p`, `{name:'b'}`, `probe create map[name:b]`},
		{`update {id:"one" name:"c"} p`, `{id:'one' name:'c'}`, `probe update map[id:one name:c]`},
		{`remove {id:"one"} p`, `{id:'one'}`, `probe remove map[id:one]`},
	}
	for _, c := range cases {
		r := seam5Reg(t)
		rec := &recSDK{}
		SetSDK(r, "probe", rec)
		out, err := seam5Run(r, probeEntity+c.src)
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
			continue
		}
		if len(out) != 1 || out[0].String() != c.want {
			t.Errorf("%s = %v, want [%s]", c.src, out, c.want)
		}
		if len(rec.asked) != 1 || rec.asked[0].String() != c.asked {
			t.Errorf("%s asked %v, want [%s]", c.src, rec.asked, c.asked)
		}
	}
}

// prepare and direct are boru:net's when a host builds it with NetWords:
// each sends the descriptor's fetch arguments, the control fields left
// out, to the SDK planted for its spec. A descriptor with no spec names no
// SDK.
func TestAPIWordsThroughBoruNet(t *testing.T) {
	cases := []struct {
		src, want, asked string
	}{
		{`Net.prepare {kind:"api" spec:"probe" path:"/probes" method:"GET"}`,
			`{method:'GET' url:'http://example.test/probes'}`, ` prepare map[method:GET path:/probes]`},
		{`Net.direct {kind:"api" spec:"probe" path:"/probes" method:"GET"}`,
			`{ok:true status:200}`, ` direct map[method:GET path:/probes]`},
	}
	for _, c := range cases {
		r := seam5Reg(t)
		rec := &recSDK{}
		SetSDK(r, "probe", rec)
		out, err := seam5Run(r, `import "boru:net" `+c.src)
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
			continue
		}
		if len(out) != 1 || out[0].String() != c.want {
			t.Errorf("%s = %v, want [%s]", c.src, out, c.want)
		}
		if len(rec.asked) != 1 || rec.asked[0].String() != c.asked {
			t.Errorf("%s asked %v, want [%s]", c.src, rec.asked, c.asked)
		}
	}
	for _, word := range []string{"prepare", "direct"} {
		_, err := seam5Run(seam5Reg(t), `import "boru:net" Net.`+word+` {kind:"api"}`)
		if err == nil || !strings.Contains(err.Error(), word+`: missing required "spec" field`) {
			t.Errorf("Net.%s without a spec: %v", word, err)
		}
	}
}

// Over a table the entity words read only its rows that are Maps.
func TestEntityWordsOverATableSkipRowsThatAreNotMaps(t *testing.T) {
	r := seam5Reg(t)
	for src, want := range map[string]string{
		`list {a:1} [1 {a:1} {a:2}]`: `[{a:1}]`,
		`load {a:1} [1 {a:1}]`:       `{a:1}`,
	} {
		out, err := seam5Run(r, src)
		if err != nil || len(out) != 1 || out[0].String() != want {
			t.Errorf("%s = %v, %v; want [%s]", src, out, err, want)
		}
	}
}

// What SetSDK plants that is not an SDK the words pass over, as if nothing
// were planted: with no manager they make none.
func TestSetSDKPassesOverWhatIsNotAnSDK(t *testing.T) {
	r := seam5Reg(t)
	SetSDK(r, "probe", "not an SDK")
	_, err := seam5Run(r, `list {kind:"api" spec:"probe" entity:"probe"}`)
	if err == nil || !strings.Contains(err.Error(), "list: no manager configured") {
		t.Fatalf("list with a planted string: %v", err)
	}
}

// SetRegistry gives the registry the SDK manager, which looks for models
// under the path it is given.
func TestSetRegistry(t *testing.T) {
	r := testRegistry(t)
	SetRegistry(r, "models")
	mgr, ok := r.Manager.(*udk.UniversalManager)
	if !ok || mgr.Options()["registry"] != "models" {
		t.Fatalf("Manager = %#v, want a udk manager over models", r.Manager)
	}
}

// Install installs the set once: a second call adds no signature.
func TestInstallIsOnce(t *testing.T) {
	r := testRegistry(t)
	before := len(r.Lookup("list").Signatures)
	if err := Install(r); err != nil {
		t.Fatal(err)
	}
	if after := len(r.Lookup("list").Signatures); after != before {
		t.Fatalf("list has %d signatures after a second Install, want %d", after, before)
	}
}

// NetWords describes both of the words it adds.
func TestNetWordsDescribesItsWords(t *testing.T) {
	w := NetWords()
	names := map[string]bool{}
	for _, n := range w.Natives() {
		names[n.Name] = true
	}
	for _, name := range []string{"prepare", "direct"} {
		if !names[name] || w.Docs[name] == "" || len(w.Examples[name]) == 0 {
			t.Errorf("NetWords: %s has native %v, doc %q, %d examples", name, names[name], w.Docs[name], len(w.Examples[name]))
		}
	}
	if len(names) != 2 {
		t.Errorf("NetWords adds %d words, want 2", len(names))
	}
}
