package pongo2_test

import (
	"testing"

	"github.com/flosch/pongo2/v8"
)

func TestAliasFilter(t *testing.T) {
	set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
	repeat := func(in *pongo2.Value, args *pongo2.Args) (*pongo2.Value, error) {
		return pongo2.AsValue(in.String() + args.Get(0, "sep").String() + in.String()), nil
	}
	if err := set.RegisterFilterArgs("twice", repeat); err != nil {
		t.Fatal(err)
	}
	for name, alias := range map[string]string{"upper": "strtoupper", "twice": "double"} {
		if err := set.AliasFilter(name, alias); err != nil {
			t.Fatalf("AliasFilter(%q, %q): %v", name, alias, err)
		}
	}

	render := func(src string) string {
		t.Helper()
		tpl, err := set.FromString(src)
		if err != nil {
			t.Fatalf("parse %q: %v", src, err)
		}
		out, err := tpl.Execute(nil)
		if err != nil {
			t.Fatalf("execute %q: %v", src, err)
		}
		return out
	}
	if got := render(`{{ "ab"|strtoupper }}|{{ "x"|double("-") }}|{{ "y"|double(sep="+") }}`); got != "AB|x-x|y+y" {
		t.Errorf("aliases: got %q", got)
	}

	if err := set.AliasFilter("no_such_filter", "other"); err == nil {
		t.Error("alias of a missing filter: expected error, got nil")
	}
	if err := set.AliasFilter("upper", "lower"); err == nil {
		t.Error("alias over an existing filter: expected error, got nil")
	}
	if !set.FilterExists("lower") || render(`{{ "AB"|lower }}`) != "ab" {
		t.Error("refused alias changed the existing filter")
	}

	if err := set.ReplaceFilter("strtoupper", func(in, _ *pongo2.Value) (*pongo2.Value, error) {
		return pongo2.AsValue("replaced"), nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := render(`{{ "ab"|upper }}|{{ "ab"|strtoupper }}`); got != "AB|replaced" {
		t.Errorf("after ReplaceFilter of the alias: got %q, want %q", got, "AB|replaced")
	}
}

// TestAliasFilterRules tests that an alias gets the escaping, sandbox and
// replacement rules of the filter it names.
func TestAliasFilterRules(t *testing.T) {
	ctx := pongo2.Context{
		"s": "<b>x</b> http://a.com",
		"l": []string{"<b>", "&"},
	}
	newSet := func(t *testing.T) *pongo2.TemplateSet {
		t.Helper()
		set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
		for name, alias := range map[string]string{"urlize": "link", "join": "implode", "safe": "raw"} {
			if err := set.AliasFilter(name, alias); err != nil {
				t.Fatalf("AliasFilter(%q, %q): %v", name, alias, err)
			}
		}
		if err := set.AliasFilter("implode", "glue"); err != nil {
			t.Fatalf("AliasFilter of an alias: %v", err)
		}
		return set
	}
	render := func(t *testing.T, set *pongo2.TemplateSet, src string) (string, error) {
		t.Helper()
		tpl, err := set.FromString(src)
		if err != nil {
			return "", err
		}
		return tpl.Execute(ctx)
	}

	t.Run("escaping", func(t *testing.T) {
		set := newSet(t)
		got, err := render(t, set, `{% autoescape off %}{{ l|implode:"," }}{{ l|glue:"," }}{% endautoescape %}`)
		if want := "<b>,&<b>,&"; err != nil || got != want {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	})

	t.Run("sandbox", func(t *testing.T) {
		set := newSet(t)
		if err := set.BanFilter("safe"); err != nil {
			t.Fatalf("BanFilter: %v", err)
		}
		if err := set.BanFilter("join"); err != nil {
			t.Fatalf("BanFilter: %v", err)
		}
		for _, src := range []string{`{{ s|raw }}`, `{{ l|implode:"," }}`, `{{ l|glue:"," }}`} {
			if _, err := set.FromString(src); err == nil {
				t.Errorf("%s: alias of a banned filter got no error", src)
			}
		}
		if got, err := render(t, set, `{{ s|link:false }}`); err == nil {
			t.Errorf("urlize alias without escaping: got %q, want the sandbox error", got)
		}
		if err := set.AliasFilter("safe", "trusted"); err == nil {
			t.Error("AliasFilter of a banned filter: got no error")
		}
	})

	t.Run("alias of a replaced filter", func(t *testing.T) {
		set := newSet(t)
		if err := set.ReplaceFilter("upper", func(in, _ *pongo2.Value) (*pongo2.Value, error) {
			return pongo2.AsValue("replaced"), nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := set.AliasFilter("upper", "up"); err != nil {
			t.Fatal(err)
		}
		if got, err := render(t, set, `{{ "ab"|up }}`); err != nil || got != "replaced" {
			t.Errorf("got %q, %v; want %q", got, err, "replaced")
		}
	})
}
