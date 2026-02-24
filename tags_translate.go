package pongo2

import (
	"fmt"
)

// TranslateFunc translates msg and formats it with args, like fmt.Sprintf.
type TranslateFunc = func(msg string, args ...any) string

// translatorFuncName is the template variable that holds the translation
// function (see builtinTranslate), for use as {{ _("Page not found") }}.
const translatorFuncName = "_"

// tagTranslateNode represents the {% translate %} tag.
//
// The translate tag translates a message and writes it, or stores it in a
// variable with "as". The translation function is a TranslateFunc set as "_"
// in the context, else Options.Translator. Without one, the message is
// formatted like fmt.Sprintf (see ExecutionContext.translate). Under
// autoescape, the output is escaped as Django does (see translateValue).
//
// Basic usage:
//
//	{% translate "This is the title." %}
//	{% translate myvar %}
//
// With format arguments:
//
//	{% translate "This is %s number %d.", myvar, 7 %}
//
// Storing the result:
//
//	{% translate "This is the title" as the_title %}
//	<title>{{ the_title }}</title>
type tagTranslateNode struct {
	position *Token
	as       string
	msg      IEvaluator
	args     []IEvaluator
}

// builtinTranslate is the builtin translation function "_". It translates
// with Options.Translator and escapes like the translate tag (see
// translateCall).
//
// Usage:
//
//	{{ _("Page %d of %d", page, pages) }}
func builtinTranslate(ctx *ExecutionContext, args []functionCallArgument) (*Value, error) {
	return ctx.translateCall(ctx.Translator, args)
}

// translateCall translates a call of "_" with fn: the first argument is the
// message, the others are its format arguments. It gets the argument
// expressions, because a string-literal message is trusted (see
// translateValue).
func (ctx *ExecutionContext) translateCall(fn TranslateFunc, callArgs []functionCallArgument) (*Value, error) {
	if len(callArgs) == 0 {
		return nil, fmt.Errorf("'%s' expects a message", translatorFuncName)
	}
	msg, err := callArgs[0].Evaluate(ctx)
	if err != nil {
		return nil, err
	}
	args, err := evaluateCallArgs(ctx, callArgs[1:], nil)
	if err != nil {
		return nil, err
	}
	_, isLiteral := callArgs[0].(*stringResolver)
	return ctx.translateValue(fn, msg, isLiteral, args, nil)
}

// translateValue translates msg with fn and formats it with args (see
// translate). When output is escaped, it follows Django: a trusted message (a
// string literal or a safe value) keeps its HTML and only the arguments are
// escaped; any other message is escaped after the translation, together with
// its arguments. The result is then marked safe.
func (ctx *ExecutionContext) translateValue(fn TranslateFunc, msg *Value, isLiteral bool, args []*Value, token *Token) (*Value, error) {
	escapeArgs := ctx.escapesOutput() && (isLiteral || msg.isMarkedSafe())
	if escapeArgs {
		escaped := make([]*Value, len(args))
		for i, arg := range args {
			var err error
			if escaped[i], err = escapeFormatArg(ctx, arg); err != nil {
				return nil, err
			}
		}
		args = escaped
	}
	out, err := ctx.translate(fn, msg.String(), args, token)
	if err != nil {
		return nil, err
	}
	if escapeArgs {
		return AsSafeValue(out), nil
	}
	return autoescapeValue(ctx, AsValue(out))
}

// escapeFormatArg returns arg escaped by the autoescape filter. Numbers and
// booleans stay unchanged, so that verbs such as %d still apply to them.
func escapeFormatArg(ctx *ExecutionContext, arg *Value) (*Value, error) {
	if arg.IsNumber() || arg.IsBool() {
		return arg, nil
	}
	return autoescapeValue(ctx, arg)
}

// translate translates msg with fn and formats it with args. Without fn, it
// formats msg with fmt.Sprintf by the rules of the stringformat filter, but
// allows argument indexes ("%[2]s") for the word order of translations. The
// result must fit the value size limit.
func (ctx *ExecutionContext) translate(fn TranslateFunc, msg string, args []*Value, token *Token) (string, error) {
	goArgs := make([]any, len(args))
	var out string
	if fn != nil {
		// The translator is application code, so it gets the values unchanged.
		for i, arg := range args {
			goArgs[i] = arg.Interface()
		}
		out = fn(msg, goArgs...)
	} else {
		if err := checkFormat("translate", msg, true); err != nil {
			return "", ctx.OrigError(err, token)
		}
		for i, arg := range args {
			goArgs[i] = stringformatArg(arg)
		}
		// Argument indexes can print one argument many times, so check the size first.
		if limit := ctx.render.limits.MaxValueBytes; limit > 0 {
			if err := ctx.checkValueBytes(formatOutputBytes(msg, goArgs, limit), token); err != nil {
				return "", err
			}
		}
		out = fmt.Sprintf(msg, goArgs...)
	}
	if err := ctx.checkValueBytes(len(out), token); err != nil {
		return "", err
	}
	return out, nil
}

// getTranslator returns the translation function: a TranslateFunc set as "_"
// in the context, else Options.Translator, else nil.
func (node *tagTranslateNode) getTranslator(ctx *ExecutionContext) TranslateFunc {
	getTranslateFunc := func(c Context) TranslateFunc {
		if v, ok := c[translatorFuncName]; ok {
			if f, ok := v.(TranslateFunc); ok {
				return f
			}
		}
		return nil
	}

	if f := getTranslateFunc(ctx.Public); f != nil {
		return f
	}
	if f := getTranslateFunc(ctx.Shared); f != nil {
		return f
	}
	if f := getTranslateFunc(ctx.Private); f != nil {
		return f
	}
	return ctx.Translator
}

// Execute translates the message and writes it or assigns it to the "as"
// variable in the private context.
func (node *tagTranslateNode) Execute(ctx *ExecutionContext, writer TemplateWriter) error {
	msg, err := node.msg.Evaluate(ctx)
	if err != nil {
		return err
	}

	var args []*Value
	if len(node.args) > 0 {
		args = make([]*Value, 0, len(node.args))
		for _, arg := range node.args {
			value, err := arg.Evaluate(ctx)
			if err != nil {
				return err
			}
			args = append(args, value)
		}
	}

	_, isLiteral := node.msg.(*stringResolver)
	out, err := ctx.translateValue(node.getTranslator(ctx), msg, isLiteral, args, node.position)
	if err != nil {
		return err
	}

	if node.as != "" {
		ctx.Private[node.as] = out
		return nil
	}
	return writeValue(ctx, writer, *out)
}

// tagTranslateParser parses the {% translate %} tag: a message expression,
// optional comma-separated format arguments and an optional "as name".
func tagTranslateParser(doc *Parser, start *Token, arguments *Parser) (INodeTag, error) {
	node := &tagTranslateNode{position: start}

	// Variable expression
	msg, err := arguments.ParseExpression()
	if err != nil {
		return nil, err
	}
	node.msg = msg

	for {
		if arguments.Match(TokenSymbol, ",") == nil {
			break
		}
		if node.args == nil {
			node.args = make([]IEvaluator, 0, 8)
		}

		v, err := arguments.ParseExpression()
		if err != nil {
			return nil, err
		}
		node.args = append(node.args, v)
	}

	if arguments.Match(TokenKeyword, "as") != nil {
		// Parse alias
		asNameToken := arguments.MatchType(TokenIdentifier)
		if asNameToken == nil {
			return nil, arguments.Error("Expected an identifier.", nil)
		}
		node.as = asNameToken.Val
	}

	//
	// // Parse variable name
	// typeToken := arguments.MatchType(TokenIdentifier)
	// if typeToken == nil {
	// 	return nil, arguments.Error("Expected an identifier.", nil)
	// }
	// node.name = typeToken.Val
	//
	// if arguments.Match(TokenSymbol, "=") == nil {
	// 	return nil, arguments.Error("Expected '='.", nil)
	// }

	// Remaining arguments
	if arguments.Remaining() > 0 {
		return nil, arguments.Error("Malformed 'translate'-tag arguments.", nil)
	}

	return node, nil
}

func init() {
	mustRegisterTag("translate", tagTranslateParser)
}
