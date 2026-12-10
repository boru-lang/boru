package content

// The core names only the content tests use, re-exported for them as
// aliases.go does for the package's own files.

import (
	core "github.com/boru-lang/boru/core/go"
)

type (
	Datum       = core.Datum
	ListPayload = core.ListPayload
	MapPayload  = core.MapPayload
)

var (
	AsBoolean    = core.AsBoolean
	AsFloat      = core.AsFloat
	AsList       = core.AsList
	CanonValue   = core.CanonValue
	InstallType  = core.InstallType
	IsPathon     = core.IsPathon
	NewDepScalar = core.NewDepScalar
	NewFlexMap   = core.NewFlexMap
	NewPathon    = core.NewPathon
	TBigInteger  = core.TBigInteger
	ValuesEqual  = core.ValuesEqual
)

const (
	DepGT = core.DepGT
)

func NewCarrier(t *core.Type) core.Value { return core.NewCarrier(t) }

func ValueOf(d *Datum) Value { return core.ValueOf(d) }
