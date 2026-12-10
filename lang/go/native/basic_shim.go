// The basic shim: re-exports the fundamental-word and predefined-type
// layer that moved to the basic/go module (ADR-013), mirroring what
// aliases.go does for core. The word files that stay in this package —
// and the sibling packages that import native — keep their spellings;
// the implementations live one layer down in basic, which depends on
// core only: the words in its root package, the content types in its
// content package.

package native

import (
	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
)

// The base language's sets of words are installed by name in Register's
// list (register.go: basic.InstallStack, basic.InstallDefinitions, …);
// def's keyword forms are their finishing step. This one is still called
// by its historical spelling, by the keyword-form tests.
var registerDefKeywordForms = basic.RegisterDefKeywordForms

// Helpers still referenced by the word files that stay in this package.
var (
	defName                      = basic.DefName
	doEvalList                   = basic.DoEvalList
	checkFnCarrierBind           = basic.CheckFnCarrierBind
	installAndRecordDef          = basic.InstallAndRecordDef
	lookupResourceTypeByName     = basic.LookupResourceTypeByName
	genWrapSchema                = basic.GenWrapSchema
	basicCheckMicronConstruction = content.CheckMicronConstruction
	basicMicronProperty          = content.MicronProperty
	genUnsupported               = basic.GenUnsupported
	recordTypeInitErr            = basic.RecordTypeInitError
)

// Exported passthroughs used by sibling packages (lang/go/modules, the
// public lang API, cmd/go).
var (
	MatchFnSig               = basic.MatchFnSig
	MatchFnSigStrict         = basic.MatchFnSigStrict
	ResetCheckFnCarrierBinds = basic.ResetCheckFnCarrierBinds
	RecordTypeInitError      = basic.RecordTypeInitError
	SwapTypeInitErrs         = basic.SwapTypeInitErrs
	TypeInitErrs             = basic.TypeInitErrs
	TypeInitError            = basic.TypeInitError
)

// Handler / analysis internals that this package's test suites (and a
// few staying word files) still reference under their historical
// spellings. Call-only — none is seam-swapped (the one swappable seam,
// the type-init accumulator, goes through SwapTypeInitErrs above).
var (
	afnHandler              = basic.AfnHandler
	argsHandler             = basic.ArgsHandler
	asInt64Or               = basic.AsInt64Or
	caseBranchJoin          = basic.CaseBranchJoin
	caseHandler             = basic.CaseHandler
	caseNumericValue        = basic.CaseNumericValue
	caseReturnsFn           = basic.CaseReturnsFn
	constHandler            = basic.ConstHandler
	defHandler              = basic.DefHandler
	defStackOnly            = basic.DefStackOnly
	defTypedHandler         = basic.DefTypedHandler
	defWordExtension        = basic.DefWordExtension
	defaultBareHandler      = basic.DefaultBareHandler
	doListHandler           = basic.DoListHandler
	doListReturnsFn         = basic.DoListReturnsFn
	doMapHandler            = basic.DoMapHandler
	durationFromValue       = content.DurationFromValue
	errorHandler            = basic.ErrorHandler
	extendsHandler          = basic.ExtendsHandler
	fnHandler               = basic.FnHandler
	fnSigArgList            = basic.FnSigArgList
	fnTripleHandler         = basic.FnTripleHandler
	fnsigHandler            = basic.FnsigHandler
	forCountHandler         = basic.ForCountHandler
	forRangeHandler         = basic.ForRangeHandler
	genHandler              = basic.GenHandler
	hasStructuralSlots      = basic.HasStructuralSlots
	ifListHandler           = basic.IfListHandler
	ifListReturnsFn         = basic.IfListReturnsFn
	isCaseOpenCallHead      = basic.IsCaseOpenCallHead
	loopIterations          = basic.LoopIterations
	ofHandler               = basic.OfHandler
	parseRange              = basic.ParseRange
	pickCheckFullStack      = basic.PickCheckFullStack
	popArgsHandler          = basic.PopArgsHandler
	registerTemporalType    = content.RegisterTemporalType
	resolveResourceTypeInfo = basic.ResolveResourceTypeInfo
	resourceDefKey          = content.ResourceDefKey
	rollCheckFullStack      = basic.RollCheckFullStack
	runForLoop              = basic.RunForLoop
	shiftPosFlags           = basic.ShiftPosFlags
	undefFnHandler          = basic.UndefFnHandler
	varHandler              = basic.VarHandler
)

// Behavior structs of the moved Scalar/Time family and timer handles —
// the test suites construct them directly.
type (
	timeCompareBehavior       = content.TimeCompareBehavior
	dateFormatBehavior        = content.DateFormatBehavior
	dateTimeFormatBehavior    = content.DateTimeFormatBehavior
	instantFormatBehavior     = content.InstantFormatBehavior
	timeOfDayFormatBehavior   = content.TimeOfDayFormatBehavior
	calDurationFormatBehavior = content.CalDurationFormatBehavior
	clkDurationFormatBehavior = content.ClkDurationFormatBehavior
	timezoneFormatBehavior    = content.TimezoneFormatBehavior
	timeoutFormatBehavior     = content.TimeoutFormatBehavior
	intervalFormatBehavior    = content.IntervalFormatBehavior
)

// Scalar/Bytes lives in basic's content package (type + Behavior +
// bridge); the bytes words and the binary-frame machinery stay here.
var (
	TBytes        = content.TBytes
	NewBytesValue = content.NewBytesValue
	AsBytesValue  = content.AsBytesValue
	newBytes      = content.NewBytes
	asBytes       = content.AsBytes
)

type bytesBehavior = content.BytesBehavior

// The opaque-handle content types (Patrun / Pid / Service) live in
// basic's content package; the matcher and service state stay here with
// the words and implement its delegation interfaces.
var (
	TPatrun  = content.TPatrun
	TPid     = content.TPid
	TService = content.TService

	NewPid     = content.NewPid
	PidProcess = content.PidProcess
	asPid      = content.AsPid

	registerPatrunType  = content.RegisterPatrunType
	registerPidType     = content.RegisterPidType
	registerServiceType = content.RegisterServiceType
)

// Behavior structs of the moved handle types — the coverage suites
// construct them directly.
type (
	patrunBehavior  = content.PatrunBehavior
	pidBehavior     = content.PidBehavior
	serviceBehavior = content.ServiceBehavior
)

// The Scalar/Time family — types, constructors, accessors and the
// module-mint surface — lives in basic's content package (its owning
// component).
type TemporalModuleTypes = content.TemporalModuleTypes

var (
	TTime     = content.TTime
	TDate     = content.TDate
	TDateTime = content.TDateTime
	TInstant  = content.TInstant

	MintTemporalModuleTypes = content.MintTemporalModuleTypes
	NewDate                 = content.NewDate
	NewDateTime             = content.NewDateTime
	NewInstant              = content.NewInstant
	AsDate                  = content.AsDate
	AsDateTime              = content.AsDateTime
	AsInstant               = content.AsInstant
	AsTimeOfDay             = content.AsTimeOfDay
	AsCalendarDuration      = content.AsCalendarDuration
	AsClockDuration         = content.AsClockDuration
	AsTimezone              = content.AsTimezone
)

// Re-exports of functions that read a Value through a pointer. They are
// wrapper functions rather than variables, so a call is direct: it can
// inline, and escape analysis sees that the pointer does not escape (a
// call through a function variable would move every &v to the heap).
func basicMicronSchemaFor(t *basic.Type) (*basic.OrderedMap, bool) { return content.MicronSchemaFor(t) }
