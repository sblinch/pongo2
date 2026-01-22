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
		got, _, err := tpl.Evaluate(pongo2.Context{"x": "<B>"})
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
