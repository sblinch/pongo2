package pongo2_test

import (
	"testing"

	"github.com/flosch/pongo2/v8"
)

type embedFoo struct{ Field string }

type embedBaz struct {
	Field string
	Other string
}

type embedDeep struct{ embedFoo }

type embedShallow struct{ Field string }

type embedBar struct{ embedFoo }

type embedBarPtr struct{ *embedFoo }

// embedAmbiguous has Field in two embedded structs at the same depth.
type embedAmbiguous struct {
	embedFoo
	embedBaz
}

// embedAmbiguousNil has Field in two embedded structs; the first is nil.
type embedAmbiguousNil struct {
	*embedFoo
	embedBaz
}

// embedDepths has Field at depth 2 in the first and depth 1 in the second embedded struct.
type embedDepths struct {
	embedDeep
	embedShallow
}

// embedCase has Name in two embedded structs and NAME at the top level.
type embedCase struct {
	embedName1
	embedName2
	NAME string
}

type embedName1 struct{ Name string }

type embedName2 struct{ Name string }

type embedSelf struct {
	*embedSelf
	X string
}

func TestEmbeddedStructFields(t *testing.T) {
	ctx := pongo2.Context{
		"bar":    embedBar{embedFoo{"bar"}},
		"barPtr": &embedBarPtr{&embedFoo{"ptr"}},
		"nilPtr": embedBarPtr{},
		"amb":    embedAmbiguous{embedFoo{"first"}, embedBaz{"second", "other"}},
		"ambNil": embedAmbiguousNil{nil, embedBaz{"second", "other"}},
		"depths": embedDepths{embedDeep{embedFoo{"deep"}}, embedShallow{"shallow"}},
		"self":   embedSelf{&embedSelf{X: "inner"}, "outer"},
		"cased":  embedCase{embedName1{"e1"}, embedName2{"e2"}, "top"},
	}

	tests := []struct {
		name       string
		tpl        string
		ignoreCase bool
		want       string
	}{
		{"promoted field", `{{ bar.Field }}`, false, "bar"},
		{"promoted field through pointer", `{{ barPtr.Field }}`, false, "ptr"},
		{"nil embedded pointer", `{{ nilPtr.Field }}`, false, ""},
		{"ambiguous name resolves to the first embedded struct", `{{ amb.Field }}`, false, "first"},
		{"unambiguous name in the second embedded struct", `{{ amb.Other }}`, false, "other"},
		{"ambiguous name in a subscript", `{{ amb["Field"] }}`, false, "first"},
		{"ambiguous name ignoring case", `{{ amb.field }}`, true, "first"},
		{"ambiguous name through a nil pointer", `{{ ambNil.Field }}`, false, ""},
		{"shallowest field wins by Go's rules", `{{ depths.Field }}`, false, "shallow"},
		{"self-embedding type", `{{ self.X }}{{ self.Missing }}`, false, "outer"},
		{"exact embedded field before folded top-level field", `{{ cased.Name }}`, true, "e1"},
		{"folded field when no exact field", `{{ cased.name }}`, true, "top"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := pongo2.NewSet(t.Name(), &pongo2.DummyLoader{})
			set.Options.IgnoreVariableCase = tt.ignoreCase
			tpl, err := set.FromString(tt.tpl)
			if err != nil {
				t.Fatalf("FromString: %v", err)
			}
			// The second render uses the cached lookup.
			for range 2 {
				got, err := tpl.Execute(ctx)
				if err != nil || got != tt.want {
					t.Errorf("Execute = %q, %v; want %q", got, err, tt.want)
				}
			}
		})
	}
}

// TestEmbeddedStructFieldsCaseOrder tests that a lookup gives the same field
// with and without IgnoreVariableCase, in any render order.
func TestEmbeddedStructFieldsCaseOrder(t *testing.T) {
	ctx := pongo2.Context{"cased": embedCase{embedName1{"e1"}, embedName2{"e2"}, "top"}}
	tpl, err := pongo2.FromString(`{{ cased.Name }}`)
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}
	for _, ignoreCase := range []bool{true, false, true} {
		tpl.Options.IgnoreVariableCase = ignoreCase
		got, err := tpl.Execute(ctx)
		if err != nil || got != "e1" {
			t.Errorf("IgnoreVariableCase=%v: Execute = %q, %v; want %q", ignoreCase, got, err, "e1")
		}
	}
}
