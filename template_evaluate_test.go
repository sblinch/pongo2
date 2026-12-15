package pongo2_test

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/flosch/pongo2/v8"
)

func TestTemplateEvaluate(t *testing.T) {
	ctx := pongo2.Context{"n": 42, "s": "<b>", "safe": pongo2.AsSafeValue("<i>")}

	tests := []struct {
		name string
		tpl  string
		want any
	}{
		{"single variable keeps its type", `{{ n }}`, 42},
		{"string variable is autoescaped", `{{ s }}`, "&lt;b&gt;"},
		{"safe value is not escaped", `{{ safe }}`, "<i>"},
		{"filter result keeps its type", `{{ n|add:1 }}`, 43},
		{"list literal items are unwrapped", `{{ [1, n] }}`, []any{1, 42}},
		{"empty template", ``, ""},
		{"string parts are joined", `a{% if n %}b{% endif %}{{ s }}`, "ab&lt;b&gt;"},
		{"mixed nodes", `x{{ n }}`, pongo2.MultiPart{"x", 42}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
			tpl, err := set.FromString(tt.tpl)
			if err != nil {
				t.Fatalf("FromString: %v", err)
			}
			got, err := tpl.Evaluate(ctx)
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}

	t.Run("custom autoescape filter", func(t *testing.T) {
		set := newBracketSet(t)
		set.Options.AutoescapeFilter = "bracket"
		tpl, err := set.FromString(`{{ s }}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		got, err := tpl.Evaluate(ctx)
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		if got != "[<b>]" {
			t.Errorf("got %#v, want %q", got, "[<b>]")
		}
	})

	t.Run("render limits apply", func(t *testing.T) {
		set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
		if err := set.SetLimits(pongo2.Limits{MaxSteps: 2}); err != nil {
			t.Fatalf("SetLimits: %v", err)
		}
		tpl, err := set.FromString(`{{ n }}{{ n }}{{ n }}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		if _, err := tpl.Evaluate(ctx); err == nil || !strings.Contains(err.Error(), "render limit exceeded") {
			t.Errorf("got error %v, want a step limit error", err)
		}

		set = pongo2.NewSet(t.Name()+"-output", &pongo2.DummyLoader{})
		if err := set.SetLimits(pongo2.Limits{MaxOutputBytes: 3}); err != nil {
			t.Fatalf("SetLimits: %v", err)
		}
		tpl, err = set.FromString(`{% for i in "abcdef" %}{{ i }}{% endfor %}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		if _, err := tpl.Evaluate(ctx); err == nil || !strings.Contains(err.Error(), "render limit exceeded") {
			t.Errorf("got error %v, want an output limit error", err)
		}

		// Evaluated strings joined into the result are output too.
		tpl, err = set.FromString(`{{ s }}{{ s }}`)
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		if _, err := tpl.Evaluate(pongo2.Context{"s": "ab"}); err == nil || !strings.Contains(err.Error(), "render limit exceeded") {
			t.Errorf("got error %v, want an output limit error", err)
		}
	})

	t.Run("child template evaluates its blocks", func(t *testing.T) {
		loader := pongo2.NewFSLoader(fstest.MapFS{
			"base.html":  {Data: []byte(`{% block b %}base{% endblock %}`)},
			"child.html": {Data: []byte(`{% extends "base.html" %}{% block b %}{{ n }}{% endblock %}`)},
		})
		set := pongo2.NewSet(t.Name(), loader)
		tpl, err := set.FromFile("child.html")
		if err != nil {
			t.Fatalf("FromFile: %v", err)
		}
		got, err := tpl.Evaluate(ctx)
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		if got != "42" {
			t.Errorf("got %#v, want %q", got, "42")
		}
	})
}

func TestValueEvaluateTemplate(t *testing.T) {
	tpl, err := pongo2.FromString(`{{ n }}`)
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}
	got, err := pongo2.AsValue(tpl).EvaluateTemplate(pongo2.Context{"n": 7})
	if err != nil {
		t.Fatalf("EvaluateTemplate: %v", err)
	}
	if got.Interface() != 7 {
		t.Errorf("got %#v, want 7", got.Interface())
	}
	if got, err := pongo2.AsValue("x").EvaluateTemplate(nil); err != nil || !got.IsNil() {
		t.Errorf("non-template: got %#v, %v; want nil value", got.Interface(), err)
	}
}

// TestValueEvaluateTemplateByValue checks EvaluateTemplate on a Template held
// by value, not by pointer, and on a struct of another type.
func TestValueEvaluateTemplateByValue(t *testing.T) {
	tpl, err := pongo2.FromString(`{{ n }}`)
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}
	// reflect copies the Template, as a context value of type Template does.
	byValue := reflect.ValueOf(tpl).Elem().Interface()
	if got, err := pongo2.AsValue(byValue).EvaluateTemplate(pongo2.Context{"n": 7}); err == nil {
		t.Errorf("Template value: got %#v; want an error", got.Interface())
	}
	got, err := pongo2.AsValue(struct{ N int }{1}).EvaluateTemplate(nil)
	if err != nil || !got.IsNil() {
		t.Errorf("other struct: got %#v, %v; want nil value", got.Interface(), err)
	}
}
