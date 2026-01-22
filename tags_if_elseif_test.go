package pongo2

import (
	"strings"
	"testing"
)

func TestTagIfElseif(t *testing.T) {
	tpl, err := FromString(`{% if n == 1 %}one{% elseif n == 2 %}two{% elif n == 3 %}three{% else %}other{% endif %}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for n, want := range map[int]string{1: "one", 2: "two", 3: "three", 4: "other"} {
		if out, err := tpl.Execute(Context{"n": n}); err != nil || out != want {
			t.Errorf("n=%d: got %q, %v; want %q", n, out, err, want)
		}
	}

	bad := map[string]string{
		`{% if false %}A{% else %}B{% elseif true %}C{% endif %}`: "'elseif' tag after 'else'",
		`{% if false %}A{% elseif %}B{% endif %}`:                 "",
		`{% if false %}A{% elseif true true %}B{% endif %}`:       "Elif-condition is malformed",
	}
	for src, want := range bad {
		_, err := FromString(src)
		if err == nil {
			t.Errorf("FromString(%q): expected parse error, got nil", src)
		} else if !strings.Contains(err.Error(), want) {
			t.Errorf("FromString(%q): error %q does not contain %q", src, err, want)
		}
	}
}
