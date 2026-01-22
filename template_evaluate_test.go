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
		name  string
		tpl   string
		want  any
		multi bool
	}{
		{"single variable keeps its type", `{{ n }}`, 42, false},
		{"string variable is autoescaped", `{{ s }}`, "&lt;b&gt;", false},
		{"safe value is not escaped", `{{ safe }}`, "<i>", false},
		{"filter result keeps its type", `{{ n|add:1 }}`, 43, false},
		{"single text node", `a{% if n %}b{% endif %}`, []any{"a", "b"}, true},
		{"mixed nodes", `x{{ n }}`, []any{"x", 42}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
			tpl, err := set.FromString(tt.tpl)
			if err != nil {
				t.Fatalf("FromString: %v", err)
			}
			got, multi, err := tpl.Evaluate(ctx)
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if multi != tt.multi {
				t.Errorf("multinode = %v, want %v", multi, tt.multi)
			}
			if gotList, ok := got.([]any); ok {
				got = gotList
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
		got, _, err := tpl.Evaluate(ctx)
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
		if _, _, err := tpl.Evaluate(ctx); err == nil || !strings.Contains(err.Error(), "render limit exceeded") {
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
		if _, _, err := tpl.Evaluate(ctx); err == nil || !strings.Contains(err.Error(), "render limit exceeded") {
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
		got, _, err := tpl.Evaluate(ctx)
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
