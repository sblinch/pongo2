package pongo2

import (
	"errors"
	"fmt"
	"strconv"
)

// Args contains the arguments passed to filters.
type Args struct {
	// TemplateSet is included so that filters (such as map) can invoke other filters
	set *TemplateSet
	// positional arguments
	args []*Value
	// named arguments
	kwArgs map[string]*Value
}

// NewArgs creates a new Args object containing the specified arguments. named and args may both be nil
// (the zero value of Args is valid).
func NewArgs(set *TemplateSet, named map[string]*Value, args ...*Value) *Args {
	return &Args{
		set:    set,
		args:   args,
		kwArgs: named,
	}
}

// Len returns the number of positional arguments
func (a *Args) Len() int {
	return len(a.args)
}

// First returns the first positional argument (or an empty Value if no arguments exist)
func (a *Args) First() *Value {
	return a.Value(0)
}

// TemplateSet returns the template set of the template that passed the
// arguments, or nil.
func (a *Args) TemplateSet() *TemplateSet {
	return a.set
}

// Get returns the positional argument at index i or (if index i does not exist) the named argument with the given name.
// If neither exists, an empty Value is returned.
func (a *Args) Get(i int, name string) *Value {
	v, _ := a.GetExists(i, name)
	return v
}

// GetDefault is like Get, but returns dfl as a Value if the argument does not exist.
func (a *Args) GetDefault(i int, name string, dfl interface{}) *Value {
	v, exists := a.GetExists(i, name)
	if !exists {
		v = AsValue(dfl)
	}
	return v
}

// GetExists returns the positional argument at index i or (if index i does not exist) the named argument with the given
// name, and a boolean indicating whether the argument existed. If neither exists, an empty Value is returned.
func (a *Args) GetExists(i int, name string) (*Value, bool) {
	if i >= 0 && i < len(a.args) {
		return a.args[i], true
	}
	if len(a.kwArgs) > 0 {
		if v, exists := a.kwArgs[name]; exists {
			return v, true
		}
	}
	return emptyValue, false
}

// Value returns the positional argument at index i (or an empty Value if the index is invalid)
func (a *Args) Value(i int) *Value {
	v, _ := a.ValueExists(i)
	return v
}

var emptyValue = &Value{}

// ValueExists returns the positional argument at index i (or an empty Value if the index is invalid) and a boolean
// indicating whether the index was valid
func (a *Args) ValueExists(i int) (*Value, bool) {
	if a != nil && i >= 0 && i < len(a.args) {
		return a.args[i], true
	} else {
		return emptyValue, false
	}
}

// Values returns the raw list of positional arguments. This may be nil if no position arguments were passed.
func (a *Args) Values() []*Value {
	return a.args
}

// Named returns the named argument with the given name, or an empty Value if it was not passed.
func (a *Args) Named(name string) *Value {
	if len(a.kwArgs) > 0 {
		if v, exists := a.kwArgs[name]; exists {
			return v
		}
	}

	return emptyValue
}

// HasNamed checks whether the named argument with the given name was passed.
func (a *Args) HasNamed(name string) bool {
	if len(a.kwArgs) > 0 {
		_, exists := a.kwArgs[name]
		return exists
	}

	return false
}

// NamedExists returns the named argument with the given name and true, or an empty Value and false if it was not
// passed.
func (a *Args) NamedExists(name string) (*Value, bool) {
	if len(a.kwArgs) > 0 {
		if v, exists := a.kwArgs[name]; exists {
			return v, true
		}
	}
	return emptyValue, false
}

// Map returns the raw map of named arguments. This may be nil if no named arguments were passed.
func (a *Args) Map() map[string]*Value {
	return a.kwArgs
}

var emptyArgs = &Args{}

// evaluateArgs evaluates the positional and named arguments of a filter call.
func evaluateArgs(ctx *ExecutionContext, positional []IEvaluator, named []namedCallArgument) (*Args, error) {
	if len(positional) == 0 && len(named) == 0 {
		return emptyArgs, nil
	}
	args := &Args{set: ctx.template.set}
	if len(positional) > 0 {
		args.args = make([]*Value, 0, len(positional))
		for _, parameter := range positional {
			param, err := parameter.Evaluate(ctx)
			if err != nil {
				return nil, err
			}
			args.args = append(args.args, param)
		}
	}
	if len(named) > 0 {
		args.kwArgs = make(map[string]*Value, len(named))
		for _, parameter := range named {
			param, err := parameter.value.Evaluate(ctx)
			if err != nil {
				return nil, err
			}
			args.kwArgs[parameter.name] = param
		}
	}
	return args, nil
}

// ErrArgCount is wrapped by the error of ExpectArgs and ExpectNamedArgs for a wrong number of arguments.
var ErrArgCount = errors.New("invalid parameter count")

// ExpectArgs asserts that the number of positional arguments is between min and max inclusive, otherwise it returns an
// Error. Only positional (not named) arguments are considered.
func ExpectArgs(typ, name string, min, max int, args *Args) error {
	argLen := args.Len()
	if argLen < min || (max != -1 && argLen > max) {
		var argRange string
		if min == max {
			argRange = strconv.Itoa(min)
		} else if max == -1 {
			argRange = fmt.Sprintf("at least %d", min)
		} else {
			argRange = fmt.Sprintf("%d-%d", min, max)
		}
		return &Error{
			Sender:    fmt.Sprintf("%s:%s", typ, name),
			OrigError: fmt.Errorf("%w: %s %s expected %s parameter(s), received %d", ErrArgCount, typ, name, argRange, argLen),
		}
	}
	return nil
}

// ErrArgName is wrapped by the error of ExpectNamedArgs for an unknown argument name.
var ErrArgName = errors.New("invalid parameter name")

// ExpectNamedArgs works similarly to ExpectArgs, but instead of specifying min/max, the required and optional arguments
// are specified by name. For example, required={"foo","bar","baz"} indicates that 3 positional arguments OR 0-3
// positional arguments supplemented by the remaining named arguments (such as f(1,bar=2,baz=3)) are required.
func ExpectNamedArgs(typ, name string, required []string, optional []string, args *Args) error {
	requiredCount := len(required)
	optionalCount := len(optional)
	totalCount := requiredCount + optionalCount

	if len(args.kwArgs) > 0 {
		for argName := range args.kwArgs {
			valid := false
			if len(required) > 0 {
				for _, name := range required {
					if name == argName {
						valid = true
						break
					}
				}
			}
			if !valid && len(optional) > 0 {
				for _, name := range optional {
					if name == argName {
						valid = true
						break
					}
				}
			}
			if !valid {
				return &Error{
					Sender:    fmt.Sprintf("%s:%s", typ, name),
					OrigError: fmt.Errorf("%w: %s", ErrArgName, argName),
				}
			}
		}
	}

	argLen := args.Len()

	invalid := false
	if argLen == requiredCount {
		return nil
	} else if argLen > totalCount {
		invalid = true
	} else if argLen < requiredCount {
		required = required[argLen:]
		for _, name := range required {
			if !args.HasNamed(name) {
				invalid = true
				break
			}
		}
	}

	if !invalid {
		return nil
	}

	var argRange string
	if requiredCount == totalCount {
		argRange = strconv.Itoa(requiredCount)
	} else {
		argRange = fmt.Sprintf("%d-%d", requiredCount, totalCount)
	}
	return &Error{
		Sender:    fmt.Sprintf("%s:%s", typ, name),
		OrigError: fmt.Errorf("%w: %s %s expected %s parameter(s), received %d", ErrArgCount, typ, name, argRange, argLen),
	}
}
