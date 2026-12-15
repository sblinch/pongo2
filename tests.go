package pongo2

import (
	"fmt"
	"reflect"
)

// TestFunction is the type test functions must fulfil
type TestFunction func(in *Value, args *Args) (bool, error)

var tests map[string]TestFunction

func init() {
	tests = make(map[string]TestFunction)
}

// TestExists returns true if the given test is already registered
func TestExists(name string) bool {
	_, existing := tests[name]
	return existing
}

// RegisterTest registers a new test. If there's already a test with the same
// name, RegisterTest will panic. You usually want to call this
// function in the test's init() function:
// http://golang.org/doc/effective_go.html#init
func RegisterTest(name string, fn TestFunction) error {
	if TestExists(name) {
		return fmt.Errorf("test with name '%s' is already registered", name)
	}
	tests[name] = fn
	return nil
}

// ReplaceTest replaces an already registered test with a new implementation. Use this
// function with caution since it allows you to change existing test behaviour.
func ReplaceTest(name string, fn TestFunction) error {
	if !TestExists(name) {
		return fmt.Errorf("test with name '%s' does not exist (therefore cannot be overridden)", name)
	}
	tests[name] = fn
	return nil
}

// MustPerformTest behaves like PerformTest, but panics on an error.
func MustPerformTest(name string, value *Value, args *Args) bool {
	val, err := PerformTest(name, value, args)
	if err != nil {
		panic(err)
	}
	return val
}

// PerformTest performs a test on a given value using the given parameters.
// Returns a bool or an error. Nil args means no arguments.
func PerformTest(name string, value *Value, args *Args) (bool, error) {
	fn, existing := tests[name]
	if !existing {
		return false, &Error{
			Sender:    "performtest",
			OrigError: fmt.Errorf("test with name '%s' not found", name),
		}
	}
	if args == nil {
		args = emptyArgs
	}

	return fn(value, args)
}

type testCall struct {
	token *Token

	name      string
	args      []IEvaluator
	namedArgs []namedCallArgument

	term IEvaluator
	// callable resolves term without calling the function it names (for the "callable" test).
	callable *variableResolver

	negate   bool
	testFunc TestFunction
}

func (expr *testCall) FilterApplied(name string) bool {
	return expr.term.FilterApplied(name)
}

func (expr *testCall) GetPositionToken() *Token {
	return expr.term.GetPositionToken()
}

func (expr *testCall) Execute(ctx *ExecutionContext, writer TemplateWriter) error {
	return executeEvaluator(expr, ctx, writer)
}

func (tc *testCall) Evaluate(ctx *ExecutionContext) (*Value, error) {
	passed := false
	undefined := false
	switch tc.name {
	case "undefined":
		// undefined and defined are implemented here because they require access to ctx
		undefined = true
		fallthrough
	case "defined":
		// Any error other than one that stops the render is a failed lookup.
		resolved, err := tc.term.Evaluate(ctx)
		if stopsRender(err) {
			return nil, err
		}
		passed = err == nil && resolved.getResolvedValue().IsValid()
		if undefined {
			passed = !passed
		}
	case "escaped":
		// escaped is implemented here because the final value decides, like for autoescape
		vv, err := tc.term.Evaluate(ctx)
		if stopsRender(err) {
			return nil, err
		}
		passed = err == nil && vv.isMarkedSafe()

	case "filter":
		// filter is implemented here because it needs the filters of the template set
		name, err := tc.term.Evaluate(ctx)
		if err != nil {
			return nil, err
		}
		args, err := evaluateArgs(ctx, tc.args, tc.namedArgs)
		if err != nil {
			return nil, err
		}
		if err := ExpectArgs("test", "filter", 0, 0, args); err != nil {
			return nil, updateErrorToken(err, ctx.template, tc.token)
		}
		set := ctx.template.set
		passed = set.FilterExists(name.String()) && !set.isFilterBanned(name.String())

	case "callable":
		// callable needs the function itself, which variableResolver.Evaluate calls
		// even without brackets
		if tc.callable == nil {
			return AsValue(false), nil
		}
		f, err := tc.callable.Evaluate(ctx)
		if stopsRender(err) {
			return nil, err
		}
		if err != nil {
			return AsValue(false), nil
		}
		return AsValue(f.getResolvedValue().Kind() == reflect.Func), nil

	default:
		t, err := tc.term.Evaluate(ctx)
		if err != nil {
			return nil, err
		}

		args, err := evaluateArgs(ctx, tc.args, tc.namedArgs)
		if err != nil {
			return nil, err
		}

		passed, err = PerformTest(tc.name, t, args)
		if err != nil {
			return nil, updateErrorToken(err, ctx.template, tc.token)
		}

	}
	if tc.negate {
		passed = !passed
	}
	return AsValue(passed), nil
}

func (p *Parser) parseTest(term IEvaluator) (IEvaluator, error) {
	negate := false
	if t := p.MatchOne(TokenKeyword, "not"); t != nil {
		negate = true
	}

	identToken := p.MatchType(TokenIdentifier)
	if identToken == nil {
		// allow ==, >=, etc as test names
		identToken = p.MatchType(TokenSymbol)
	}
	if identToken == nil {
		// allow true/false as test names
		identToken = p.MatchType(TokenKeyword)
	}

	// Check filter ident
	if identToken == nil {
		return nil, p.Error("Test name must be an identifier.", nil)
	}

	test := &testCall{
		token:  identToken,
		name:   identToken.Val,
		term:   term,
		negate: negate,
	}

	// Value the appropriate tests function and bind it
	testFn, exists := tests[identToken.Val]
	if !exists {
		return nil, p.Error(fmt.Sprintf("Test '%s' does not exist.", identToken.Val), identToken)
	}

	test.testFunc = testFn
	if test.name == "callable" {
		test.callable = uncalledResolver(term)
	}

	if p.Match(TokenSymbol, "(") != nil {
		err := p.parseCallArguments(func(name string, expr IEvaluator) {
			if name == "" {
				test.args = append(test.args, expr)
			} else {
				test.namedArgs = append(test.namedArgs, namedCallArgument{name: name, value: expr})
			}
		})
		if err != nil {
			return nil, err
		}

	} else if p.PeekType(TokenIdentifier) != nil || p.PeekType(TokenString) != nil || p.PeekType(TokenNumber) != nil || p.PeekType(TokenNil) != nil {
		arg, err := p.parseVariableOrLiteral()
		if err != nil {
			return nil, err
		}
		test.args = []IEvaluator{arg}
	}

	return test, nil
}

// uncalledResolver returns a copy of the variable that term reads, which does
// not call the function that the variable names. It returns nil if term is
// not a variable.
func uncalledResolver(term IEvaluator) *variableResolver {
	if nfv, ok := term.(*nodeFilteredVariable); ok {
		term = nfv.resolver
	}
	vr, ok := term.(*variableResolver)
	if !ok {
		return nil
	}
	uncalled := *vr
	uncalled.keepLastFunc = true
	return &uncalled
}
