package pongo2

import (
	"reflect"
	"strings"
	"testing"
)

// evaluateDictLiteral parses src with parseDict and evaluates it.
func evaluateDictLiteral(t *testing.T, set *TemplateSet, src string, public Context) (*Value, error) {
	t.Helper()
	tokens, err := lex("dict", "{{ "+src+" }}")
	if err != nil {
		t.Fatalf("lex: %v", err)
	}
	tpl, err := set.FromString("")
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}
	p := newParser("dict", tokens[1:len(tokens)-1], tpl)
	expr, err := p.parseDict()
	if err != nil {
		return nil, err
	}
	return expr.Evaluate(newExecutionContext(tpl, public))
}

func TestDictLiteral(t *testing.T) {
	set := NewSet(t.Name(), &DummyLoader{})
	v, err := evaluateDictLiteral(t, set, `{'a': 1, b: n|add:1, 3: "x"}`, Context{"n": 5})
	if err != nil {
		t.Fatalf("dict literal: %v", err)
	}
	got := map[string]any{}
	for k, item := range v.Interface().(map[string]*Value) {
		got[k] = item.Interface()
	}
	want := map[string]any{"a": 1, "b": 6, "3": "x"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dict literal = %#v, want %#v", got, want)
	}
	if v.isMarkedSafe() {
		t.Error("dict literal is marked safe")
	}

	v, err = evaluateDictLiteral(t, set, `{}`, nil)
	if err != nil || v.Len() != 0 || !v.IsMap() {
		t.Errorf("empty dict literal = %#v, %v; want an empty map", v, err)
	}

	for _, src := range []string{`{'a' 1}`, `{'a': 1 'b': 2}`, `{[1]: 2}`, `{'a': 1`} {
		if _, err := evaluateDictLiteral(t, set, src, nil); err == nil {
			t.Errorf("%s: got no parse error", src)
		}
	}
}

func TestDictLiteralValueBytes(t *testing.T) {
	set := NewSet(t.Name(), &DummyLoader{})
	if err := set.SetLimits(Limits{MaxValueBytes: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := evaluateDictLiteral(t, set, `{'a': "1234"}`, nil); err != nil {
		t.Errorf("small dict: %v", err)
	}
	for _, src := range []string{`{'a': "123456789"}`, `{'abcdefghij': 1}`, `{'a': [s, s]}`} {
		_, err := evaluateDictLiteral(t, set, src, Context{"s": "1234"})
		if err == nil || !strings.Contains(err.Error(), "render limit exceeded") {
			t.Errorf("%s: got %v, want a value size error", src, err)
		}
	}
}

func TestDictLiteralTemplate(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		{"set", `{% set d = {'a': 1, b: "x"} %}{{ d.a }}{{ d.b }}`, "1x"},
		{"with", `{% with d={'a': n|add:1} %}{{ d.a }}{% endwith %}`, "6"},
		{"subscript", `{% set d = {'a': 1, 2: "two"} %}{{ d["a"] }}{{ d["2"] }}{{ d[k] }}`, "1twotwo"},
		{"for sorted", `{% for k, v in {'b': 2, 'a': 1, 'c': 3} sorted %}{{ k }}={{ v }};{% endfor %}`, "a=1;b=2;c=3;"},
		{"nested", `{% set d = {'l': [1, {'x': 'y'}], 'd': {'e': [2, 3]} } %}{{ d.l.1.x }}{{ d.d.e.1 }}`, "y3"},
		{"empty", `{% set d = {} %}{{ d|length }}`, "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tpl, err := FromString(tt.src)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			out, err := tpl.Execute(Context{"n": 5, "k": "2"})
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			if out != tt.want {
				t.Errorf("got %q, want %q", out, tt.want)
			}
		})
	}
}

func TestDictLiteralTemplateParseError(t *testing.T) {
	for _, src := range []string{`{{ {'a' 1} }}`, `{{ {'a': 1 'b': 2} }}`, `{% set d = {'a': } %}`, `{% set d = {'a': 1 %}`} {
		if _, err := FromString(src); err == nil {
			t.Errorf("%s: got no parse error", src)
		}
	}
}

func TestDictLiteralTemplateValueBytes(t *testing.T) {
	set := NewSet(t.Name(), &DummyLoader{})
	if err := set.SetLimits(Limits{MaxValueBytes: 10}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		src     string
		wantErr bool
	}{
		{`{% set d = {'a': s} %}{{ d.a }}`, false},
		{`{% set d = {'a': s, 'b': s} %}`, true},
		{`{% set d = {'a': {'b': s}, 'c': {'d': s} } %}`, true},
		{`{% set d = {'a': [s, s]} %}`, true},
		// A list counts its strings and lists only, as for other lists.
		{`{% set l = [{'a': s}, {'b': s}] %}`, false},
	}
	for _, tt := range tests {
		tpl, err := set.FromString(tt.src)
		if err != nil {
			t.Fatalf("%s: parse: %v", tt.src, err)
		}
		_, err = tpl.Execute(Context{"s": "1234"})
		if gotErr := err != nil && strings.Contains(err.Error(), "render limit exceeded"); gotErr != tt.wantErr {
			t.Errorf("%s: got %v, want a value size error: %v", tt.src, err, tt.wantErr)
		}
	}
}

// TestFilterMapItemsValueBytes checks that the maps in a list that a filter
// returns do not count toward MaxValueBytes; only strings and lists count.
func TestFilterMapItemsValueBytes(t *testing.T) {
	set := NewSet(t.Name(), &DummyLoader{})
	if err := set.SetLimits(Limits{MaxValueBytes: 50}); err != nil {
		t.Fatal(err)
	}
	tpl, err := set.FromString(`{% for r in rows|slice:":1" %}{{ r.k|length }}{% endfor %}`)
	if err != nil {
		t.Fatal(err)
	}
	rows := []map[string]string{{"k": strings.Repeat("x", 100)}}
	if got, err := tpl.Execute(Context{"rows": rows}); err != nil || got != "100" {
		t.Errorf("Execute = %q, %v; want %q", got, err, "100")
	}
}
