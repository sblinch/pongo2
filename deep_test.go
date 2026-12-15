package pongo2_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/flosch/pongo2/v8"
)

func TestDeepResolver(t *testing.T) {
	ctx := pongo2.Context{
		"n":     5,
		"name":  "World",
		"x":     "{{ y }}",
		"y":     "{{ z }}",
		"z":     3,
		"plain": "no tags",
	}

	tests := []struct {
		name string
		in   any
		want any
	}{
		{"value without tags is kept", "no tags", "no tags"},
		{"variable keeps its type", "{{ n }}", 5},
		{"string variable", "{{ name }}", "World"},
		{"chained strings are resolved", "{{ x }}", 3},
		{"map values", map[string]any{"a": "{{ n }}", "b": "plain"}, map[string]any{"a": 5, "b": "plain"}},
		{"slice items", []any{"{{ name }}", 1}, []any{"World", 1}},
		{"nested containers", map[string]any{"l": []any{"{{ z }}"}}, map[string]any{"l": []any{3}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
			got, err := set.DeepResolver(ctx).Resolve(tt.in)
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			if !reflect.DeepEqual(got.Interface(), tt.want) {
				t.Errorf("Resolve = %#v, want %#v", got.Interface(), tt.want)
			}
		})
	}
}

func TestDeepResolverEvaluate(t *testing.T) {
	set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
	dr := set.DeepResolver(pongo2.Context{"n": 5})

	got, err := dr.Evaluate("n")
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got.Interface() != 5 {
		t.Errorf("Evaluate(n) = %#v, want 5", got.Interface())
	}

	dr.UpdateContext(pongo2.Context{"n": "{{ m }}", "m": 7})
	got, err = dr.Evaluate("n")
	if err != nil {
		t.Fatalf("Evaluate after UpdateContext: %v", err)
	}
	if got.Interface() != 7 {
		t.Errorf("Evaluate(n) after UpdateContext = %#v, want 7", got.Interface())
	}
}

func TestDeepResolverTemplate(t *testing.T) {
	set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
	if err := set.RegisterFilter("upper_escape", func(in *pongo2.Value, _ *pongo2.Value) (*pongo2.Value, error) {
		return pongo2.AsSafeValue(strings.ToUpper(in.String())), nil
	}); err != nil {
		t.Fatal(err)
	}
	tpl, err := set.FromString("{{ s }}")
	if err != nil {
		t.Fatal(err)
	}

	dr := set.DeepResolver(pongo2.Context{"s": "<a>"})
	got, err := dr.Resolve(tpl)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.String() != "&lt;a&gt;" {
		t.Errorf("Resolve(tpl) = %q, want %q", got.String(), "&lt;a&gt;")
	}

	// The nested template uses the autoescape filter of the resolver, and
	// its own options stay unchanged.
	dr.UpdateOptions(&pongo2.Options{AutoescapeFilter: "upper_escape"})
	got, err = dr.Resolve(tpl)
	if err != nil {
		t.Fatalf("Resolve with upper_escape: %v", err)
	}
	if got.String() != "<A>" {
		t.Errorf("Resolve(tpl) with upper_escape = %q, want %q", got.String(), "<A>")
	}
	if tpl.Options.AutoescapeFilter != "escape" || tpl.Options.DeepResolve {
		t.Errorf("template options changed: %+v", *tpl.Options)
	}
}

func TestDeepResolverKeepsWhitespaceOptions(t *testing.T) {
	set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
	set.Options.TrimBlocks = true

	got, err := set.DeepResolver(nil).Resolve("{% if true %}\nx{% endif %}")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.String() != "x" {
		t.Errorf("Resolve = %q, want %q", got.String(), "x")
	}
}

func TestDeepResolverLimits(t *testing.T) {
	cycle := pongo2.Context{"x": "{{ y }}", "y": "{{ x }}"}

	t.Run("depth", func(t *testing.T) {
		set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
		_, err := set.DeepResolver(cycle).Evaluate("x")
		if err == nil || !strings.Contains(err.Error(), "maximum deep resolution depth") {
			t.Fatalf("Evaluate = %v, want depth error", err)
		}
	})

	t.Run("steps are shared by nested templates", func(t *testing.T) {
		set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
		if err := set.SetLimits(pongo2.Limits{MaxSteps: 20}); err != nil {
			t.Fatal(err)
		}
		dr := set.DeepResolver(cycle)
		_, err := dr.Evaluate("x")
		if err == nil || !strings.Contains(err.Error(), "render limit exceeded") {
			t.Fatalf("Evaluate = %v, want step limit error", err)
		}

		// Each call is a render of its own.
		for range 10 {
			if _, err := dr.Evaluate("'{{ 1 }}'"); err != nil {
				t.Fatalf("Evaluate after limit error: %v", err)
			}
		}
	})
}

func TestDeepResolveJoinCountsOutput(t *testing.T) {
	set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
	set.Options.DeepResolve = true
	if err := set.SetLimits(pongo2.Limits{MaxOutputBytes: 15}); err != nil {
		t.Fatal(err)
	}
	tpl, err := set.FromString(`{{ x }}`)
	if err != nil {
		t.Fatal(err)
	}
	ctx := pongo2.Context{"x": "{{ l }}{{ l }}", "l": []string{"abcdefghij"}}
	if _, err := tpl.Evaluate(ctx); err == nil || !strings.Contains(err.Error(), "render limit exceeded") {
		t.Errorf("Evaluate = %v, want an output limit error", err)
	}
}

func TestDeepResolveOption(t *testing.T) {
	sub, err := pongo2.FromString("{{ n }}")
	if err != nil {
		t.Fatal(err)
	}
	ctx := pongo2.Context{
		"n":     5,
		"x":     "{{ y }}",
		"y":     "{{ n }}",
		"multi": "{{ n }}-{{ n }}",
		"sub":   sub,
		"m":     map[string]any{"k": "{{ n }}"},
		"loop1": "{{ loop2 }}",
		"loop2": "{{ loop1 }}",
	}

	tests := []struct {
		name string
		tpl  string
		want string
	}{
		{"chained strings", `{{ x }}`, "5"},
		{"several parts are joined", `{{ multi }}`, "5-5"},
		{"template value", `{{ sub|add:1 }}`, "6"},
		{"map value of a later part", `{{ m.k|add:1 }}`, "6"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
			set.Options.DeepResolve = true
			tpl, err := set.FromString(tt.tpl)
			if err != nil {
				t.Fatalf("FromString: %v", err)
			}
			got, err := tpl.Execute(ctx)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if got != tt.want {
				t.Errorf("Execute = %q, want %q", got, tt.want)
			}

			// Without the option, the value is output as it is.
			tpl.Options.DeepResolve = false
			if got, err := tpl.Execute(ctx); err == nil && got == tt.want {
				t.Errorf("Execute without DeepResolve = %q, want a different result", got)
			}
		})
	}

	t.Run("cycle stops at the depth limit", func(t *testing.T) {
		set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
		set.Options.DeepResolve = true
		// Tests that treat errors as failed lookups pass the depth error on.
		for _, src := range []string{`{{ loop1 }}`, `{{ loop1 is defined }}`, `{{ loop1 is callable }}`} {
			tpl, err := set.FromString(src)
			if err != nil {
				t.Fatal(err)
			}
			_, err = tpl.Execute(ctx)
			if err == nil || !strings.Contains(err.Error(), "maximum deep resolution depth") {
				t.Errorf("%s: Execute = %v, want depth error", src, err)
			}
		}
	})
}

// countingStringer counts the calls of its String method.
type countingStringer struct{ calls *int }

func (s countingStringer) String() string {
	*s.calls++
	return "s"
}

func TestDeepResolveContainers(t *testing.T) {
	resolve := func(t *testing.T, limits pongo2.Limits, v any) (*pongo2.Value, error) {
		t.Helper()
		set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
		if err := set.SetLimits(limits); err != nil {
			t.Fatal(err)
		}
		return set.DeepResolver(nil).Resolve(v)
	}

	t.Run("cyclic value is an error", func(t *testing.T) {
		m := map[string]any{"a": "x"}
		m["self"] = m
		m["again"] = m
		l := []any{"x", nil}
		l[1] = l
		for _, v := range []any{m, map[string]any{"a": "x", "l": l}} {
			if _, err := resolve(t, pongo2.Limits{}, v); err == nil || !strings.Contains(err.Error(), "contains itself") {
				t.Errorf("Resolve = %v, want an error for a value that contains itself", err)
			}
		}
	})

	t.Run("nesting depth is limited", func(t *testing.T) {
		v := any("x")
		for range 1100 {
			v = []any{v}
		}
		if _, err := resolve(t, pongo2.Limits{}, v); err == nil || !strings.Contains(err.Error(), "maximum deep resolution depth") {
			t.Errorf("Resolve = %v, want depth error", err)
		}
	})

	t.Run("items count as steps", func(t *testing.T) {
		v := map[string]any{"a": "x", "l": make([]any, 100)}
		if _, err := resolve(t, pongo2.Limits{MaxSteps: 50}, v); err == nil || !strings.Contains(err.Error(), "render limit exceeded") {
			t.Errorf("Resolve = %v, want step limit error", err)
		}
		if _, err := resolve(t, pongo2.Limits{MaxSteps: 200}, v); err != nil {
			t.Errorf("Resolve: %v", err)
		}
	})

	t.Run("items are not formatted", func(t *testing.T) {
		var calls int
		v := map[string]any{"a": "x", "s": countingStringer{calls: &calls}}
		if _, err := resolve(t, pongo2.Limits{}, v); err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		if calls != 0 {
			t.Errorf("String was called %d times, want 0", calls)
		}
	})
}

// markupStringer is a fmt.Stringer that is not a string.
type markupStringer struct{ s string }

func (m markupStringer) String() string { return m.s }

// TestDeepResolveEscapesOnce checks that a deeply resolved template escapes
// its own variables by the outer autoescape state and that its output is not
// escaped again.
func TestDeepResolveEscapesOnce(t *testing.T) {
	set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
	set.Options.DeepResolve = true
	sub, err := set.FromString("<i>{{ b }}</i>")
	if err != nil {
		t.Fatal(err)
	}
	ctx := pongo2.Context{
		"a":      "{{ b }}",
		"b":      "<x>",
		"markup": "<b>{{ name }}</b>",
		"name":   "<script>",
		"parts":  "{{ str }}{{ b }}",
		"str":    markupStringer{"<y>"},
		"sub":    sub,
	}
	tests := []struct {
		tpl, want string
	}{
		{`{{ a }}`, "&lt;x&gt;"},
		{`{{ b }}`, "&lt;x&gt;"},
		{`{{ sub }}`, "<i>&lt;x&gt;</i>"},
		{`{{ markup }}`, "<b>&lt;script&gt;</b>"},
		{`{{ markup|safe }}`, "<b>&lt;script&gt;</b>"},
		{`{{ parts }}`, "&lt;y&gt;&lt;x&gt;"},
		{`{% autoescape off %}{{ a }}{% endautoescape %}`, "<x>"},
		{`{% autoescape off %}{{ sub }}{% endautoescape %}`, "<i><x></i>"},
		{`{% autoescape off %}{{ markup }}{% endautoescape %}`, "<b><script></b>"},
	}
	for _, tt := range tests {
		tpl, err := set.FromString(tt.tpl)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := tpl.Execute(ctx); err != nil || got != tt.want {
			t.Errorf("%s: Execute = %q, %v; want %q", tt.tpl, got, err, tt.want)
		}
		if got, err := tpl.Evaluate(ctx); err != nil || got != tt.want {
			t.Errorf("%s: Evaluate = %q, %v; want %q", tt.tpl, got, err, tt.want)
		}
	}
	// A DeepResolver has no template that writes the value, so it escapes.
	if got, err := set.DeepResolver(ctx).Evaluate("a"); err != nil || got.String() != "&lt;x&gt;" {
		t.Errorf("DeepResolver.Evaluate = %v, %v; want %q", got, err, "&lt;x&gt;")
	}
}
