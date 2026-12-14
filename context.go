package pongo2

import (
	"context"
	"errors"
	"fmt"
	"maps"
)

// A Context type provides constants, variables, instances or functions to a template.
//
// pongo2 automatically provides meta-information or functions through the "pongo2"-key.
// Currently, context["pongo2"] contains the following keys:
//  1. version: returns the version string
//
// Template examples for accessing items from your context:
//
//	{{ myconstant }}
//	{{ myfunc("test", 42) }}
//	{{ user.name }}
//	{{ pongo2.version }}
type Context map[string]any

func (c Context) checkForValidIdentifiers() error {
	for k, v := range c {
		if !isValidIdentifier(k) {
			return &Error{
				Sender:    "checkForValidIdentifiers",
				OrigError: fmt.Errorf("context-key '%s' (value: '%+v') is not a valid identifier", k, v),
			}
		}
	}
	return nil
}

func isValidIdentifier(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := range s {
		if !isValidIdentifierChar(s[i]) {
			return false
		}
	}
	return true
}

func isValidIdentifierChar(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') ||
		c == '_'
}

// Update updates this context with the key/value-pairs from another context.
func (c Context) Update(other Context) Context {
	maps.Copy(c, other)
	return c
}

// ExecutionContext holds the runtime state during template rendering.
//
// Custom tags receive this in their Execute() method. Use NewChildExecutionContext
// to create scoped child contexts within tags.
//
// Context hierarchy:
//   - Public: User data (READ-ONLY)
//   - Private: Scoped engine data (copied per child context)
//   - Shared: Global state (same instance across all contexts)
type ExecutionContext struct {
	// The template being executed (provides config, inheritance, and TemplateSet access).
	template *Template

	// Tracks recursive macro call depth; errors if exceeding maxMacroDepth.
	macroDepth int

	// Stops the execution when it is canceled or its deadline passes. See Context().
	goCtx context.Context

	// When true, {{ variable }} output is HTML-escaped. Toggle with {% autoescape %}.
	// The |safe filter bypasses escaping.
	Autoescape bool

	// If this is set to true, variables that resolve to *Template or string values
	// containing template tags are further resolved.
	DeepResolve bool

	// If this is set to true, functions directly assigned as context variables cannot be called.
	DisableContextFunctions bool

	// If this is set to true, functions within context variables (such as struct member functions) cannot be called.
	DisableNestedFunctions bool

	// If this is set to true, struct fields, map keys, and variable names will be treated as case-insensitive.
	IgnoreVariableCase bool

	// Assigns a translation function to be used for the translate tag.
	Translator TranslateFunc

	// User-provided data from Execute(). Treat as READ-ONLY to avoid side effects.
	Public Context

	// Engine-managed scoped data (e.g., "forloop" from {% for %}, variables
	// from {% set %}, or macros). Child contexts receive a copy, enabling
	// isolated modifications.
	Private Context

	// Data shared across all contexts during a single render. Use for cross-scope
	// tag communication.
	Shared Context
}

// noCancel is the context.Context of executions that are not given one. The Template methods
// cannot call context.Background(), because their "context" parameter hides the package name.
var noCancel = context.Background()

var pongo2MetaContext = Context{
	"version": Version,
}

func newExecutionContext(tpl *Template, goCtx context.Context, ctx Context) *ExecutionContext {
	privateCtx := make(Context)

	// Make the pongo2-related funcs/vars available to the context
	privateCtx["pongo2"] = pongo2MetaContext

	// Assign the django-style translation function to allow _("foo") in templates
	if _, existingXlat := ctx["_"]; !existingXlat {
		xlat := fmt.Sprintf
		if tpl.Options.Translator != nil {
			xlat = tpl.Options.Translator
		}
		ctx["_"] = xlat
	}

	return &ExecutionContext{
		template: tpl,
		goCtx:    goCtx,

		Public:                  ctx,
		Private:                 privateCtx,
		Autoescape:              tpl.set.autoescape,
		DeepResolve:             tpl.Options.DeepResolve,
		DisableContextFunctions: tpl.Options.DisableContextFunctions,
		DisableNestedFunctions:  tpl.Options.DisableNestedFunctions,
		IgnoreVariableCase:      tpl.Options.IgnoreVariableCase,
		Translator:              tpl.Options.Translator,
	}
}

// NewChildExecutionContext creates a new execution context that inherits from
// a parent context. The child context shares the same Public context and Shared
// context as the parent, but gets its own Private context (pre-populated with
// copies of the parent's private data). This is useful for custom tags that need
// to create isolated scopes while maintaining access to the template's data.
func NewChildExecutionContext(parent *ExecutionContext) *ExecutionContext {
	newctx := &ExecutionContext{
		template: parent.template,
		goCtx:    parent.goCtx,

		Public:                  parent.Public,
		Private:                 make(Context),
		Autoescape:              parent.Autoescape,
		DeepResolve:             parent.DeepResolve,
		DisableContextFunctions: parent.DisableContextFunctions,
		DisableNestedFunctions:  parent.DisableNestedFunctions,
		IgnoreVariableCase:      parent.IgnoreVariableCase,
		Translator:              parent.Translator,
	}
	newctx.Shared = parent.Shared

	// Copy all existing private items
	newctx.Private.Update(parent.Private)

	return newctx
}

// Context returns the context.Context of the execution. It is the context given to
// ExecuteWriterUnbufferedContext, or context.Background() for the other Execute methods.
// Tags that can run for a long time (for example loops) stop when it is done.
func (ctx *ExecutionContext) Context() context.Context {
	return ctx.goCtx
}

func (ctx *ExecutionContext) Error(msg string, token *Token) error {
	return ctx.OrigError(errors.New(msg), token)
}

func (ctx *ExecutionContext) OrigError(err error, token *Token) error {
	filename := ctx.template.name
	var line, col int
	if token != nil {
		// No tokens available
		// TODO: Add location (from where?)
		filename = token.Filename
		line = token.Line
		col = token.Col
	}
	return &Error{
		Template:  ctx.template,
		Filename:  filename,
		Line:      line,
		Column:    col,
		Token:     token,
		Sender:    "execution",
		OrigError: err,
	}
}

func (ctx *ExecutionContext) Logf(format string, args ...any) {
	ctx.template.set.logf(format, args...)
}
