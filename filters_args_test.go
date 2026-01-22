package pongo2_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/flosch/pongo2/v8"
)

// describeArgs is a filter that writes its input and arguments.
func describeArgs(in *pongo2.Value, args *pongo2.Args) (*pongo2.Value, error) {
	parts := []string{in.String()}
	for _, v := range args.Values() {
		parts = append(parts, v.String())
	}
	if args.HasNamed("b") {
		parts = append(parts, "b="+args.Named("b").String())
	}
	return pongo2.AsValue(strings.Join(parts, ",")), nil
}

func newArgsSet(t *testing.T) *pongo2.TemplateSet {
	t.Helper()
	set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
	if err := set.RegisterFilterArgs("describe", describeArgs); err != nil {
		t.Fatalf("RegisterFilterArgs: %v", err)
	}
	return set
}

func renderSet(t *testing.T, set *pongo2.TemplateSet, src string, ctx pongo2.Context) (string, error) {
	t.Helper()
	tpl, err := set.FromString(src)
	if err != nil {
		return "", err
	}
	return tpl.Execute(ctx)
}

func TestFilterArgs(t *testing.T) {
	ctx := pongo2.Context{"x": "in", "n": 1}

	t.Run("render", func(t *testing.T) {
		tests := []struct {
			name, src, want string
		}{
			{"positional and named", `{{ x|describe(1, "two", b=n+2) }}`, "in,1,two,b=3"},
			{"no arguments", `{{ x|describe() }}`, "in"},
			{"no argument list", `{{ x|describe }}`, "in"},
			{"colon syntax", `{{ x|describe:"one" }}`, "in,one"},
			{"filtered argument", `{{ x|describe(x|upper) }}`, "in,IN"},
			{"chained", `{{ x|describe(1)|upper }}`, "IN,1"},
			{"plain filter with brackets", `{{ "a,b"|split(",")|join("-") }}`, "a-b"},
			{"plain filter with named argument", `{{ x|default(value="d") }}`, "in"},
			{"plain filter with empty brackets", `{{ x|upper() }}`, "IN"},
			{"filter tag", `{% filter describe:"t" %}body{% endfilter %}`, "body,t"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				out, err := renderSet(t, newArgsSet(t), tt.src, ctx)
				if err != nil {
					t.Fatalf("render: %v", err)
				}
				if out != tt.want {
					t.Errorf("got %q, want %q", out, tt.want)
				}
			})
		}
	})

	t.Run("parse errors", func(t *testing.T) {
		tests := []struct {
			name, src, want string
		}{
			{"plain filter with two arguments", `{{ x|default(1, 2) }}`, "Too many parameters"},
			{"positional after named", `{{ x|describe(b=1, 2) }}`, "Positional argument after named argument"},
			{"named argument twice", `{{ x|describe(b=1, b=2) }}`, "given more than once"},
			{"missing bracket", `{{ x|describe(1 }}`, ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := newArgsSet(t).FromString(tt.src)
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Errorf("got error %v, want one containing %q", err, tt.want)
				}
			})
		}
	})

	t.Run("banned filter", func(t *testing.T) {
		set := newArgsSet(t)
		if err := set.BanFilter("describe"); err != nil {
			t.Fatalf("BanFilter: %v", err)
		}
		if _, err := set.FromString(`{{ x|describe(1) }}`); err == nil {
			t.Error("a banned filter must be rejected")
		}
	})

	t.Run("registry", func(t *testing.T) {
		set := newArgsSet(t)
		if !set.FilterExists("describe") {
			t.Error("FilterExists must find an args filter")
		}
		if err := set.RegisterFilter("describe", nil); err == nil {
			t.Error("RegisterFilter must refuse the name of an args filter")
		}
		if err := set.RegisterFilterArgs("upper", describeArgs); err == nil {
			t.Error("RegisterFilterArgs must refuse the name of a filter")
		}
		if err := set.RegisterFilterArgs("new", nil); err == nil {
			t.Error("RegisterFilterArgs must refuse a nil function")
		}
		if err := set.ReplaceFilterArgs("nosuchfilter", describeArgs); err == nil {
			t.Error("ReplaceFilterArgs must refuse an unknown filter")
		}
	})

	t.Run("apply from Go", func(t *testing.T) {
		set := newArgsSet(t)
		out, err := set.ApplyFilter("describe", pongo2.AsValue("in"), pongo2.AsValue(1))
		if err != nil || out.String() != "in,1" {
			t.Errorf("ApplyFilter = %v, %v; want in,1", out, err)
		}
		out, err = set.ApplyFilterArgs("describe", pongo2.AsValue("in"),
			pongo2.NewArgs(set, map[string]*pongo2.Value{"b": pongo2.AsValue(2)}, pongo2.AsValue(1)))
		if err != nil || out.String() != "in,1,b=2" {
			t.Errorf("ApplyFilterArgs = %v, %v; want in,1,b=2", out, err)
		}
		out, err = set.ApplyFilterArgs("upper", pongo2.AsValue("in"), nil)
		if err != nil || out.String() != "IN" {
			t.Errorf("ApplyFilterArgs(upper) = %v, %v; want IN", out, err)
		}
		_, err = set.ApplyFilterArgs("default", pongo2.AsValue("in"), pongo2.NewArgs(set, nil, pongo2.AsValue(1), pongo2.AsValue(2)))
		if !errors.Is(err, pongo2.ErrArgCount) {
			t.Errorf("ApplyFilterArgs with two arguments for a plain filter: got %v, want ErrArgCount", err)
		}
	})

	t.Run("replace after compile", func(t *testing.T) {
		set := newArgsSet(t)
		tpl, err := set.FromString(`{{ x|upper(1) }}|{{ x|describe:2 }}|{{ x|describe(3) }}|{{ x|describe(b=4) }}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		if err := set.ReplaceFilterArgs("upper", describeArgs); err != nil {
			t.Fatalf("ReplaceFilterArgs: %v", err)
		}
		if err := set.ReplaceFilter("describe", func(in, param *pongo2.Value) (*pongo2.Value, error) {
			return pongo2.AsValue(fmt.Sprintf("plain:%s:%s", in, param)), nil
		}); err != nil {
			t.Fatalf("ReplaceFilter: %v", err)
		}
		out, err := tpl.Execute(ctx)
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if want := "in,1|plain:in:2|plain:in:3|plain:in:4"; out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	})

	t.Run("escape replaced by an args filter", func(t *testing.T) {
		set := newArgsSet(t)
		if err := set.ReplaceFilterArgs("escape", func(in *pongo2.Value, _ *pongo2.Args) (*pongo2.Value, error) {
			return pongo2.AsSafeValue("E:" + in.String()), nil
		}); err != nil {
			t.Fatalf("ReplaceFilterArgs: %v", err)
		}
		out, err := renderSet(t, set, `{{ s }}|{{ s|e }}`, pongo2.Context{"s": "<"})
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if want := "E:<|E:<"; out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	})

	t.Run("value size limit", func(t *testing.T) {
		set := newArgsSet(t)
		if err := set.SetLimits(pongo2.Limits{MaxValueBytes: 5}); err != nil {
			t.Fatalf("SetLimits: %v", err)
		}
		_, err := renderSet(t, set, `{{ x|describe("long argument") }}`, ctx)
		if err == nil || !strings.Contains(err.Error(), "render limit exceeded") {
			t.Errorf("got error %v, want a value size limit error", err)
		}
	})
}

func TestExpectArgs(t *testing.T) {
	two := pongo2.NewArgs(nil, nil, pongo2.AsValue(1), pongo2.AsValue(2))
	if err := pongo2.ExpectArgs("filter", "f", 1, 2, two); err != nil {
		t.Errorf("ExpectArgs(1-2) with 2 arguments: %v", err)
	}
	if err := pongo2.ExpectArgs("filter", "f", 0, 1, two); !errors.Is(err, pongo2.ErrArgCount) {
		t.Errorf("ExpectArgs(0-1) with 2 arguments: got %v, want ErrArgCount", err)
	}

	named := pongo2.NewArgs(nil, map[string]*pongo2.Value{"b": pongo2.AsValue(2)}, pongo2.AsValue(1))
	if err := pongo2.ExpectNamedArgs("filter", "f", []string{"a", "b"}, nil, named); err != nil {
		t.Errorf("ExpectNamedArgs(a, b) with a positional and b named: %v", err)
	}
	if err := pongo2.ExpectNamedArgs("filter", "f", []string{"a", "c"}, nil, named); !errors.Is(err, pongo2.ErrArgName) {
		t.Errorf("ExpectNamedArgs(a, c) with b named: got %v, want ErrArgName", err)
	}
}

// Aliases of builtin filters can only be made during package initialization.
func init() {
	for name, alias := range map[string]string{
		"urlize":       "test_linkify",
		"join":         "test_glue",
		"linebreaksbr": "test_nl2br",
		"safe":         "test_raw",
	} {
		if err := pongo2.AliasBuiltinFilter(name, alias); err != nil {
			panic(err)
		}
	}
}

func TestAliasBuiltinFilter(t *testing.T) {
	if err := pongo2.AliasBuiltinFilter("upper", "lower"); err == nil {
		t.Error("AliasBuiltinFilter to an existing name: got no error")
	}
	if err := pongo2.AliasBuiltinFilter("no_such_filter", "test_other"); err == nil {
		t.Error("AliasBuiltinFilter of a missing filter: got no error")
	}

	ctx := pongo2.Context{
		"s": "<b>x</b>\nhttp://a.com",
		"l": []string{"<b>", "&"},
	}
	tests := []struct {
		name, tpl, want string
	}{
		{"join unescaped variant", `{% autoescape off %}{{ l|test_glue:"," }}{% endautoescape %}`, "<b>,&"},
		{"linebreaksbr trusts input without autoescaping", `{% autoescape off %}{{ s|test_nl2br }}{% endautoescape %}`, "<b>x</b><br />http://a.com"},
		{"filter tag", `{% autoescape off %}{% filter test_nl2br %}{{ s }}{% endfilter %}{% endautoescape %}`, "<b>x</b><br />http://a.com"},
		{"escaping like the aliased filter", `{{ l|test_glue:"," }}`, "&lt;b&gt;,&amp;"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tpl, err := pongo2.FromString(tt.tpl)
			if err != nil {
				t.Fatalf("FromString: %v", err)
			}
			got, err := tpl.Execute(ctx)
			if err != nil || got != tt.want {
				t.Errorf("Execute = %q, %v; want %q", got, err, tt.want)
			}
		})
	}

	t.Run("sandbox", func(t *testing.T) {
		set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
		if err := set.BanFilter("safe"); err != nil {
			t.Fatalf("BanFilter: %v", err)
		}
		if _, err := set.FromString(`{{ s|test_raw }}`); err == nil {
			t.Error("alias of a banned filter: got no error")
		}
		for _, src := range []string{`{{ s|test_linkify:false }}`, `{% filter test_linkify:false %}{{ s }}{% endfilter %}`} {
			tpl, err := set.FromString(src)
			if err != nil {
				t.Fatalf("FromString(%q): %v", src, err)
			}
			if got, err := tpl.Execute(ctx); err == nil {
				t.Errorf("%s: got %q, want the sandbox error", src, got)
			}
		}
	})
}
