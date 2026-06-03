package pongo2_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/flosch/pongo2/v8"
)

func upperTranslator(msg string, args ...any) string {
	return strings.ToUpper(fmt.Sprintf(msg, args...))
}

func lowerTranslator(msg string, args ...any) string {
	return strings.ToLower(fmt.Sprintf(msg, args...))
}

func newTranslateSet(t *testing.T, translator pongo2.TranslateFunc) *pongo2.TemplateSet {
	t.Helper()
	fs := fstest.MapFS{
		"partial.html": {Data: []byte(`{% translate "partial %s", name %}|{{ _("fn") }}`)},
	}
	set := pongo2.NewSet(t.Name(), pongo2.NewFSLoader(fs))
	set.Options.Translator = translator
	return set
}

func TestTranslateTag(t *testing.T) {
	tests := []struct {
		name       string
		translator pongo2.TranslateFunc
		tpl        string
		ctx        pongo2.Context
		want       string
	}{
		{"translator", upperTranslator, `{% translate "a %s %d", name, 7 %}`, pongo2.Context{"name": "b"}, "A B 7"},
		{"no translator formats", nil, `{% translate "a %s %d", name, 7 %}`, pongo2.Context{"name": "b"}, "a b 7"},
		{"as variable", upperTranslator, `{% translate "a" as x %}[{{ x }}]`, nil, "[A]"},
		{"function with args", upperTranslator, `{{ _("a %s", name) }}`, pongo2.Context{"name": "b"}, "A B"},
		{"function without translator formats", nil, `{{ _("a%d", 2) }}`, nil, "a2"},
		{"context function before translator", upperTranslator, `{{ _("A %s", "B") }}`, pongo2.Context{"_": pongo2.TranslateFunc(lowerTranslator)}, "a b"},
		{"context value of another type", upperTranslator, `{{ _("ab", 2) }}`, pongo2.Context{"_": strings.Repeat}, "abab"},
		{"tag uses context translator", upperTranslator, `{% translate "a %s", name %}`, pongo2.Context{"_": pongo2.TranslateFunc(lowerTranslator), "name": "B"}, "a b"},
		{"tag ignores other context value", upperTranslator, `{% translate "a" %}`, pongo2.Context{"_": strings.Repeat}, "A"},
		{"include inherits translator", upperTranslator, `{% include "partial.html" %}`, pongo2.Context{"name": "b"}, "PARTIAL B|FN"},
		{"output is not escaped", upperTranslator, `{% translate "<b>%s</b>", name %}`, pongo2.Context{"name": "x"}, "<B>X</B>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := newTranslateSet(t, tt.translator)
			tpl, err := set.FromString(tt.tpl)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			out, err := tpl.Execute(tt.ctx)
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			if out != tt.want {
				t.Errorf("got %q, want %q", out, tt.want)
			}
		})
	}
}

// bracketTranslator marks the translated text with brackets.
func bracketTranslator(msg string, args ...any) string {
	return "[" + fmt.Sprintf(msg, args...) + "]"
}

// TestTranslateEscaping checks the escaping rule of Django: a string-literal
// message is trusted, a message from a variable is escaped, and each argument
// is escaped before formatting. All translation forms give the same output.
func TestTranslateEscaping(t *testing.T) {
	ctx := pongo2.Context{
		"x":    "<script>",
		"msg":  "<i>%s</i>",
		"safe": pongo2.AsSafeValue("<b>%s</b>"),
	}
	tests := []struct {
		name string
		tpl  string // the message and arguments of each translation form
		want string
	}{
		{"literal message keeps its HTML", `"<b>hi</b> %s", x`, "<b>hi</b> &lt;script&gt;"},
		{"message from a variable is escaped", `x`, "&lt;script&gt;"},
		{"variable message is escaped with its arguments", `msg, x`, "&lt;i&gt;&lt;script&gt;&lt;/i&gt;"},
		{"safe message is trusted", `safe, x`, "<b>&lt;script&gt;</b>"},
		{"safe argument is not escaped", `"%s", x|safe`, "<script>"},
		{"numbers keep their verbs", `"%d %.1f %t %s", 5, 1.5, true, x`, "5 1.5 true &lt;script&gt;"},
	}
	forms := map[string]string{
		"tag":      `{% translate ARGS %}`,
		"tag as":   `{% translate ARGS as y %}{{ y }}`,
		"function": `{{ _(ARGS) }}`,
	}
	translators := map[string]pongo2.TranslateFunc{"fallback": nil, "translator": bracketTranslator}
	for _, tt := range tests {
		for formName, form := range forms {
			for trName, translator := range translators {
				t.Run(tt.name+"/"+formName+"/"+trName, func(t *testing.T) {
					want := tt.want
					if translator != nil {
						want = "[" + want + "]"
					}
					set := newTranslateSet(t, translator)
					out, err := set.RenderTemplateString(strings.ReplaceAll(form, "ARGS", tt.tpl), ctx)
					if err != nil || out != want {
						t.Errorf("got %q, %v; want %q", out, err, want)
					}
				})
			}
		}
	}

	t.Run("context translation function", func(t *testing.T) {
		set := newTranslateSet(t, nil)
		ctx := pongo2.Context{"x": "<script>", "_": bracketTranslator}
		out, err := set.RenderTemplateString(`{% translate "<b>%s</b>", x %}|{{ _("<b>%s</b>", x) }}|{{ _(x) }}`, ctx)
		if want := "[<b>&lt;script&gt;</b>]|[<b>&lt;script&gt;</b>]|[&lt;script&gt;]"; err != nil || out != want {
			t.Errorf("got %q, %v; want %q", out, err, want)
		}
	})

	t.Run("autoescape off", func(t *testing.T) {
		set := newTranslateSet(t, bracketTranslator)
		out, err := set.RenderTemplateString(`{% autoescape off %}{% translate "<b>%s</b>", x %}|{{ _(x) }}`+
			`{% translate x as y %}{% endautoescape %}|{{ y }}`, ctx)
		if want := "[<b><script></b>]|[<script>]|[&lt;script&gt;]"; err != nil || out != want {
			t.Errorf("got %q, %v; want %q", out, err, want)
		}
	})

	t.Run("custom autoescape filter", func(t *testing.T) {
		set := newTranslateSet(t, bracketTranslator)
		if err := set.RegisterFilter("bracket", func(in, _ *pongo2.Value) (*pongo2.Value, error) {
			return pongo2.AsSafeValue("(" + in.String() + ")"), nil
		}); err != nil {
			t.Fatal(err)
		}
		set.Options.AutoescapeFilter = "bracket"
		out, err := set.RenderTemplateString(`{% translate "<b>%s</b> %d", x, 1 %}|{{ _(x) }}`, ctx)
		if want := "[<b>(<script>)</b> 1]|([<script>])"; err != nil || out != want {
			t.Errorf("got %q, %v; want %q", out, err, want)
		}
	})
}

// TestTranslateDisableContextFunctions checks that DisableContextFunctions
// blocks a translation function in the context, but not the builtin one.
func TestTranslateDisableContextFunctions(t *testing.T) {
	set := newTranslateSet(t, upperTranslator)
	set.Options.DisableContextFunctions = true
	out, err := set.RenderTemplateString(`{{ _("a") }}`, nil)
	if err != nil || out != "A" {
		t.Errorf("builtin: got %q, %v; want %q", out, err, "A")
	}
	_, err = set.RenderTemplateString(`{{ _("a") }}`, pongo2.Context{"_": bracketTranslator})
	if err == nil || !strings.Contains(err.Error(), "function invocation support is disabled") {
		t.Errorf("context: got %v; want a disabled-function error", err)
	}
}

func TestTranslateTagErrors(t *testing.T) {
	set := newTranslateSet(t, upperTranslator)
	for _, src := range []string{
		`{% translate %}`,
		`{% translate "a" as %}`,
		`{% translate "a" b %}`,
		`{% translate "a", %}`,
	} {
		if _, err := set.FromString(src); err == nil {
			t.Errorf("FromString(%q): expected parse error, got nil", src)
		}
	}

	limited := newTranslateSet(t, upperTranslator)
	if err := limited.SetLimits(pongo2.Limits{MaxOutputBytes: 3}); err != nil {
		t.Fatal(err)
	}
	tpl, err := limited.FromString(`{% translate "abcdef" %}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := tpl.Execute(nil); err == nil {
		t.Error("expected output limit error, got nil")
	}
}

func TestTranslateShorthand(t *testing.T) {
	set := newTranslateSet(t, upperTranslator)
	set.Options.EnableTranslatorShorthand = true
	tpl, err := set.FromString(`{% "a %s", name %}|{% "b" as x %}{{ x }}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if out, err := tpl.Execute(pongo2.Context{"name": "c"}); err != nil || out != "A C|B" {
		t.Errorf("got %q, %v; want %q", out, err, "A C|B")
	}

	off := newTranslateSet(t, upperTranslator)
	if _, err := off.FromString(`{% "a" %}`); err == nil {
		t.Error("shorthand without the option: expected parse error, got nil")
	}

	banned := newTranslateSet(t, upperTranslator)
	banned.Options.EnableTranslatorShorthand = true
	if err := banned.BanTag("translate"); err != nil {
		t.Fatal(err)
	}
	_, err = banned.FromString("\n{% \"a\" %}")
	if err == nil {
		t.Fatal("shorthand with banned translate tag: expected parse error, got nil")
	}
	if e, ok := err.(*pongo2.Error); !ok || e.Line != 2 {
		t.Errorf("error %v: want line 2", err)
	}
}

// translateSecret has an unexported field that formatting must not show.
type translateSecret struct {
	Name string
	pw   string
}

// typeTranslator writes the Go types of its arguments.
func typeTranslator(msg string, args ...any) string {
	return msg + fmt.Sprintf(strings.Repeat(" %T", len(args)), args...)
}

func TestTranslateFormatLimits(t *testing.T) {
	ctx := pongo2.Context{
		"u":    translateSecret{"bob", "hunter2"},
		"pu":   &translateSecret{"bob", "hunter2"},
		"long": strings.Repeat("x", 600),
	}
	tests := []struct {
		name       string
		translator pongo2.TranslateFunc
		tpl        string
		want       string // "" for an error; rendered as a template
	}{
		// Arguments are formatted like the stringformat filter formats them.
		{"no unexported fields", nil, `{% translate "%+v", u %}`, `{{ u|stringformat:"%+v" }}`},
		{"no unexported fields through a pointer", nil, `{% translate "%+v", pu %}`, `{{ pu|stringformat:"%+v" }}`},
		{"no Go type names", nil, `{% translate "%T", u %}`, "string"},
		{"argument indexes", nil, `{% translate "%[2]s %[1]s", "a", "b" %}`, "b a"},
		{"argument reused", nil, `{% translate "%[1]s-%[1]s", "a" %}`, "a-a"},
		{"precision cuts the size estimate", nil, `{% translate "%.5[1]s%.5[1]s", long %}`, "xxxxxxxxxx"},
		{"width counts in the size estimate", nil, `{% translate "%400[1]s%400[1]s%400[1]s", "a" %}`, ""},
		{"width cap", nil, `{% translate "%050000d", 1 %}`, ""},
		{"no star width", nil, `{% translate "%*d", 5, 1 %}`, ""},
		{"value size limit", nil, `{% translate "%s%s", long, long %}`, ""},
		{"value size limit for a translator", upperTranslator, `{% translate "%s%s", long, long %}`, ""},
		{"translator gets the values", typeTranslator, `{% autoescape off %}{% translate "t", u, 1 %}{% endautoescape %}`, "t pongo2_test.translateSecret int"},
		{"function translator gets the values", typeTranslator, `{% autoescape off %}{{ _("t", u, 1) }}{% endautoescape %}`, "t pongo2_test.translateSecret int"},
		{"translator gets escaped text", typeTranslator, `{% translate "t", u, 1, true %}`, "t string int bool"},
		{"function value size limit for a translator", upperTranslator, `{{ _("%s%s", long, long) }}`, ""},
		{"function: no Go type names", nil, `{{ _("%T", u) }}`, "string"},
		{"function: argument indexes", nil, `{{ _("%[2]d-%[1]d", 1, 2) }}`, "2-1"},
		{"function: width cap", nil, `{{ _("%0999999999d", 1) }}`, ""},
		{"function: value size limit", nil, `{{ _("%05000d", 1) }}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := newTranslateSet(t, tt.translator)
			if err := set.SetLimits(pongo2.Limits{MaxValueBytes: 1000}); err != nil {
				t.Fatal(err)
			}
			tpl, err := set.FromString(tt.tpl)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			got, err := tpl.Execute(ctx)
			if tt.want == "" {
				if err == nil {
					t.Errorf("got %q, want an error", got)
				}
				return
			}
			want, wantErr := set.RenderTemplateString(tt.want, ctx)
			if wantErr != nil {
				t.Fatalf("render want: %v", wantErr)
			}
			if err != nil || got != want || strings.Contains(got, "hunter2") {
				t.Errorf("got %q, %v; want %q", got, err, want)
			}
		})
	}
}

// An argument index must be digits and "]". fmt scans the rest of the format
// for each "[" without "]", so a long format of them must fail before fmt.
func TestTranslateFormatMalformedIndex(t *testing.T) {
	set := newTranslateSet(t, nil)
	ctx := pongo2.Context{"unclosed": strings.Repeat("%[", 200000)}
	for _, src := range []string{
		`{% translate "%[%[%[", "a" %}`,
		`{% translate unclosed, "a" %}`,
		`{% translate "%[1s", "a" %}`,
		`{% translate "%[x]s", "a" %}`,
		`{% translate "%[]s", "a" %}`,
	} {
		tpl, err := set.FromString(src)
		if err != nil {
			t.Fatalf("%s: parse: %v", src, err)
		}
		if _, err := tpl.Execute(ctx); err == nil || !strings.Contains(err.Error(), "malformed argument index") {
			t.Errorf("%s: got error %v, want a malformed index error", src, err)
		}
	}
}

// A format that prints one argument many times through argument indexes is
// refused before fmt builds a result larger than the value size limit.
func TestTranslateFormatSizeEstimate(t *testing.T) {
	set := newTranslateSet(t, nil)
	if err := set.SetLimits(pongo2.Limits{MaxValueBytes: 10000}); err != nil {
		t.Fatal(err)
	}
	tpl, err := set.FromString(`{% translate f, big %}`)
	if err != nil {
		t.Fatal(err)
	}
	ctx := pongo2.Context{
		"f":   strings.Repeat("%[1]s", 1000),
		"big": strings.Repeat("x", 10000),
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err = tpl.Execute(ctx)
	runtime.ReadMemStats(&after)
	if err == nil || !strings.Contains(err.Error(), "value larger than 10000 bytes") {
		t.Errorf("got error %v, want a value size error", err)
	}
	// The full result would be 10 MB.
	if n := after.TotalAlloc - before.TotalAlloc; n > 1<<20 {
		t.Errorf("allocated %d bytes, want less than 1 MB", n)
	}
}
