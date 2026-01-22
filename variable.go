package pongo2

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

const (
	varTypeInt = iota
	varTypeIdent
	varTypeSubscript
	varTypeArray
	varTypeNil
	varTypeCall
	varTypeDict
)

var (
	typeOfValuePtr         = reflect.TypeFor[*Value]()
	typeOfExecCtxPtr       = reflect.TypeFor[*ExecutionContext]()
	typeOfMacroFunc        = reflect.TypeFor[macroFunc]()
	typeOfBlockInformation = reflect.TypeFor[tagBlockInformation]()
)

type identLookupCache struct {
	typ           reflect.Type
	methodIndex   int
	directField   int
	fieldIndex    []int
	deref         bool
	missing       bool
	isValueMethod bool
}

type variablePart struct {
	typ       int
	s         string
	sVal      reflect.Value
	i         int
	subscript IEvaluator
	isNil     bool

	isFunctionCall bool
	callingArgs    []functionCallArgument // needed for a function call, represents all argument nodes (INode supports nested function calls)
	namedArgs      []namedCallArgument    // name=value arguments of a function call, only supported by macros

	cache atomic.Pointer[identLookupCache]
}

func (p *variablePart) String() string {
	switch p.typ {
	case varTypeInt:
		return strconv.Itoa(p.i)
	case varTypeIdent:
		return p.s
	case varTypeSubscript:
		return "[subscript]"
	case varTypeArray:
		return "[array]"
	case varTypeCall:
		return "()"
	case varTypeDict:
		return "[dict]"
	}

	panic("unimplemented")
}

type functionCallArgument interface {
	Evaluate(*ExecutionContext) (*Value, error)
}

// namedCallArgument is a name=value argument of a function call.
type namedCallArgument struct {
	name  string
	value functionCallArgument
}

type valueEvaluator interface {
	evaluateVal(*ExecutionContext) (Value, error)
}

func evalValue(e IEvaluator, ctx *ExecutionContext) (Value, error) {
	if ve, ok := e.(valueEvaluator); ok {
		return ve.evaluateVal(ctx)
	}
	v, err := e.Evaluate(ctx)
	if err != nil {
		return Value{}, err
	}
	if v == nil {
		return Value{}, nil
	}
	return *v, nil
}

// TODO: Add location tokens
type stringResolver struct {
	locationToken *Token
	val           string
	cachedVal     *Value
}

func newStringResolver(loc *Token, val string) *stringResolver {
	return &stringResolver{
		locationToken: loc,
		val:           val,
		cachedVal:     AsValue(val),
	}
}

type intResolver struct {
	locationToken *Token
	val           int
	cachedVal     *Value
}

type floatResolver struct {
	locationToken *Token
	val           float64
	cachedVal     *Value
}

type boolResolver struct {
	locationToken *Token
	val           bool
	cachedVal     *Value
}

type variableResolver struct {
	locationToken *Token

	parts   []*variablePart
	isArray bool
	isDict  bool
	// keepLastFunc keeps a function that the last part resolves to instead of
	// calling it, unless the part has brackets.
	keepLastFunc bool
}

type nodeFilteredVariable struct {
	locationToken *Token

	resolver    IEvaluator
	filterChain []*filterCall
}

type nodeVariable struct {
	locationToken *Token
	expr          IEvaluator
	filtered      *nodeFilteredVariable
}

type executionCtxEval struct{}

// executeEvaluator is a helper that evaluates and writes a value to the writer,
// honoring ctx.Autoescape via writeValue.
func executeEvaluator(e IEvaluator, ctx *ExecutionContext, writer TemplateWriter) error {
	value, err := e.Evaluate(ctx)
	if err != nil {
		return err
	}
	if value == nil {
		return nil
	}
	return writeValue(ctx, writer, *value)
}

func (v *nodeFilteredVariable) Execute(ctx *ExecutionContext, writer TemplateWriter) error {
	return executeEvaluator(v, ctx, writer)
}

func (vr *variableResolver) Execute(ctx *ExecutionContext, writer TemplateWriter) error {
	return executeEvaluator(vr, ctx, writer)
}

func (s *stringResolver) Execute(ctx *ExecutionContext, writer TemplateWriter) error {
	return executeEvaluator(s, ctx, writer)
}

func (i *intResolver) Execute(ctx *ExecutionContext, writer TemplateWriter) error {
	return executeEvaluator(i, ctx, writer)
}

func (f *floatResolver) Execute(ctx *ExecutionContext, writer TemplateWriter) error {
	return executeEvaluator(f, ctx, writer)
}

func (b *boolResolver) Execute(ctx *ExecutionContext, writer TemplateWriter) error {
	return executeEvaluator(b, ctx, writer)
}

func (v *nodeFilteredVariable) GetPositionToken() *Token {
	return v.locationToken
}

func (vr *variableResolver) GetPositionToken() *Token {
	return vr.locationToken
}

func (s *stringResolver) GetPositionToken() *Token {
	return s.locationToken
}

func (i *intResolver) GetPositionToken() *Token {
	return i.locationToken
}

func (f *floatResolver) GetPositionToken() *Token {
	return f.locationToken
}

func (b *boolResolver) GetPositionToken() *Token {
	return b.locationToken
}

func (s *stringResolver) Evaluate(ctx *ExecutionContext) (*Value, error) {
	if s.cachedVal != nil {
		return s.cachedVal, nil
	}
	return AsValue(s.val), nil
}

func (s *stringResolver) evaluateVal(ctx *ExecutionContext) (Value, error) {
	if s.cachedVal != nil {
		return *s.cachedVal, nil
	}
	return *AsValue(s.val), nil
}

func (i *intResolver) Evaluate(ctx *ExecutionContext) (*Value, error) {
	if i.cachedVal != nil {
		return i.cachedVal, nil
	}
	return asIntValue(i.val), nil
}

func (i *intResolver) evaluateVal(ctx *ExecutionContext) (Value, error) {
	if i.cachedVal != nil {
		return *i.cachedVal, nil
	}
	return *asIntValue(i.val), nil
}

func (f *floatResolver) Evaluate(ctx *ExecutionContext) (*Value, error) {
	if f.cachedVal != nil {
		return f.cachedVal, nil
	}
	return AsValue(f.val), nil
}

func (f *floatResolver) evaluateVal(ctx *ExecutionContext) (Value, error) {
	if f.cachedVal != nil {
		return *f.cachedVal, nil
	}
	return *AsValue(f.val), nil
}

func (b *boolResolver) Evaluate(ctx *ExecutionContext) (*Value, error) {
	if b.cachedVal != nil {
		return b.cachedVal, nil
	}
	return asBoolValue(b.val), nil
}

func (b *boolResolver) evaluateVal(ctx *ExecutionContext) (Value, error) {
	if b.cachedVal != nil {
		return *b.cachedVal, nil
	}
	return *asBoolValue(b.val), nil
}

func (s *stringResolver) FilterApplied(name string) bool {
	return false
}

func (i *intResolver) FilterApplied(name string) bool {
	return false
}

func (f *floatResolver) FilterApplied(name string) bool {
	return false
}

func (b *boolResolver) FilterApplied(name string) bool {
	return false
}

func (nv *nodeVariable) FilterApplied(name string) bool {
	return nv.expr.FilterApplied(name)
}

func (nv *nodeVariable) Evaluate(ctx *ExecutionContext) (*Value, error) {
	value, err := nv.expr.Evaluate(ctx)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return valueNil, nil
	}
	if value.IsString() {
		return autoescapeValue(ctx, value)
	}
	return value, nil
}

func (nv *nodeVariable) Execute(ctx *ExecutionContext, writer TemplateWriter) error {
	if nv.filtered != nil {
		return nv.filtered.writeTo(ctx, writer)
	}
	value, err := evalValue(nv.expr, ctx)
	if err != nil {
		return err
	}

	return writeValue(ctx, writer, value)
}

func (executionCtxEval) Evaluate(ctx *ExecutionContext) (*Value, error) {
	return AsValue(ctx), nil
}

func (vr *variableResolver) FilterApplied(name string) bool {
	return false
}

func (vr *variableResolver) String() string {
	parts := make([]string, 0, len(vr.parts))
	for _, p := range vr.parts {
		parts = append(parts, p.String())
	}

	return strings.Join(parts, ".")
}

func (vr *variableResolver) resolve(ctx *ExecutionContext) (*Value, error) {
	v, err := vr.resolveVal(ctx)
	if err != nil {
		return nil, err
	}
	if !v.val.IsValid() && !v.safe {
		return valueNil, nil
	}
	return &v, nil
}

func (vr *variableResolver) resolveVal(ctx *ExecutionContext) (Value, error) {
	// Handle in-template array and dict definitions
	if vr.isArray {
		v, err := vr.resolveArrayDefinition(ctx)
		if err != nil {
			return Value{}, err
		}
		return *v, nil
	}
	if vr.isDict {
		v, err := vr.resolveDictDefinition(ctx)
		if err != nil {
			return Value{}, err
		}
		return *v, nil
	}

	var current reflect.Value
	var isSafe, isBuiltin bool

	for idx, part := range vr.parts {
		var isBoundMethod bool
		if idx == 0 {
			current, isSafe, isBuiltin = vr.lookupInitialValue(ctx)
		} else if part.typ != varTypeCall {
			// Safety of a container does not carry over to fields, map entries, or indexed elements.
			isSafe = false
			var isNil bool
			var err error
			current, isBoundMethod, isNil, err = vr.resolveNextPart(ctx, current, part)
			if err != nil {
				return Value{}, err
			}
			if isNil {
				return Value{}, nil
			}
		}

		if !current.IsValid() {
			return Value{}, nil
		}

		// Unpack interfaces and nested *Value wrappers if needed.
		if !isBoundMethod {
			current, isSafe = vr.unpackValue(current, isSafe)
		}

		// Handle function call
		if part.isFunctionCall || current.Kind() == reflect.Func && !(vr.keepLastFunc && idx == len(vr.parts)-1) {
			if !callPermitted(ctx, idx, current, isBuiltin) {
				return Value{}, errors.New("function invocation support is disabled")
			}

			var err error
			current, isSafe, err = vr.handleFunctionCall(ctx, current, part, isBoundMethod)
			if err != nil {
				return Value{}, err
			}
		}

		if !current.IsValid() {
			return Value{}, nil
		}

		if ctx.DeepResolve {
			if updated, modified, err := vr.resolveDeep(ctx, current); err != nil {
				return Value{}, err
			} else if modified {
				current = updated
			}
		}
	}

	return Value{val: current, safe: isSafe}, nil
}

// resolveArrayDefinition handles in-template array definitions like [a, b, c].
func (vr *variableResolver) resolveArrayDefinition(ctx *ExecutionContext) (*Value, error) {
	items := make([]*Value, 0, len(vr.parts))
	for _, part := range vr.parts {
		item, err := part.subscript.Evaluate(ctx)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	list := reflect.ValueOf(items)
	if err := ctx.checkListBytes(list, vr.locationToken); err != nil {
		return nil, err
	}
	return &Value{val: list}, nil
}

// resolveDictDefinition handles in-template dict definitions like {'foo': 'bar'}.
func (vr *variableResolver) resolveDictDefinition(ctx *ExecutionContext) (*Value, error) {
	items := make(map[string]*Value, len(vr.parts))
	for _, part := range vr.parts {
		item, err := part.subscript.Evaluate(ctx)
		if err != nil {
			return nil, err
		}
		items[part.s] = item
	}
	dict := reflect.ValueOf(items)
	if err := ctx.checkDictBytes(dict, vr.locationToken); err != nil {
		return nil, err
	}
	return &Value{val: dict}, nil
}

// lookupInitialValue looks up the first part of the variable in the context.
// isBuiltin reports that the value is a builtin function (see builtinFunction).
func (vr *variableResolver) lookupInitialValue(ctx *ExecutionContext) (current reflect.Value, isSafe, isBuiltin bool) {
	name := vr.parts[0].s
	val, found := ctx.Private[name]
	if !found && name == translatorFuncName && ctx.Translator != nil {
		val, found, isBuiltin = builtinTranslate, true, true
	}
	if !found {
		val, found = ctx.Public[name]
	}
	if !found && ctx.IgnoreVariableCase {
		val, found = lookupFolded(ctx.Private, name)
		if !found {
			val, found = lookupFolded(ctx.Public, name)
		}
	}
	if !found {
		val = builtinFunction(name)
		isBuiltin = val != nil
	}
	if vp, ok := val.(*Value); ok {
		if vp == nil {
			return reflect.Value{}, false, false
		}
		return vp.val, vp.safe, false
	}
	return reflect.ValueOf(val), false, isBuiltin
}

// callPermitted reports whether the options allow a call of fn, the value of
// part idx of the variable. Macros and builtin functions are part of the
// template, not of the context, so DisableContextFunctions does not block them.
func callPermitted(ctx *ExecutionContext, idx int, fn reflect.Value, isBuiltin bool) bool {
	if idx > 0 {
		return !ctx.DisableNestedFunctions
	}
	return !ctx.DisableContextFunctions || isBuiltin || fn.Type() == typeOfMacroFunc
}

// unpackValue unwraps interfaces and nested *Value wrappers from current.
func (vr *variableResolver) unpackValue(current reflect.Value, isSafe bool) (reflect.Value, bool) {
	for depth := 0; depth < maxDerefDepth && current.IsValid(); depth++ {
		if current.Kind() == reflect.Interface {
			current = current.Elem()
			continue
		}
		if current.Type() == typeOfValuePtr && current.CanInterface() {
			tmpValue := current.Interface().(*Value)
			if tmpValue == nil {
				return reflect.Value{}, false
			}
			isSafe = tmpValue.safe
			current = tmpValue.val
			continue
		}
		break
	}
	return current, isSafe
}

// safeFieldByIndex navigates a struct field index path, returning an invalid
// reflect.Value if any intermediate embedded pointer is nil or the field is unexported.
func safeFieldByIndex(v reflect.Value, index []int) reflect.Value {
	for _, i := range index {
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				return reflect.Value{}
			}
			v = v.Elem()
		}
		v = v.Field(i)
	}
	if !v.CanInterface() {
		return reflect.Value{}
	}
	return v
}

// resolveCachedIdent resolves a struct field or method using a cached lookup entry.
func resolveCachedIdent(current reflect.Value, c *identLookupCache) (reflect.Value, bool, bool) {
	if c.methodIndex >= 0 {
		if c.isValueMethod && current.Kind() == reflect.Pointer && current.IsNil() {
			return reflect.Value{}, false, true
		}
		return current.Method(c.methodIndex), true, false
	}
	if c.missing {
		return reflect.Value{}, false, true
	}
	if c.deref {
		if current.IsNil() {
			return reflect.Value{}, false, true
		}
		current = current.Elem()
	}
	if c.directField >= 0 {
		f := current.Field(c.directField)
		if !f.CanInterface() {
			return reflect.Value{}, false, true
		}
		return f, false, false
	}
	return safeFieldByIndex(current, c.fieldIndex), false, false
}

// resolveNextPart resolves the next part of a variable path from the current value.
// Returns (resolved value, isBoundMethod, isNil, error).
func (vr *variableResolver) resolveNextPart(
	ctx *ExecutionContext,
	current reflect.Value,
	part *variablePart,
) (reflect.Value, bool, bool, error) {
	if part.typ == varTypeIdent {
		origType := current.Type()
		// A cached miss is exact; a lookup that ignores case must search again.
		if c := part.cache.Load(); c != nil && c.typ == origType && !(c.missing && ctx.IgnoreVariableCase) {
			res, bound, isNil := resolveCachedIdent(current, c)
			return res, bound, isNil, nil
		}

		// Check for method call first; in a set with method calls banned only
		// block.Super is ever cached, so the cache above returns no other.
		if origType.NumMethod() > 0 {
			if m, ok := origType.MethodByName(part.s); ok {
				// block.Super is the engine's own method and stays available.
				if ctx.template.set.methodCallsBanned.Load() && origType != typeOfBlockInformation {
					return reflect.Value{}, false, false, fmt.Errorf("calling method '%s' is not allowed (sandbox restriction active)", part.s)
				}
				isValueMethod := false
				if origType.Kind() == reflect.Pointer {
					_, isValueMethod = origType.Elem().MethodByName(part.s)
				}
				part.cache.Store(&identLookupCache{
					typ:           origType,
					methodIndex:   m.Index,
					directField:   -1,
					isValueMethod: isValueMethod,
				})
				if isValueMethod && current.IsNil() {
					return reflect.Value{}, false, true, nil
				}
				return current.Method(m.Index), true, false, nil
			}
		}

		// Resolve pointer
		deref := false
		if current.Kind() == reflect.Pointer {
			deref = true
			if current.IsNil() {
				return reflect.Value{}, false, true, nil
			}
			current = current.Elem()
		}

		if current.Kind() == reflect.Struct {
			sf, folded, ok := variableStructField(current.Type(), part.s, ctx.IgnoreVariableCase)
			// Matches that ignore case are not cached, because the cache also
			// serves renders without IgnoreVariableCase.
			cacheable := !folded && (!deref || origType.Elem() == current.Type())
			if !ok {
				if cacheable {
					part.cache.Store(&identLookupCache{
						typ:         origType,
						methodIndex: -1,
						directField: -1,
						missing:     true,
					})
				}
				return reflect.Value{}, false, true, nil
			}
			if len(sf.Index) == 1 {
				f := current.Field(sf.Index[0])
				if !f.CanInterface() {
					return reflect.Value{}, false, true, nil
				}
				if cacheable {
					part.cache.Store(&identLookupCache{
						typ:         origType,
						methodIndex: -1,
						directField: sf.Index[0],
						deref:       deref,
					})
				}
				return f, false, false, nil
			}
			if cacheable {
				part.cache.Store(&identLookupCache{
					typ:         origType,
					methodIndex: -1,
					directField: -1,
					fieldIndex:  sf.Index,
					deref:       deref,
				})
			}
			return safeFieldByIndex(current, sf.Index), false, false, nil
		}

		res, isNil, err := vr.resolvePartByType(ctx, current, part)
		return res, false, isNil, err
	}

	// Resolve pointer
	if current.Kind() == reflect.Pointer {
		current = current.Elem()
		if !current.IsValid() {
			return reflect.Value{}, false, true, nil
		}
	}

	res, isNil, err := vr.resolvePartByType(ctx, current, part)
	return res, false, isNil, err
}

// resolvePartByType resolves a variable part based on its type.
func (vr *variableResolver) resolvePartByType(
	ctx *ExecutionContext,
	current reflect.Value,
	part *variablePart,
) (reflect.Value, bool, error) {
	switch part.typ {
	case varTypeInt:
		return vr.resolveIntIndex(current, part)
	case varTypeIdent:
		return vr.resolveIdentifier(current, part, ctx.IgnoreVariableCase)
	case varTypeSubscript:
		return vr.resolveSubscript(ctx, current, part)
	default:
		panic("unimplemented")
	}
}

// resolveIntIndex resolves an integer index access on a slice/array/string.
func (vr *variableResolver) resolveIntIndex(current reflect.Value, part *variablePart) (reflect.Value, bool, error) {
	switch current.Kind() {
	case reflect.String:
		// For strings, return the character (rune) at the index (Django-compatible behavior)
		runes := []rune(current.String())
		if part.i >= 0 && len(runes) > part.i {
			return reflect.ValueOf(string(runes[part.i])), false, nil
		}
		return reflect.Value{}, true, nil
	case reflect.Array, reflect.Slice:
		if part.i >= 0 && current.Len() > part.i {
			return current.Index(part.i), false, nil
		}
		return reflect.Value{}, true, nil
	default:
		return reflect.Value{}, false, fmt.Errorf("can't access an index on type %s (variable %s)",
			current.Kind().String(), vr.String())
	}
}

// resolveIdentifier resolves a field or map key access by name. If ignoreCase
// is true and no name matches exactly, a name that matches under Unicode case
// folding is used.
func (vr *variableResolver) resolveIdentifier(current reflect.Value, part *variablePart, ignoreCase bool) (reflect.Value, bool, error) {
	switch current.Kind() {
	case reflect.Struct:
		return variableFieldByName(current, part.s, ignoreCase), false, nil
	case reflect.Map:
		if current.CanInterface() {
			switch m := current.Interface().(type) {
			case map[string]any:
				return stringMapIndex(m, part.s, ignoreCase), false, nil
			case Context:
				return stringMapIndex(m, part.s, ignoreCase), false, nil
			default:
			}
		}
		var v reflect.Value
		keyType := current.Type().Key()
		switch {
		case keyType.Kind() == reflect.String:
			if part.sVal.IsValid() && part.sVal.Type() == keyType {
				v = current.MapIndex(part.sVal)
			} else {
				v = current.MapIndex(reflect.ValueOf(part.s).Convert(keyType))
			}
		case keyType.Kind() == reflect.Interface && reflect.TypeFor[string]().Implements(keyType):
			if part.sVal.IsValid() {
				v = current.MapIndex(part.sVal)
			} else {
				v = current.MapIndex(reflect.ValueOf(part.s))
			}
		default:
			return reflect.Value{}, true, nil
		}
		if !v.IsValid() && ignoreCase {
			v = foldedMapIndex(current, part.s)
		}
		return v, false, nil
	default:
		return reflect.Value{}, false, fmt.Errorf("can't access a field by name on type %s (variable %s)",
			current.Kind().String(), vr.String())
	}
}

// stringMapIndex returns the value of key in m. If ignoreCase is true and m has
// no such key, it uses a key that matches under Unicode case folding.
func stringMapIndex(m map[string]any, key string, ignoreCase bool) reflect.Value {
	v, ok := m[key]
	if !ok && ignoreCase {
		v, _ = lookupFolded(m, key)
	}
	return reflect.ValueOf(v)
}

// resolveSubscript resolves a subscript access (e.g., foo[bar]).
func (vr *variableResolver) resolveSubscript(
	ctx *ExecutionContext,
	current reflect.Value,
	part *variablePart,
) (reflect.Value, bool, error) {
	sv, err := part.subscript.Evaluate(ctx)
	if err != nil {
		return reflect.Value{}, false, err
	}

	switch current.Kind() {
	case reflect.String:
		// For strings, return the character (rune) at the index (Django-compatible behavior)
		runes := []rune(current.String())
		si := sv.Integer()
		if si >= 0 && len(runes) > si {
			return reflect.ValueOf(string(runes[si])), false, nil
		}
		return reflect.Value{}, true, nil
	case reflect.Array, reflect.Slice:
		si := sv.Integer()
		if si >= 0 && current.Len() > si {
			return current.Index(si), false, nil
		}
		return reflect.Value{}, true, nil
	case reflect.Struct:
		return variableFieldByName(current, sv.String(), ctx.IgnoreVariableCase), false, nil
	case reflect.Map:
		if sv.IsNil() {
			return reflect.Value{}, true, nil
		}
		svResolved := sv.getResolvedValue()
		keyType := current.Type().Key()
		if svResolved.IsValid() && svResolved.Comparable() {
			var v reflect.Value
			switch {
			case svResolved.Type().AssignableTo(keyType):
				v = current.MapIndex(svResolved)
			case keyType.Kind() == reflect.String && svResolved.Kind() == reflect.String:
				v = current.MapIndex(svResolved.Convert(keyType))
			default:
				return reflect.Value{}, true, nil
			}
			if !v.IsValid() && ctx.IgnoreVariableCase && svResolved.Kind() == reflect.String {
				v = foldedMapIndex(current, svResolved.String())
			}
			return v, false, nil
		}
		return reflect.Value{}, true, nil
	default:
		return reflect.Value{}, false, fmt.Errorf("can't access an index on type %s (variable %s)",
			current.Kind().String(), vr.String())
	}
}

// handleFunctionCall processes a function call on the current value and returns the result.
func (vr *variableResolver) handleFunctionCall(
	ctx *ExecutionContext,
	current reflect.Value,
	part *variablePart,
	isBoundMethod bool,
) (reflect.Value, bool, error) {
	if current.Kind() != reflect.Func {
		return reflect.Value{}, false, fmt.Errorf("'%s' is not a function (it is %s)", vr.String(), current.Kind().String())
	}
	if current.IsNil() {
		return reflect.Value{}, false, nil
	}

	if !isBoundMethod && current.CanInterface() {
		switch fn := current.Interface().(type) {
		case macroFunc:
			return vr.callMacro(ctx, fn, part)
		case func(*ExecutionContext, []functionCallArgument) (*Value, error):
			// The builtin translation function (builtinTranslate).
			if len(part.namedArgs) == 0 {
				return valueResult(fn(ctx, part.callingArgs))
			}
		case TranslateFunc:
			// A translation function "_" in the context translates like the builtin one.
			if part == vr.parts[0] && part.s == translatorFuncName && len(part.namedArgs) == 0 {
				return valueResult(ctx.translateCall(fn, part.callingArgs))
			}
		case func(...*Value) (*Value, error):
			if len(part.namedArgs) == 0 {
				return vr.callValueFunc(ctx, fn, part.callingArgs)
			}
		}
	}
	if len(part.namedArgs) > 0 {
		return reflect.Value{}, false, fmt.Errorf("'%s' does not accept named arguments (only macros do)", vr.String())
	}

	t := current.Type()
	currArgs := part.callingArgs

	// If an implicit ExecCtx is needed
	var argBuf [5]functionCallArgument
	if t.NumIn() > 0 && t.In(0) == typeOfExecCtxPtr {
		if 1+len(currArgs) <= len(argBuf) {
			argBuf[0] = executionCtxEval{}
			copy(argBuf[1:], currArgs)
			currArgs = argBuf[:1+len(currArgs)]
		} else {
			withCtx := make([]functionCallArgument, 1+len(currArgs))
			withCtx[0] = executionCtxEval{}
			copy(withCtx[1:], currArgs)
			currArgs = withCtx
		}
	}

	// Validate input argument count
	if len(currArgs) != t.NumIn() && (len(currArgs) < t.NumIn()-1 || !t.IsVariadic()) {
		return reflect.Value{}, false, fmt.Errorf("function input argument count (%d) of '%s' must be equal to the calling argument count (%d)",
			t.NumIn(), vr.String(), len(currArgs))
	}

	// Validate output argument count
	if t.NumOut() != 1 && t.NumOut() != 2 {
		return reflect.Value{}, false, fmt.Errorf("'%s' must have exactly 1 or 2 output arguments, the second argument must be of type error", vr.String())
	}

	// Evaluate and prepare parameters
	var paramBuf [4]reflect.Value
	parameters, err := vr.prepareCallParameters(ctx, t, currArgs, paramBuf[:0])
	if err != nil {
		return reflect.Value{}, false, err
	}

	// Execute the function call
	return vr.executeCall(current, t, parameters)
}

// callValueFunc evaluates the arguments and calls fn, a function taking and
// returning *Value.
func (vr *variableResolver) callValueFunc(
	ctx *ExecutionContext,
	fn func(...*Value) (*Value, error),
	callingArgs []functionCallArgument,
) (reflect.Value, bool, error) {
	var argBuf [4]*Value
	args, err := evaluateCallArgs(ctx, callingArgs, argBuf[:0])
	if err != nil {
		return reflect.Value{}, false, err
	}
	return valueResult(fn(args...))
}

// callMacro evaluates the positional and named arguments of part and calls
// the macro fn with them.
func (vr *variableResolver) callMacro(ctx *ExecutionContext, fn macroFunc, part *variablePart) (reflect.Value, bool, error) {
	var argBuf [4]*Value
	args, err := evaluateCallArgs(ctx, part.callingArgs, argBuf[:0])
	if err != nil {
		return reflect.Value{}, false, err
	}
	var named []namedValue
	if len(part.namedArgs) > 0 {
		named = make([]namedValue, len(part.namedArgs))
		for i, arg := range part.namedArgs {
			val, err := arg.value.Evaluate(ctx)
			if err != nil {
				return reflect.Value{}, false, err
			}
			named[i] = namedValue{name: arg.name, value: val}
		}
	}
	return valueResult(fn(ctx, args, named))
}

// evaluateCallArgs evaluates the positional arguments of a call and appends
// them to buf.
func evaluateCallArgs(ctx *ExecutionContext, callingArgs []functionCallArgument, buf []*Value) ([]*Value, error) {
	for _, arg := range callingArgs {
		val, err := arg.Evaluate(ctx)
		if err != nil {
			return nil, err
		}
		buf = append(buf, val)
	}
	return buf, nil
}

// valueResult converts the result of a function returning *Value into the
// resolver's reflect value and safe flag.
func valueResult(res *Value, err error) (reflect.Value, bool, error) {
	if err != nil {
		return reflect.Value{}, false, err
	}
	if res == nil {
		return reflect.Value{}, false, nil
	}
	return res.val, res.safe, nil
}

// prepareCallParameters evaluates arguments and prepares them for function call.
func (vr *variableResolver) prepareCallParameters(
	ctx *ExecutionContext,
	t reflect.Type,
	currArgs []functionCallArgument,
	buf []reflect.Value,
) ([]reflect.Value, error) {
	var parameters []reflect.Value
	if len(currArgs) <= cap(buf) {
		parameters = buf[:0]
	} else {
		parameters = make([]reflect.Value, 0, len(currArgs))
	}
	numArgs := t.NumIn()
	isVariadic := t.IsVariadic()

	for idx, arg := range currArgs {
		fnArg := vr.getFnArgType(t, idx, numArgs, isVariadic)

		var param reflect.Value
		var err error
		if fnArg == typeOfValuePtr {
			pv, evalErr := arg.Evaluate(ctx)
			if evalErr != nil {
				return nil, evalErr
			}
			param = reflect.ValueOf(pv)
		} else {
			pv, evalErr := evalValueArg(arg, ctx)
			if evalErr != nil {
				return nil, evalErr
			}
			param, err = vr.convertArgToParam(pv, fnArg, idx, isVariadic)
			if err != nil {
				return nil, err
			}
		}
		parameters = append(parameters, param)
	}

	// Validate all parameters
	for _, p := range parameters {
		if p.Kind() == reflect.Invalid {
			return nil, fmt.Errorf("calling a function using an invalid parameter")
		}
	}

	return parameters, nil
}

func evalValueArg(arg functionCallArgument, ctx *ExecutionContext) (Value, error) {
	if ve, ok := arg.(valueEvaluator); ok {
		return ve.evaluateVal(ctx)
	}
	pv, err := arg.Evaluate(ctx)
	if err != nil {
		return Value{}, err
	}
	if pv == nil {
		return Value{}, nil
	}
	return *pv, nil
}

// getFnArgType returns the expected type for a function argument at the given index.
func (vr *variableResolver) getFnArgType(t reflect.Type, idx, numArgs int, isVariadic bool) reflect.Type {
	if isVariadic && idx >= t.NumIn()-1 {
		return t.In(numArgs - 1).Elem()
	}
	return t.In(idx)
}

// convertArgToParam converts an evaluated Value to a reflect.Value suitable for function call.
func (vr *variableResolver) convertArgToParam(pv Value, fnArg reflect.Type, idx int, isVariadic bool) (reflect.Value, error) {
	ut := pv.unpackedValue()
	if ut.IsValid() && ut.Type() == fnArg {
		return ut, nil
	}

	// A nil argument becomes the zero value of an interface parameter.
	if pv.IsNil() {
		if fnArg.Kind() == reflect.Interface {
			return reflect.Zero(fnArg), nil
		}
		if isVariadic {
			return reflect.Value{}, fmt.Errorf("function variadic input argument of '%s' must be of type %s or *pongo2.Value (not %T)",
				vr.String(), fnArg.String(), nil)
		}
		return reflect.Value{}, fmt.Errorf("function input argument %d of '%s' must be of type %s or *pongo2.Value (not %T)",
			idx, vr.String(), fnArg.String(), nil)
	}

	if ut.IsValid() && fnArg.Kind() == reflect.Interface && ut.Type().Implements(fnArg) {
		return ut, nil
	}

	// Check type compatibility; interface parameters need a type implementing them.
	iface := pv.Interface()
	argType := reflect.TypeOf(iface)
	if fnArg != argType && (fnArg.Kind() != reflect.Interface || argType == nil || !argType.Implements(fnArg)) {
		if isVariadic {
			return reflect.Value{}, fmt.Errorf("function variadic input argument of '%s' must be of type %s or *pongo2.Value (not %T)",
				vr.String(), fnArg.String(), iface)
		}
		return reflect.Value{}, fmt.Errorf("function input argument %d of '%s' must be of type %s or *pongo2.Value (not %T)",
			idx, vr.String(), fnArg.String(), iface)
	}
	return reflect.ValueOf(iface), nil
}

// executeCall performs the actual function call and processes the result.
func (vr *variableResolver) executeCall(
	current reflect.Value,
	t reflect.Type,
	parameters []reflect.Value,
) (reflect.Value, bool, error) {
	values := current.Call(parameters)
	rv := values[0]

	// Check for error return value
	if t.NumOut() == 2 {
		if e := values[1].Interface(); e != nil {
			err, ok := e.(error)
			if !ok {
				return reflect.Value{}, false, fmt.Errorf("the second return value is not an error")
			}
			if err != nil {
				return reflect.Value{}, false, err
			}
		}
	}

	v := valueFromReflect(rv)
	return v.val, v.safe, nil
}

func (vr *variableResolver) Evaluate(ctx *ExecutionContext) (*Value, error) {
	value, err := vr.resolve(ctx)
	if err != nil {
		return valueNil, ctx.OrigError(err, vr.locationToken)
	}
	return value, nil
}

func (vr *variableResolver) evaluateVal(ctx *ExecutionContext) (Value, error) {
	value, err := vr.resolveVal(ctx)
	if err != nil {
		return Value{}, ctx.OrigError(err, vr.locationToken)
	}
	return value, nil
}

func (v *nodeFilteredVariable) FilterApplied(name string) bool {
	for _, filter := range v.filterChain {
		if filter.name == name {
			return true
		}
	}
	return false
}

func (v *nodeFilteredVariable) Evaluate(ctx *ExecutionContext) (*Value, error) {
	val, err := v.evaluateVal(ctx)
	if err != nil {
		return nil, err
	}
	return &val, nil
}

func (v *nodeFilteredVariable) evaluateVal(ctx *ExecutionContext) (Value, error) {
	val, err := evalValue(v.resolver, ctx)
	if err != nil {
		return Value{}, err
	}

	for _, filter := range v.filterChain {
		val, err = filter.executeVal(val, ctx)
		if err != nil {
			return Value{}, err
		}
	}

	return val, nil
}

func (v *nodeFilteredVariable) writeTo(ctx *ExecutionContext, writer TemplateWriter) error {
	val, err := evalValue(v.resolver, ctx)
	if err != nil {
		return err
	}

	lastIdx := len(v.filterChain) - 1
	for _, filter := range v.filterChain[:lastIdx] {
		val, err = filter.executeVal(val, ctx)
		if err != nil {
			return err
		}
	}

	last := v.filterChain[lastIdx]
	if last.isEscape && ctx.template.set.getCustomEscape() == nil && !ctx.template.set.isFilterReplaced(last.name) {
		if last.parameter != nil {
			if _, err := evalValue(last.parameter, ctx); err != nil {
				return err
			}
		}
		s := val.String()
		if s == "" {
			return nil
		}
		return writeEscapedHTML(writer, s)
	}
	// The value size limit is only checked by executeVal's general path.
	if last.strFilter != nil && !ctx.template.set.isFilterReplaced(last.name) && ctx.render.limits.MaxValueBytes == 0 {
		if !ctx.escapesHTML() && last.isAutoescaping {
			val.safe = true
		}
		var param Value
		if last.parameter != nil {
			param, err = evalValue(last.parameter, ctx)
			if err != nil {
				return err
			}
		}
		s, safe, err := last.strFilter(val, param)
		if err != nil {
			return updateErrorToken(err, ctx.template, last.token)
		}
		return writeStringValue(ctx, writer, s, safe)
	}

	val, err = last.executeVal(val, ctx)
	if err != nil {
		return err
	}
	return writeValue(ctx, writer, val)
}

// "[" [expr {, expr}] "]"
func (p *Parser) parseArray() (IEvaluator, error) {
	resolver := &variableResolver{
		locationToken: p.Current(),
		isArray:       true,
	}
	p.Consume() // We consume '['

	// We allow an empty list, so check for a closing bracket.
	if p.Match(TokenSymbol, "]") != nil {
		return resolver, nil
	}

	// parsing an array declaration with at least one expression
	for {
		if p.Remaining() == 0 {
			return nil, p.Error("Unexpected EOF, unclosed array list.", p.lastToken)
		}

		// No closing bracket, so we're parsing an expression
		exprArg, err := p.ParseExpression()
		if err != nil {
			return nil, err
		}

		resolver.parts = append(resolver.parts, &variablePart{
			typ:       varTypeArray,
			subscript: exprArg,
		})

		if p.Match(TokenSymbol, "]") != nil {
			// If there's a closing bracket after an expression, we will stop parsing the arguments
			break
		}

		// If there's NO closing bracket, there MUST be an comma
		if p.Match(TokenSymbol, ",") == nil {
			return nil, p.Error("Missing comma or closing bracket after argument.", p.Current())
		}
	}

	return resolver, nil
}

func (p *Parser) parseNumberLiteral(sign int, numToken *Token, locToken *Token) (IEvaluator, error) {
	// One exception to the rule that we don't have float64 literals is at the beginning
	// of an expression (or a variable name). Since we know we started with an integer
	// which can't obviously be a variable name, we can check whether the first number
	// is followed by dot (and then a number again). If so we're converting it to a float64.
	if p.Match(TokenSymbol, ".") != nil {
		t2 := p.MatchType(TokenNumber)
		if t2 == nil {
			return nil, p.Error("Expected a number after the '.'.", nil)
		}
		f, err := strconv.ParseFloat(fmt.Sprintf("%s.%s", numToken.Val, t2.Val), 64)
		if err != nil {
			return nil, p.Error(err.Error(), locToken)
		}
		val := float64(sign) * f
		return &floatResolver{locationToken: locToken, val: val, cachedVal: AsValue(val)}, nil
	}
	numStr := numToken.Val
	if sign < 0 {
		numStr = "-" + numStr
	}
	i, err := strconv.Atoi(numStr)
	if err != nil {
		return nil, p.Error(err.Error(), numToken)
	}
	return &intResolver{locationToken: locToken, val: i, cachedVal: asIntValue(i)}, nil
}

// "{" [key ":" expr {, key ":" expr}] "}"
func (p *Parser) parseDict() (IEvaluator, error) {
	resolver := &variableResolver{
		locationToken: p.Current(),
		isDict:        true,
	}
	p.Consume() // consume '{'

	// We allow an empty dict, so check for a closing brace.
	if t2 := p.Match(TokenSymbol, "}"); t2 != nil {
		return resolver, nil
	}

	for {
		if p.Remaining() == 0 {
			return nil, p.Error("Unexpected EOF, unclosed dict.", p.lastToken)
		}

		key, err := p.parseDictKey()
		if err != nil {
			return nil, err
		}

		val, err := p.ParseExpression()
		if err != nil {
			return nil, err
		}

		resolver.parts = append(resolver.parts, &variablePart{
			typ:       varTypeDict,
			s:         key,
			subscript: val,
		})

		if p.Match(TokenSymbol, "}") != nil {
			// If there's a closing bracket after an expression, we will stop parsing the arguments
			break
		}

		// If there's NO closing bracket, there MUST be an comma
		if p.Match(TokenSymbol, ",") == nil {
			return nil, p.Error("Missing comma or closing brace after argument.", p.Current())
		}
	}

	return resolver, nil
}

func (p *Parser) parseDictKey() (string, error) {
	key := ""

	t := p.Current()
	switch t.Typ {
	case TokenIdentifier, TokenString, TokenNumber:
		p.Consume()
		key = t.Val

	default:
		return "", p.Error("expected identifier, string, or number for dict key", nil)
	}

	if p.Match(TokenSymbol, ":") == nil {
		return "", p.Error("expected ':'", nil)
	}

	return key, nil
}

// IDENT | IDENT.(IDENT|NUMBER)... | IDENT[expr]... | "[" [ expr {, expr}] "]" |
// "{" [key ":" expr {, key ":" expr}] "}"
//
//nolint:cyclop,funlen // parser for variable expressions handles many token types
func (p *Parser) parseVariableOrLiteral() (IEvaluator, error) {
	t := p.Current()

	if t == nil {
		return nil, p.Error("Unexpected EOF, expected a number, string, keyword or identifier.", p.lastToken)
	}

	// Is first part a number or a string, there's nothing to resolve (because there's only to return the value then)
	switch t.Typ {
	case TokenNumber:
		p.Consume()
		return p.parseNumberLiteral(1, t, t)
	case TokenString:
		p.Consume()
		return newStringResolver(t, t.Val), nil
	case TokenKeyword:
		p.Consume()
		switch t.Val {
		case "true":
			return &boolResolver{
				locationToken: t,
				val:           true,
				cachedVal:     valueTrue,
			}, nil
		case "false":
			return &boolResolver{
				locationToken: t,
				val:           false,
				cachedVal:     valueFalse,
			}, nil
		default:
			return nil, p.Error("This keyword is not allowed here.", nil)
		}
	case TokenSymbol:
		if t.Val == "[" {
			// Parsing an array literal [expr {, expr}]
			return p.parseArray()
		}
		if t.Val == "{" {
			// Parsing a dict literal {key: expr {, key: expr}}
			return p.parseDict()
		}
		if t.Val == "-" {
			// Negative number literal
			p.Consume() // consume '-'
			t2 := p.Current()
			if t2 == nil || t2.Typ != TokenNumber {
				return nil, p.Error("Expected a number after '-'.", t)
			}
			p.Consume() // consume the number
			return p.parseNumberLiteral(-1, t2, t)
		}
	default:
		// Identifiers are resolved below; other tokens are rejected there.
	}

	resolver := &variableResolver{
		locationToken: t,
	}

	if t.Typ != TokenIdentifier {
		// First part of a variable MUST be an identifier
		return nil, p.Error("Expected either a number, string, keyword or identifier.", t)
	}

	resolver.parts = append(resolver.parts, &variablePart{
		typ:  varTypeIdent,
		s:    t.Val,
		sVal: reflect.ValueOf(t.Val),
	})
	p.Consume() // we consumed the first identifier of the variable name

variableLoop:
	for p.Remaining() > 0 {
		if p.Match(TokenSymbol, ".") != nil {
			// Next variable part (can be either NUMBER or IDENT)
			t2 := p.Current()
			if t2 != nil {
				switch t2.Typ {
				case TokenIdentifier:
					resolver.parts = append(resolver.parts, &variablePart{
						typ:  varTypeIdent,
						s:    t2.Val,
						sVal: reflect.ValueOf(t2.Val),
					})
					p.Consume() // consume: IDENT
					continue variableLoop
				case TokenNumber:
					i, err := strconv.Atoi(t2.Val)
					if err != nil {
						return nil, p.Error(err.Error(), t2)
					}
					resolver.parts = append(resolver.parts, &variablePart{
						typ: varTypeInt,
						i:   i,
					})
					p.Consume() // consume: NUMBER
					continue variableLoop
				case TokenNil:
					resolver.parts = append(resolver.parts, &variablePart{
						typ:   varTypeNil,
						isNil: true,
					})
					p.Consume() // consume: NIL
					continue variableLoop
				default:
					return nil, p.Error("This token is not allowed within a variable name.", t2)
				}
			} else {
				// EOF
				return nil, p.Error("Unexpected EOF, expected either IDENTIFIER or NUMBER after DOT.",
					p.lastToken)
			}
		} else if p.Match(TokenSymbol, "[") != nil {
			// Variable subscript
			if p.Remaining() == 0 {
				return nil, p.Error("Unexpected EOF, expected subscript subscript.", p.lastToken)
			}

			exprSubscript, err := p.ParseExpression()
			if err != nil {
				return nil, err
			}
			resolver.parts = append(resolver.parts, &variablePart{
				typ:       varTypeSubscript,
				subscript: exprSubscript,
			})
			if p.Match(TokenSymbol, "]") == nil {
				return nil, p.Error("Missing closing bracket after subscript argument.", nil)
			}
			// A subscript may be followed by more parts, like a[0][1] or a[0].b
			continue variableLoop
		} else if p.Match(TokenSymbol, "(") != nil {
			// Function call
			// FunctionName '(' Comma-separated list of expressions ')'
			part := resolver.parts[len(resolver.parts)-1]
			if part.isFunctionCall {
				part = &variablePart{
					typ:            varTypeCall,
					isFunctionCall: true,
				}
				resolver.parts = append(resolver.parts, part)
			} else {
				part.isFunctionCall = true
			}
			err := p.parseCallArguments(func(name string, expr IEvaluator) {
				if name == "" {
					part.callingArgs = append(part.callingArgs, expr)
				} else {
					part.namedArgs = append(part.namedArgs, namedCallArgument{name: name, value: expr})
				}
			})
			if err != nil {
				return nil, err
			}
			// We're done parsing the function call, next variable part
			continue variableLoop
		}

		// No dot, subscript or function call? Then we're done with the variable parsing
		break
	}

	return resolver, nil
}

// parseCallArguments parses the comma-separated arguments of a call up to and
// including the closing bracket, and passes each one to add. The name of a
// positional argument is empty; named arguments must come last, like in Jinja2.
func (p *Parser) parseCallArguments(add func(name string, expr IEvaluator)) error {
	var names []string
	for p.Match(TokenSymbol, ")") == nil {
		if p.Remaining() == 0 {
			return p.Error("Unexpected EOF, expected function call argument list.", p.lastToken)
		}
		nameToken := p.PeekType(TokenIdentifier)
		if nameToken == nil || p.PeekN(1, TokenSymbol, "=") == nil {
			if len(names) > 0 {
				return p.Error("Positional argument after named argument.", nil)
			}
			expr, err := p.ParseExpression()
			if err != nil {
				return err
			}
			add("", expr)
		} else {
			if slices.Contains(names, nameToken.Val) {
				return p.Error(fmt.Sprintf("Named argument '%s' given more than once.", nameToken.Val), nameToken)
			}
			names = append(names, nameToken.Val)
			p.ConsumeN(2)
			expr, err := p.ParseExpression()
			if err != nil {
				return err
			}
			add(nameToken.Val, expr)
		}
		if p.Match(TokenSymbol, ")") != nil {
			return nil
		}
		if p.Match(TokenSymbol, ",") == nil {
			return p.Error("Missing comma or closing bracket after argument.", nil)
		}
	}
	return nil
}

// parseVariableOrLiteralWithFilter parses a variable or literal followed by optional filters.
func (p *Parser) parseVariableOrLiteralWithFilter() (IEvaluator, error) {
	locToken := p.Current()

	// Parse the variable name
	resolver, err := p.parseVariableOrLiteral()
	if err != nil {
		return nil, err
	}

	return p.parseFilterChain(locToken, resolver)
}

// parseFilterChain parses the filters following expr and applies them to it.
func (p *Parser) parseFilterChain(locToken *Token, expr IEvaluator) (IEvaluator, error) {
	var filterChain []*filterCall

	// Parse all the filters
	for p.Match(TokenSymbol, "|") != nil {
		// Parse one single filter
		filter, err := p.parseFilter()
		if err != nil {
			return nil, err
		}

		// Check sandbox filter restriction
		if p.template.set.isFilterBanned(filter.name) {
			return nil, p.Error(fmt.Sprintf("Usage of filter '%s' is not allowed (sandbox restriction active).", filter.name), nil)
		}

		filterChain = append(filterChain, filter)
	}

	if len(filterChain) == 0 {
		return expr, nil
	}

	return &nodeFilteredVariable{
		locationToken: locToken,
		resolver:      expr,
		filterChain:   filterChain,
	}, nil
}

func (p *Parser) parseVariableElement() (INode, error) {
	node := &nodeVariable{
		locationToken: p.Current(),
	}

	p.Consume() // consume '{{'

	expr, err := p.ParseExpression()
	if err != nil {
		return nil, err
	}
	node.expr = expr
	node.filtered, _ = expr.(*nodeFilteredVariable)

	if p.Match(TokenSymbol, "}}") == nil {
		return nil, p.Error("'}}' expected", nil)
	}

	return node, nil
}
