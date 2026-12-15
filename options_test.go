package pongo2_test

import (
	"strings"
	"testing"

	"github.com/flosch/pongo2/v8"
)

// newBracketSet returns a set with a "bracket" filter that marks its input
// as escaped by wrapping it in brackets.
func newBracketSet(t *testing.T) *pongo2.TemplateSet {
	t.Helper()
	set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
	err := set.RegisterFilter("bracket", func(in, _ *pongo2.Value) (*pongo2.Value, error) {
		return pongo2.AsSafeValue("[" + in.String() + "]"), nil
	})
	if err != nil {
		t.Fatalf("RegisterFilter: %v", err)
	}
	return set
}

func TestOptionsAutoescapeFilter(t *testing.T) {
	ctx := pongo2.Context{"x": "<B>", "y": pongo2.AsSafeValue("<i>")}

	t.Run("set option applies to every autoescape path", func(t *testing.T) {
		set := newBracketSet(t)
		set.Options.AutoescapeFilter = "bracket"
		tpl, err := set.FromString(`{{ x }}|{{ x|lower }}|{% firstof x %}|{{ y }}|{{ x|safe }}|` +
			`{% autoescape off %}{{ x }}{% endautoescape %}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		out, err := tpl.Execute(ctx)
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if want := "[<B>]|[<b>]|[<B>]|<i>|<B>|<B>"; out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	})

	t.Run("escaping builtins leave escaping to the set option", func(t *testing.T) {
		set := newBracketSet(t)
		set.Options.AutoescapeFilter = "bracket"
		tpl, err := set.FromString(`{{ l|join:"," }}|{{ x|linebreaksbr }}|{{ y|linebreaksbr }}|` +
			`{{ x|urlize }}|{{ l|unordered_list }}|{% filter linebreaks %}{{ x }}{% endfilter %}|` +
			`{% autoescape off %}{{ x|linebreaksbr }}{% endautoescape %}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		out, err := tpl.Execute(pongo2.Context{"x": "<B>", "y": pongo2.AsSafeValue("<i>"), "l": []string{"<b>", "c"}})
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		want := "[<b>,c]|[<B>]|<i>|[<B>]|[\t<li><b></li>\n\t<li>c</li>]|<p>[<B>]</p>|<B>"
		if out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	})

	t.Run("template option overrides set option", func(t *testing.T) {
		set := newBracketSet(t)
		tpl, err := set.FromString(`{{ x }}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		tpl.Options.AutoescapeFilter = "bracket"
		out, err := tpl.Execute(ctx)
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if want := "[<B>]"; out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	})

	t.Run("empty name turns escaping off", func(t *testing.T) {
		set := newBracketSet(t)
		set.Options.AutoescapeFilter = ""
		tpl, err := set.FromString(`{{ x }}|{{ l|join:"," }}|{% firstof x %}|{% cycle x y %}|` +
			`{{ x|linebreaksbr }}|{% autoescape on %}{{ x }}{% endautoescape %}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		out, err := tpl.Execute(pongo2.Context{"x": "<B>", "y": "<i>", "l": []string{"<b>", "c"}})
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if want := "<B>|<b>,c|<B>|<B>|<B>|<B>"; out != want {
			t.Errorf("got %q, want %q", out, want)
		}

		tpl, err = set.FromString(`{{ x }}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		got, err := tpl.Evaluate(pongo2.Context{"x": "<B>"})
		if err != nil || got != "<B>" {
			t.Errorf("Evaluate = %#v, %v, want %q", got, err, "<B>")
		}
	})

	t.Run("unknown filter is an error", func(t *testing.T) {
		set := newBracketSet(t)
		set.Options.AutoescapeFilter = "nosuchfilter"
		tpl, err := set.FromString(`{{ x }}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		_, err = tpl.Execute(ctx)
		if err == nil || !strings.Contains(err.Error(), "nosuchfilter") {
			t.Fatalf("got error %v, want an error that names the filter", err)
		}
	})
}

type functionsTestObject struct {
	Field string
}

func (functionsTestObject) Method() string { return "method" }

func TestOptionsDisableFunctions(t *testing.T) {
	ctx := pongo2.Context{
		"f":   func() string { return "f" },
		"obj": functionsTestObject{Field: "field"},
		"m":   map[string]any{"g": func() string { return "g" }},
		"x":   "{{ f() }}",
	}

	tests := []struct {
		name           string
		tpl            string
		disableContext bool
		disableNested  bool
		want           string // empty: the render fails
	}{
		{"context call allowed", `{{ f() }}`, false, true, "f"},
		{"context call disabled", `{{ f() }}`, true, false, ""},
		{"context function without brackets disabled", `{{ f }}`, true, false, ""},
		{"callable test does not call", `{% if f is callable %}y{% endif %}`, true, true, "y"},
		{"method allowed", `{{ obj.Method() }}`, true, false, "method"},
		{"method disabled", `{{ obj.Method() }}`, false, true, ""},
		{"method without brackets disabled", `{{ obj.Method }}`, false, true, ""},
		{"map function disabled", `{{ m.g() }}`, false, true, ""},
		{"field stays usable", `{{ obj.Field }}`, true, true, "field"},
		{"macro is not a context function", `{% macro mac() %}x{% endmacro %}{{ mac() }}`, true, true, "x"},
		{"builtin range is not a context function", `{{ range(2)|join:"," }}`, true, true, "0,1"},
		{"context function named like a builtin is disabled", `{% with range=f %}{{ range() }}{% endwith %}`, true, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
			tpl, err := set.FromString(tt.tpl)
			if err != nil {
				t.Fatalf("FromString: %v", err)
			}
			tpl.Options.DisableContextFunctions = tt.disableContext
			tpl.Options.DisableNestedFunctions = tt.disableNested
			got, err := tpl.Execute(ctx)
			if tt.want == "" {
				if err == nil || !strings.Contains(err.Error(), "function invocation support is disabled") {
					t.Errorf("Execute = %q, %v; want a disabled-function error", got, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("Execute = %q, %v; want %q", got, err, tt.want)
			}
		})
	}

	t.Run("deeply resolved template uses the options of the render", func(t *testing.T) {
		set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
		tpl, err := set.FromString(`{{ x }}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		tpl.Options.DeepResolve = true
		if got, err := tpl.Execute(ctx); err != nil || got != "f" {
			t.Fatalf("Execute = %q, %v; want %q", got, err, "f")
		}
		tpl.Options.DisableContextFunctions = true
		if _, err := tpl.Execute(ctx); err == nil || !strings.Contains(err.Error(), "function invocation support is disabled") {
			t.Errorf("Execute = %v, want a disabled-function error", err)
		}
	})

	t.Run("DeepResolver keeps the options of the set", func(t *testing.T) {
		set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
		set.Options.DisableContextFunctions = true
		dr := set.DeepResolver(ctx)
		if _, err := dr.Evaluate("f()"); err == nil || !strings.Contains(err.Error(), "function invocation support is disabled") {
			t.Errorf("Evaluate = %v, want a disabled-function error", err)
		}
	})

	t.Run("DeepResolver applies all updated options", func(t *testing.T) {
		set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
		dr := set.DeepResolver(ctx)
		dr.UpdateOptions(&pongo2.Options{DisableContextFunctions: true, AutoescapeFilter: "escape"})
		if _, err := dr.Evaluate("f()"); err == nil || !strings.Contains(err.Error(), "function invocation support is disabled") {
			t.Errorf("Evaluate = %v, want a disabled-function error", err)
		}
		dr.UpdateOptions(&pongo2.Options{AutoescapeFilter: "escape"})
		if got, err := dr.Evaluate("x"); err != nil || got.String() != "f" {
			t.Errorf("Evaluate = %v, %v; want %q (DeepResolve stays on)", got, err, "f")
		}
	})
}

type caseTestInner struct {
	Deep string
}

type caseTestObject struct {
	caseTestInner
	Field  string
	secret string
	bar    string
	Bar    string
}

func TestOptionsIgnoreVariableCase(t *testing.T) {
	obj := caseTestObject{caseTestInner{"deep"}, "field", "secret", "unexported", "exported"}
	ctx := pongo2.Context{
		"name": "public",
		"Ab":   1,
		"aB":   2,
		"obj":  obj,
		"ptr":  &obj,
		"m":    map[string]string{"Key": "string map"},
		"a":    map[string]any{"Key": "any map"},
		"i":    map[any]any{"Key": "interface map", 1: "int key"},
		"x":    "{{ NAME }}",
	}

	tests := []struct {
		name string
		tpl  string
		want string // result with IgnoreVariableCase
		off  string // result without IgnoreVariableCase
	}{
		{"context variable", `{{ NAME }}`, "public", ""},
		{"exact context key before folded private key", `{% with Name="private" %}{{ name }}{% endwith %}`, "public", "public"},
		{"lowest key wins", `{{ ab }}`, "1", ""},
		{"struct field", `{{ obj.field }}`, "field", ""},
		{"struct field through pointer", `{{ ptr.FIELD }}`, "field", ""},
		{"embedded field", `{{ obj.deep }}`, "deep", ""},
		{"exported field before unexported exact name", `{{ obj.bar }}`, "exported", ""},
		{"unexported field stays hidden", `{{ obj.Secret }}`, "", ""},
		{"string map key", `{{ m.key }}`, "string map", ""},
		{"any map key", `{{ a.KEY }}`, "any map", ""},
		{"interface map key", `{{ i.key }}`, "interface map", ""},
		{"subscript struct field", `{{ obj["FIELD"] }}`, "field", ""},
		{"subscript map key", `{{ m["kEY"] }}`, "string map", ""},
		{"deeply resolved template", `{{ x }}`, "public", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
			set.Options.DeepResolve = true
			tpl, err := set.FromString(tt.tpl)
			if err != nil {
				t.Fatalf("FromString: %v", err)
			}
			// Off, on, off, on: cached lookups must not leak between modes.
			for _, ignoreCase := range []bool{false, true, false, true} {
				tpl.Options.IgnoreVariableCase = ignoreCase
				want := tt.off
				if ignoreCase {
					want = tt.want
				}
				got, err := tpl.Execute(ctx)
				if err != nil || got != want {
					t.Errorf("IgnoreVariableCase=%v: Execute = %q, %v; want %q", ignoreCase, got, err, want)
				}
			}
		})
	}
}
