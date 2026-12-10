package content

// The content types' core shim: the core names the content files use,
// re-exported so they stay unqualified, as basic's own aliases.go does for
// the word files.

import (
	core "github.com/boru-lang/boru/core/go"
)

type (
	ExtensionPayload = core.ExtensionPayload
	PathonPayload    = core.PathonPayload
	BoruError        = core.BoruError
	IntervalInfo     = core.IntervalInfo
	MicronPayload    = core.MicronPayload
	MicronTypeInfo   = core.MicronTypeInfo
	OrderedMap       = core.OrderedMap
	Registry         = core.Registry
	ResourceTypeInfo = core.ResourceTypeInfo
	SrcPos           = core.SrcPos
	TimeoutInfo      = core.TimeoutInfo
	Type             = core.Type
	TypeBehavior     = core.TypeBehavior
	Value            = core.Value
	ValueWalk        = core.ValueWalk
)

var (
	AsBigDecimal             = core.AsBigDecimal
	AsInteger                = core.AsInteger
	AsMap                    = core.AsMap
	AsMicronFields           = core.AsMicronFields
	AsMicronType             = core.AsMicronType
	AsResourceType           = core.AsResourceType
	AsString                 = core.AsString
	BuiltinIDForPath         = core.BuiltinIDForPath
	CheckAddUniqueDiagnostic = core.CheckAddUniqueDiagnostic
	CompareValues            = core.CompareValues
	ErrNoComparer            = core.ErrNoComparer
	InstallDef               = core.InstallDef
	IsMicronType             = core.IsMicronType
	IsMicronValue            = core.IsMicronValue
	IsValueTooDeep           = core.IsValueTooDeep
	MakeClassFieldValue      = core.MakeClassFieldValue
	MakePathon               = core.MakePathon
	NewBigDecimal            = core.NewBigDecimal
	NewBigInteger            = core.NewBigInteger
	NewBoolean               = core.NewBoolean
	NewFloat                 = core.NewFloat
	NewInteger               = core.NewInteger
	NewList                  = core.NewList
	NewMap                   = core.NewMap
	NewOrderedMap            = core.NewOrderedMap
	NewString                = core.NewString
	RequireConcreteList      = core.RequireConcreteList
	RequireConcreteMap       = core.RequireConcreteMap
	ResolveTypeLiteralDef    = core.ResolveTypeLiteralDef
	ResolveWordValue         = core.ResolveWordValue
	TBigDecimal              = core.TBigDecimal
	TCidron                  = core.TCidron
	TColoron                 = core.TColoron
	TEmailon                 = core.TEmailon
	THoston                  = core.THoston
	TInteger                 = core.TInteger
	TIpon                    = core.TIpon
	TList                    = core.TList
	TMacon                   = core.TMacon
	TMap                     = core.TMap
	TMicron                  = core.TMicron
	TMimon                   = core.TMimon
	TPathon                  = core.TPathon
	TPhonon                  = core.TPhonon
	TQion                    = core.TQion
	TResource                = core.TResource
	TResourceEntity          = core.TResourceEntity
	TSemveron                = core.TSemveron
	TString                  = core.TString
	TUrlon                   = core.TUrlon
)

func IsBareTypeNode(v *core.Value) bool { return core.IsBareTypeNode(v) }

func IsConcrete(v *core.Value) bool { return core.IsConcrete(v) }

func IsTypeBody(v *core.Value) bool { return core.IsTypeBody(v) }

func MintRetagged(v *core.Value, def *core.Type) core.Value { return core.MintRetagged(v, def) }

func NewResourceType(t *core.Type, info core.ResourceTypeInfo) core.Value {
	return core.NewResourceType(t, info)
}

func NewTypeLiteral(t *core.Type) core.Value { return core.NewTypeLiteral(t) }

func NewValueRaw(t *core.Type, data core.Payload) core.Value { return core.NewValueRaw(t, data) }

func NodeOf(t *core.Type) *core.Type { return core.NodeOf(t) }

func ThreadPos(dst, src *core.Value) { core.ThreadPos(dst, src) }
