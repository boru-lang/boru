package sdk

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	udk "github.com/voxgig/udk/go"
)

// The SDKs the words make are bound to the run (NUR565).
//
// The API words (list create load update remove prepare direct) reach an
// API through a UDK SDK made for the descriptor's spec. Left to itself, udk
// reads the spec's model with os.ReadFile and sends every request through
// http.DefaultClient, with no deadline: past the run's file policy, past its
// network policy and past its context. A sandboxed program reached the
// network with a bare `list`, read a model from outside the files it was
// allowed, and a run with a 5 s timeout waited 20 s on a slow server.
//
// So getSDK makes no SDK through the manager's Make. It reads the model
// itself, through the run's file operations (readSDKModel), and gives the
// SDK a fetch of its own (sdkCall.fetch, udk's system.fetch hook), which
// sends each request with boru:net's Send: the run's network policy first,
// then the host's HTTP transport, fetch's timeout and the run's context.
// udk makes an error of its own type of a fetch that failed, or a result of
// it, so the call keeps the error it met, and the SDK's wrapper (boundSDK,
// boundEntity) answers with it: a refusal, a cancelled run or a failed
// exchange reaches the program coded, as fetch's would.
//
// An SDK a host plants with SetSDK is the host's and is not bound: it
// sends through whatever transport the host gave it.

// readSDKModel reads spec's model where udk's manager would look for it,
// <registry>/local/<spec>.json under the registry the host gave the manager,
// but through the run's file operations: the run's file policy, its mounts
// and its in-memory or overlay file system apply as they do to IO.read. A
// read the policy refuses, or a file capability the host did not install, is
// the word's coded error; a refusal past the depth bound from a mounted
// handler goes up as it is (NUR535). A model that is absent or unreadable
// for any other reason, or is not a JSON object, is an empty model, as udk
// had it.
func readSDKModel(r *core.Registry, mgr *udk.UniversalManager, spec, word string) (map[string]any, error) {
	registry, _ := mgr.Options()["registry"].(string)
	path := filepath.Join(registry, "local", spec+".json")
	data, err := praxis.EffectiveFileOps(r).ReadFile(path)
	if err != nil {
		if core.IsValueTooDeep(err) {
			return nil, err
		}
		detail := fmt.Sprintf("%s: model: %v", word, err)
		var missing *praxis.NotInstalledError
		if errors.As(err, &missing) {
			return nil, r.BoruError("capability_not_installed", detail, word)
		}
		if coded, ok := praxis.PolicyRefusalCoded(r, word, detail, err); ok {
			return nil, coded
		}
		return map[string]any{}, nil
	}
	var model map[string]any
	if json.Unmarshal(data, &model) != nil || model == nil {
		return map[string]any{}, nil
	}
	return model, nil
}

// newBoundSDK makes the SDK for spec on r: udk's SDK, as the manager's Make
// would make it, with the model readSDKModel read and a fetch bound to r.
// Unlike Make it does not record the model in the manager, which every
// fork of the registry shares and udk does not lock.
func newBoundSDK(r *core.Registry, mgr *udk.UniversalManager, spec string, model map[string]any) *boundSDK {
	call := &sdkCall{r: r}
	sdk := udk.NewUniversalSDK(mgr, map[string]any{
		"ref":    spec,
		"model":  model,
		"system": map[string]any{"fetch": call.fetch},
	})
	return &boundSDK{sdk: sdk, call: call}
}

// sdkCall is the fetch one bound SDK's requests go out through, on the
// registry the SDK was made for (an SDK is cached per registry, and a fork
// starts with a cache of its own), in the name of the word being run, which
// getSDK sets at each call. err is the error the current call's last request
// met.
type sdkCall struct {
	r    *core.Registry
	word string
	err  error
}

// fetch is udk's system.fetch hook: what udk's own default fetch does
// (utility/fetcher.go, defaultHTTPFetch), with the request sent by boru:net's
// Send. The response it answers has that function's shape.
func (c *sdkCall) fetch(fullurl string, fetchdef map[string]any) (map[string]any, error) {
	method, _ := fetchdef["method"].(string)
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if s, ok := fetchdef["body"].(string); ok && s != "" {
		body = strings.NewReader(s)
	}
	req, err := http.NewRequest(method, fullurl, body)
	if err != nil {
		c.err = c.r.BoruError("fetch_error", c.word+": "+err.Error(), c.word)
		return nil, c.err
	}
	if headers, ok := fetchdef["headers"].(map[string]any); ok {
		for k, v := range headers {
			if s, ok := v.(string); ok {
				req.Header.Set(k, s)
			}
		}
	}
	reply, err := netmod.Send(c.r, c.word, req)
	if err != nil {
		c.err = err
		return nil, err
	}
	headers := map[string]any{}
	for k, vals := range reply.Header {
		headers[strings.ToLower(k)] = strings.Join(vals, ", ")
	}
	var parsed any
	if len(reply.Body) > 0 {
		_ = json.Unmarshal(reply.Body, &parsed)
	}
	statusText := reply.Status
	if i := strings.IndexByte(statusText, ' '); i >= 0 {
		statusText = statusText[i+1:]
	}
	return map[string]any{
		"status":     reply.StatusCode,
		"statusText": statusText,
		"headers":    headers,
		"json":       func() any { return parsed },
		"body":       string(reply.Body),
	}, nil
}

// answer is what a call through the SDK answers: the error its requests
// met, if one did, in place of what udk made of it; else udk's own answer.
func (c *sdkCall) answer(res any, err error) (any, error) {
	if c.err != nil {
		return nil, c.err
	}
	return res, err
}

// boundSDK is an SDK the words made (newBoundSDK). It is an sdkClient
// (seams.go) whose calls answer with the error their requests met.
// Prepare sends nothing, so it is udk's as it is.
type boundSDK struct {
	sdk  *udk.UniversalSDK
	call *sdkCall
}

func (b *boundSDK) Entity(name string, entopts map[string]any) udk.UniversalEntity {
	return &boundEntity{UniversalEntity: b.sdk.Entity(name, entopts), call: b.call}
}

func (b *boundSDK) Prepare(fetchargs map[string]any) (map[string]any, error) {
	return b.sdk.Prepare(fetchargs)
}

func (b *boundSDK) Direct(fetchargs map[string]any) (map[string]any, error) {
	b.call.err = nil
	res, err := b.sdk.Direct(fetchargs)
	if b.call.err != nil {
		return nil, b.call.err
	}
	return res, err
}

// boundEntity is a bound SDK's entity: its operations answer with the error
// their requests met.
type boundEntity struct {
	udk.UniversalEntity
	call *sdkCall
}

func (e *boundEntity) Load(reqmatch, ctrl map[string]any) (any, error) {
	e.call.err = nil
	return e.call.answer(e.UniversalEntity.Load(reqmatch, ctrl))
}

func (e *boundEntity) List(reqmatch, ctrl map[string]any) (any, error) {
	e.call.err = nil
	return e.call.answer(e.UniversalEntity.List(reqmatch, ctrl))
}

func (e *boundEntity) Create(reqdata, ctrl map[string]any) (any, error) {
	e.call.err = nil
	return e.call.answer(e.UniversalEntity.Create(reqdata, ctrl))
}

func (e *boundEntity) Update(reqdata, ctrl map[string]any) (any, error) {
	e.call.err = nil
	return e.call.answer(e.UniversalEntity.Update(reqdata, ctrl))
}

func (e *boundEntity) Remove(reqmatch, ctrl map[string]any) (any, error) {
	e.call.err = nil
	return e.call.answer(e.UniversalEntity.Remove(reqmatch, ctrl))
}

// sdkOpErr is the error an API word answers when its SDK call fails. An
// error that is already the program's — a coded refusal, a cancelled run, a
// failed exchange (sdkCall) — goes up as it is: the engine reads a native's
// error as the program's only when it is a *BoruError itself, not one
// wrapped. Any other error is the word's, wrapped with what it was doing.
func sdkOpErr(err error, doing string) error {
	var be *core.BoruError
	if errors.As(err, &be) {
		return be
	}
	return fmt.Errorf("%s: %w", doing, err)
}
