package io

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
)

// ---- handlers extracted from per-word RegisterFoo closures ----

// folderOptsHandler implements `folder` with a leading {parents:bool} options map.
func folderOptsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	optsVal := args[0]
	pathVal := args[1]
	if !core.IsPathon(pathVal) {
		return nil, fmt.Errorf("folder: expected Path, got %s", pathVal.Parent().String())
	}
	parents := true
	if optsMap, _ := core.AsMap(optsVal); optsMap != nil {
		if v, ok := optsMap.Get("parents"); ok && v.Parent().ConformsTo(core.TBoolean) {
			parents, _ = core.AsBoolean(v)
		}
	}
	_as0, _ := core.AsPathon(pathVal)
	return doFolder(_as0, parents, reg)
}

// folderHandler implements `folder` with a single Path arg (parents=true).
func folderHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	pathVal := args[0]
	if !core.IsPathon(pathVal) {
		return nil, fmt.Errorf("folder: expected Path, got %s", pathVal.Parent().String())
	}
	_as1, _ := core.AsPathon(pathVal)
	return doFolder(_as1, true, reg)
}

// doFolder is the shared body for both folder signatures; resolves and
// creates a directory via the configured FileOps.
func doFolder(p core.PathonInfo, parents bool, reg *core.Registry) ([]core.Value, error) {
	ops := praxis.EffectiveFileOps(reg)
	pathStr := p.String()

	if parents {
		if err := ops.MkdirAll(pathStr, 0755); err != nil {
			return []core.Value{core.NewError(fmt.Errorf("folder: %w", err))}, nil
		}
	} else {
		resolved, err := ops.ResolvePath(pathStr)
		if err != nil {
			return []core.Value{core.NewError(fmt.Errorf("folder: %w", err))}, nil
		}
		if err := ops.MkdirAll(resolved, 0755); err != nil {
			return []core.Value{core.NewError(fmt.Errorf("folder: %w", err))}, nil
		}
	}

	return []core.Value{core.NewPathonVol(p.Volume, p.Parts, p.Abs)}, nil
}
