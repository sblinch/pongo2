package pongo2_test

import (
	"testing"

	"github.com/flosch/pongo2/v8"
)

// A nil function in the context, in a field or in a map gives an empty value
// when called; it does not panic. A nil "_" is replaced by the default
// translator.
func TestNilFunctionCall(t *testing.T) {
	type holder struct {
		F func(string) string
	}
	ctx := pongo2.Context{
		"_":   pongo2.TranslateFunc(nil),
		"obj": holder{},
		"m":   map[string]func() string{"f": nil},
	}
	set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
	tpl, err := set.FromString(`[{{ _("a %d", 1) }}|{{ obj.F("a") }}|{{ m.f() }}|{% translate "b %d", 2 %}]`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out, err := tpl.Execute(ctx)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if want := "[a 1|||b 2]"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}
