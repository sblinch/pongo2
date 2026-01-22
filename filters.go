package pongo2

import (
	"fmt"
	"maps"
	"reflect"
)

// FilterFunction is the type filter functions must fulfil
type FilterFunction func(in *Value, param *Value) (out *Value, err error)

// FilterArgsFunction is the type filter functions supporting arguments must fulfil
type FilterArgsFunction func(in *Value, args *Args) (out *Value, err error)

type (
	valFilterFunction func(in Value, param Value) (Value, error)
	strFilterFunction func(in Value, param Value) (out string, safe bool, err error)
)

var (
	builtinFilters    = make(map[string]FilterFunction)
	builtinFilterArgs = make(map[string]FilterArgsFunction)
	builtinValFilters = make(map[string]valFilterFunction)
	builtinStrFilters = make(map[string]strFilterFunction)

	// builtinFilterAliases maps each name added by AliasBuiltinFilter to the
	// name of the filter it aliases.
	builtinFilterAliases = make(map[string]string)
)

// copyFilters creates a shallow copy of a filter map.
func copyFilters(src map[string]FilterFunction) map[string]FilterFunction {
	dst := make(map[string]FilterFunction, len(src))
	maps.Copy(dst, src)
	return dst
}

// copyFilterArgs creates a shallow copy of a filterArgs map.
func copyFilterArgs(src map[string]FilterArgsFunction) map[string]FilterArgsFunction {
	dst := make(map[string]FilterArgsFunction, len(src))
	maps.Copy(dst, src)
	return dst
}

// BuiltinFilterExists returns true if the given filter is a built-in filter.
// Use TemplateSet.FilterExists to check filters in a specific template set.
func BuiltinFilterExists(name string) bool {
	_, existing := builtinFilters[name]
	if !existing {
		_, existing = builtinFilterArgs[name]
	}
	return existing
}

// BuiltinTagExists returns true if the given tag is registered in builtinTags.
// Use TemplateSet.TagExists to check tags in a specific template set.
func BuiltinTagExists(name string) bool {
	_, existing := builtinTags[name]
	return existing
}

// registerFilterBuiltin registers a new filter to the global filter map.
// This is used during package initialization to register builtin filters.
func registerFilterBuiltin(name string, fn FilterFunction) error {
	if BuiltinFilterExists(name) {
		return fmt.Errorf("filter with name '%s' is already registered", name)
	}
	builtinFilters[name] = fn
	return nil
}

// registerFilterArgsBuiltin registers a new filter with args to the global filter map.
// This is used during package initialization to register builtin filters.
func registerFilterArgsBuiltin(name string, fn FilterArgsFunction) error {
	if _, exists := builtinFilterArgs[name]; exists {
		return fmt.Errorf("filter with name '%s' is already registered", name)
	}
	delete(builtinFilters, name)
	builtinFilterArgs[name] = fn
	return nil
}

// AliasBuiltinFilter makes the builtin filter called name available as alias
// as well. The alias gets every rule of the filter it names (escaping, sandbox
// restrictions, value size limits). Like the registration of the builtin
// filters, it is not safe for concurrent use: call it only during package
// initialization (from an init function), before any template set is used.
func AliasBuiltinFilter(name, alias string) error {
	if !BuiltinFilterExists(name) {
		return fmt.Errorf("filter with name '%s' does not exist (therefore cannot be aliased)", name)
	}
	if BuiltinFilterExists(alias) {
		return fmt.Errorf("filter with name '%s' is already registered", alias)
	}
	if fn, exists := builtinFilters[name]; exists {
		builtinFilters[alias] = fn
	} else {
		builtinFilterArgs[alias] = builtinFilterArgs[name]
	}
	builtinFilterAliases[alias] = name
	return nil
}

// MustApplyFilter behaves like ApplyFilter, but panics on an error.
// This function uses builtinFilters. Use TemplateSet.MustApplyFilter for set-specific filters.
func MustApplyFilter(name string, value *Value, param *Value) *Value {
	val, err := ApplyFilter(name, value, param)
	if err != nil {
		panic(err)
	}
	return val
}

// ApplyFilter applies a built-infilter to a given value using the given
// parameters. Returns a *pongo2.Value or an error. Use TemplateSet.ApplyFilter
// for set-specific filters.
func ApplyFilter(name string, value *Value, param *Value) (*Value, error) {
	fn, existing := builtinFilters[name]
	if !existing {
		if fan, existing := builtinFilterArgs[name]; existing {
			fn = adaptFilterArgs(nil, fan)
		}
	}
	if fn == nil {
		return nil, &Error{
			Sender:    "applyfilter",
			OrigError: fmt.Errorf("filter with name '%s' not found", name),
		}
	}

	if value == nil {
		value = valueNil
	}
	// Make sure param is a *Value
	if param == nil {
		param = valueNil
	}

	return fn(value, param)
}

// ApplyFilterArgs applies a built-in filter to a given value using the given
// arguments. Returns a *pongo2.Value or an error. Use TemplateSet.ApplyFilterArgs
// for set-specific filters.
func ApplyFilterArgs(name string, value *Value, args *Args) (*Value, error) {
	return applyFilterArgs(name, builtinFilters[name], builtinFilterArgs[name], value, args)
}

// applyFilterArgs applies fn or argsFn, whichever is not nil, to value. A
// FilterFunction takes at most one argument, positional or named.
func applyFilterArgs(name string, fn FilterFunction, argsFn FilterArgsFunction, value *Value, args *Args) (*Value, error) {
	if args == nil {
		args = emptyArgs
	}
	if value == nil {
		value = valueNil
	}
	if argsFn != nil {
		return argsFn(value, args)
	}
	if fn == nil {
		return nil, &Error{
			Sender:    "applyfilter",
			OrigError: fmt.Errorf("filter with name '%s' not found", name),
		}
	}
	if len(args.args)+len(args.kwArgs) > 1 {
		return nil, &Error{
			Sender:    "applyfilter",
			OrigError: ErrArgCount,
		}
	}
	param := valueNil
	if args.Len() > 0 {
		param = args.Value(0)
	}
	for _, v := range args.kwArgs {
		param = v
	}
	return fn(value, param)
}

// adaptFilterArgs returns fn as a FilterFunction. A non-nil param becomes the
// only positional argument of fn.
func adaptFilterArgs(set *TemplateSet, fn FilterArgsFunction) FilterFunction {
	return func(in *Value, param *Value) (*Value, error) {
		if param == nil || param.IsNil() {
			return fn(in, NewArgs(set, nil))
		}
		return fn(in, NewArgs(set, nil, param))
	}
}

type filterCall struct {
	token *Token

	name      string
	canonical string // see TemplateSet.canonicalFilterName
	parameter IEvaluator

	filterFunc     FilterFunction
	unescapedFunc  FilterFunction
	valFilter      valFilterFunction
	strFilter      strFilterFunction
	isEscape       bool
	isAutoescaping bool

	// filterArgsFunc replaces filterFunc for a filter registered with
	// RegisterFilterArgs. args and namedArgs hold an argument list in brackets.
	filterArgsFunc FilterArgsFunction
	args           []IEvaluator
	namedArgs      []namedCallArgument
}

// unescapedFilters are the variants of builtin filters that escape parts of
// their output themselves, for use without HTML autoescaping (like Django's
// needs_autoescape).
var unescapedFilters = map[string]FilterFunction{
	"join": filterJoinUnescaped,
}

// autoescapingFilters are builtin filters that HTML-escape unsafe input
// themselves, which they must only do with HTML autoescaping (like Django's
// needs_autoescape).
var autoescapingFilters = map[string]bool{
	"linebreaks":     true,
	"linebreaksbr":   true,
	"urlize":         true,
	"urlizetrunc":    true,
	"unordered_list": true,
}

// Execute evaluates the filter parameter and applies the filter to v.
func (fc *filterCall) Execute(v *Value, ctx *ExecutionContext) (*Value, error) {
	var param *Value
	var err error

	fn, argsFn := fc.filterFunc, fc.filterArgsFunc
	replaced := ctx.template.set.isFilterReplaced(fc.name)
	if replaced {
		if latest, latestArgs, ok := ctx.template.set.lookupFilter(fc.name); ok {
			fn, argsFn = latest, latestArgs
		}
	} else if !ctx.escapesHTML() && fc.unescapedFunc != nil {
		fn = fc.unescapedFunc
	}
	if argsFn != nil {
		return fc.executeArgs(argsFn, v, ctx)
	}
	if len(fc.args)+len(fc.namedArgs) > 1 {
		return nil, ctx.Error(fmt.Sprintf("Too many parameters for filter '%s'.", fc.name), fc.token)
	}

	// Without HTML autoescaping, built-in escaping filters must treat their input as trusted.
	in := v
	trusted := fc.isAutoescaping && !replaced && !ctx.escapesHTML()
	if trusted {
		in = &Value{val: v.val, safe: true}
	}

	if fc.parameter != nil {
		param, err = fc.parameter.Evaluate(ctx)
		if err != nil {
			return nil, err
		}
	} else {
		param = valueNil
	}

	filteredValue, err := ctx.applyFilter(fc.name, fc.canonical, fn, in, param, fc.token)
	if err != nil {
		return nil, updateErrorToken(err, ctx.template, fc.token)
	}
	if trusted {
		return ctx.trustedFilterResult(v, filteredValue), nil
	}
	return filteredValue, nil
}

// trustedFilterResult returns out, the result of a builtin filter that escapes
// unsafe input (see autoescapingFilters) after it got in marked as trusted.
// With an autoescape filter other than "escape", out is unsafe unless in was
// safe, so that the autoescape filter escapes the final value.
func (ctx *ExecutionContext) trustedFilterResult(in, out *Value) *Value {
	if out == nil || !ctx.escapesOutput() || in.isMarkedSafe() {
		return out
	}
	return &Value{val: out.val}
}

// executeArgs evaluates the filter arguments and applies the filter fn to v.
func (fc *filterCall) executeArgs(fn FilterArgsFunction, v *Value, ctx *ExecutionContext) (*Value, error) {
	positional := fc.args
	if positional == nil && fc.namedArgs == nil && fc.parameter != nil {
		// The filter was called with the "name:argument" syntax.
		positional = []IEvaluator{fc.parameter}
	}
	args, err := evaluateArgs(ctx, positional, fc.namedArgs)
	if err != nil {
		return nil, err
	}
	filteredValue, err := ctx.applyFilterArgs(fn, v, args, fc.token)
	if err != nil {
		return nil, updateErrorToken(err, ctx.template, fc.token)
	}
	return filteredValue, nil
}

// executeVal applies the filter to val, through a builtin fast path if there
// is one and no value size limit has to be checked.
func (fc *filterCall) executeVal(val Value, ctx *ExecutionContext) (Value, error) {
	if ctx.render.limits.MaxValueBytes > 0 {
		// Only Execute checks the size of the value a filter creates.
		return fc.executeSlow(val, ctx)
	}
	// The fast path is the variant for use while HTML autoescaping is on.
	if fc.valFilter != nil && (ctx.escapesHTML() || fc.unescapedFunc == nil) && !ctx.template.set.isFilterReplaced(fc.name) {
		if !ctx.escapesHTML() && fc.isAutoescaping {
			val.safe = true
		}
		var param Value
		if fc.parameter != nil {
			var err error
			param, err = evalValue(fc.parameter, ctx)
			if err != nil {
				return Value{}, err
			}
		}
		out, err := fc.valFilter(val, param)
		if err != nil {
			return Value{}, updateErrorToken(err, ctx.template, fc.token)
		}
		return out, nil
	}
	if fc.strFilter != nil && !ctx.template.set.isFilterReplaced(fc.name) {
		if !ctx.escapesHTML() && fc.isAutoescaping {
			val.safe = true
		}
		var param Value
		if fc.parameter != nil {
			var err error
			param, err = evalValue(fc.parameter, ctx)
			if err != nil {
				return Value{}, err
			}
		}
		s, safe, err := fc.strFilter(val, param)
		if err != nil {
			return Value{}, updateErrorToken(err, ctx.template, fc.token)
		}
		if s == "" {
			if safe {
				return *valueSafeEmpty, nil
			}
			return *valueEmpty, nil
		}
		if !safe && s == "s" {
			return *valueStrS, nil
		}
		return Value{val: reflect.ValueOf(s), safe: safe}, nil
	}
	return fc.executeSlow(val, ctx)
}

//go:noinline
func (fc *filterCall) executeSlow(val Value, ctx *ExecutionContext) (Value, error) {
	res, err := fc.Execute(&val, ctx)
	if err != nil {
		return Value{}, err
	}
	if res == nil {
		return Value{}, nil
	}
	return *res, nil
}

// Filter = IDENT | IDENT ":" FilterArg | IDENT "(" FilterArgs ")" | IDENT "|" Filter
func (p *Parser) parseFilter() (*filterCall, error) {
	identToken := p.MatchType(TokenIdentifier)

	// Check filter ident
	if identToken == nil {
		return nil, p.Error("Filter name must be an identifier.", nil)
	}

	canonical := p.template.set.canonicalFilterName(identToken.Val)
	filter := &filterCall{
		token:          identToken,
		name:           identToken.Val,
		canonical:      canonical,
		isAutoescaping: autoescapingFilters[canonical],
	}

	// Check sandbox filter restriction
	if p.template.set.isFilterBanned(identToken.Val) {
		return nil, p.Error(fmt.Sprintf("Usage of filter '%s' is not allowed (sandbox restriction active).", identToken.Val), identToken)
	}

	// Get the appropriate filter function and bind it
	filterFn, filterArgsFn, exists := p.template.set.lookupFilter(identToken.Val)
	if !exists {
		return nil, p.Error(fmt.Sprintf("Filter '%s' does not exist.", identToken.Val), identToken)
	}

	filter.filterFunc = filterFn
	filter.filterArgsFunc = filterArgsFn
	if filterFn != nil && !p.template.set.isFilterReplaced(identToken.Val) {
		filter.unescapedFunc = unescapedFilters[canonical]
		filter.valFilter = builtinValFilters[canonical]
		filter.strFilter = builtinStrFilters[canonical]
		filter.isEscape = canonical == "escape" || canonical == "e"
	}

	// Check for filter-argument (2 tokens needed: ':' ARG)
	if p.Match(TokenSymbol, ":") != nil {
		if p.Peek(TokenSymbol, "}}") != nil {
			return nil, p.Error("Filter parameter required after ':'.", nil)
		}

		// Get filter argument expression
		v, err := p.parseVariableOrLiteral()
		if err != nil {
			return nil, err
		}
		filter.parameter = v
	} else if p.Match(TokenSymbol, "(") != nil {
		// A FilterFunction gets the only argument, positional or named, as its parameter.
		var last IEvaluator
		err := p.parseCallArguments(func(name string, expr IEvaluator) {
			if name == "" {
				filter.args = append(filter.args, expr)
			} else {
				filter.namedArgs = append(filter.namedArgs, namedCallArgument{name: name, value: expr})
			}
			last = expr
		})
		if err != nil {
			return nil, err
		}
		// The filter can be replaced by one of the other kind after parsing, so
		// the parameter is set for every filter.
		switch n := len(filter.args) + len(filter.namedArgs); {
		case n == 1:
			filter.parameter = last
		case n > 1 && filterFn != nil:
			return nil, p.Error(fmt.Sprintf("Too many parameters for filter '%s'.", identToken.Val), identToken)
		}
	}

	return filter, nil
}
