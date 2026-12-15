package pongo2

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestValueIterate(t *testing.T) {
	t.Run("array iteration", func(t *testing.T) {
		arr := []int{1, 2, 3}
		v := AsValue(arr)

		var items []int
		v.Iterate(func(idx, count int, key, value *Value) bool {
			items = append(items, key.Integer())
			return true
		}, func() {
			t.Error("Empty function should not be called for non-empty array")
		})

		if len(items) != 3 {
			t.Errorf("Iterate got %d items, want 3", len(items))
		}
	})

	t.Run("empty array", func(t *testing.T) {
		emptyArr := []int{}
		v := AsValue(emptyArr)
		emptyCalled := false
		v.Iterate(func(idx, count int, key, value *Value) bool {
			t.Error("Iteration function should not be called for empty array")
			return true
		}, func() {
			emptyCalled = true
		})

		if !emptyCalled {
			t.Error("Empty function should be called for empty array")
		}
	})
}

func TestValueSlice(t *testing.T) {
	t.Run("slice on array", func(t *testing.T) {
		arr := []int{1, 2, 3, 4, 5}
		v := AsValue(arr)
		sliced := v.Slice(1, 4)

		if sliced.Len() != 3 {
			t.Errorf("Slice len = %d, want 3", sliced.Len())
		}
	})

	t.Run("slice on string", func(t *testing.T) {
		str := "hello"
		v := AsValue(str)
		sliced := v.Slice(1, 3)

		if sliced.String() != "el" {
			t.Errorf("Slice string = %q, want %q", sliced.String(), "el")
		}
	})

	t.Run("slice on unsupported type returns nil", func(t *testing.T) {
		// Bug: Slice() returned AsValue([]int{}) for unsupported types
		// instead of nil, inconsistent with other error returns.
		num := 42
		v := AsValue(num)
		sliced := v.Slice(0, 1)

		if !sliced.IsNil() {
			t.Errorf("Slice on unsupported type should return nil, got %v", sliced.Interface())
		}
	})
}

func TestValueIndex(t *testing.T) {
	t.Run("index on array", func(t *testing.T) {
		arr := []string{"a", "b", "c"}
		v := AsValue(arr)

		item := v.Index(1)
		if item.String() != "b" {
			t.Errorf("Index(1) = %q, want %q", item.String(), "b")
		}
	})

	t.Run("out of bounds", func(t *testing.T) {
		arr := []string{"a", "b", "c"}
		v := AsValue(arr)

		item := v.Index(10)
		if !item.IsNil() {
			t.Error("Index out of bounds should return nil")
		}
	})

	t.Run("index on string", func(t *testing.T) {
		str := "hello"
		v := AsValue(str)
		item := v.Index(1)
		if item.String() != "e" {
			t.Errorf("String Index(1) = %q, want %q", item.String(), "e")
		}
	})

	t.Run("string index out of bounds", func(t *testing.T) {
		str := "hello"
		v := AsValue(str)
		item := v.Index(100)
		if item.String() != "" {
			t.Error("String Index out of bounds should return empty string")
		}
	})

	t.Run("index on unsupported type returns nil", func(t *testing.T) {
		// Bug: Index() returned AsValue([]int{}) for unsupported types
		// instead of nil, inconsistent with out-of-bounds behavior on slices.
		num := 42
		v := AsValue(num)
		result := v.Index(0)
		if !result.IsNil() {
			t.Errorf("Index on unsupported type should return nil, got %v", result.Interface())
		}
	})
}

func TestValueBoolEdgeCases(t *testing.T) {
	t.Run("Bool on non-bool type", func(t *testing.T) {
		v := AsValue(42)
		if v.Bool() != false {
			t.Error("Bool() on non-bool should return false")
		}
	})

	t.Run("Bool on true", func(t *testing.T) {
		v := AsValue(true)
		if v.Bool() != true {
			t.Error("Bool() on true should return true")
		}
	})

	t.Run("Bool on false", func(t *testing.T) {
		v := AsValue(false)
		if v.Bool() != false {
			t.Error("Bool() on false should return false")
		}
	})
}

func TestValueTime(t *testing.T) {
	v := AsValue("not a time")
	tm := v.Time()
	if !tm.IsZero() {
		t.Error("Time() on non-time value should return zero time")
	}
}

func TestValueContains(t *testing.T) {
	t.Run("struct contains field", func(t *testing.T) {
		type TestStruct struct {
			Name string
			Age  int
		}
		s := TestStruct{Name: "test", Age: 25}
		v := AsValue(s)

		if !v.Contains(AsValue("Name")) {
			t.Error("Contains should return true for existing field")
		}
		if v.Contains(AsValue("NonExistent")) {
			t.Error("Contains should return false for non-existing field")
		}
	})

	t.Run("map contains key", func(t *testing.T) {
		m := map[string]int{"a": 1, "b": 2}
		v := AsValue(m)

		if !v.Contains(AsValue("a")) {
			t.Error("Contains should return true for existing key")
		}
		if v.Contains(AsValue("z")) {
			t.Error("Contains should return false for non-existing key")
		}
	})

	t.Run("map with int keys", func(t *testing.T) {
		mi := map[int]string{1: "one", 2: "two"}
		v := AsValue(mi)

		if !v.Contains(AsValue(1)) {
			t.Error("Contains should return true for existing int key")
		}
	})

	t.Run("string contains", func(t *testing.T) {
		str := AsValue("hello world")
		if !str.Contains(AsValue("world")) {
			t.Error("Contains should return true for substring")
		}
		if str.Contains(AsValue("xyz")) {
			t.Error("Contains should return false for non-substring")
		}
	})

	t.Run("slice contains", func(t *testing.T) {
		slice := AsValue([]int{1, 2, 3})
		if !slice.Contains(AsValue(2)) {
			t.Error("Contains should return true for element in slice")
		}
		if slice.Contains(AsValue(5)) {
			t.Error("Contains should return false for element not in slice")
		}
	})

	t.Run("invalid value", func(t *testing.T) {
		m := map[string]int{"a": 1}
		v := AsValue(m)
		if v.Contains(AsValue(nil)) {
			t.Error("Contains should return false for nil key")
		}
	})
}

func TestValueNegate(t *testing.T) {
	tests := []struct {
		value    any
		expected bool
	}{
		{1, false},
		{0, true},
		{1.5, false},
		{0.0, true},
		{[]int{1, 2}, false},
		{[]int{}, true},
		{"hello", false},
		{"", true},
		{true, false},
		{false, true},
	}

	for _, tt := range tests {
		v := AsValue(tt.value)
		negated := v.Negate()
		if negated.IsTrue() != tt.expected {
			t.Errorf("Negate(%v).IsTrue() = %v, want %v", tt.value, negated.IsTrue(), tt.expected)
		}
	}
}

func TestValueIsSliceOrArray(t *testing.T) {
	tests := []struct {
		name     string
		input    any
		expected bool
	}{
		// Slices
		{"string slice", []string{"a", "b", "c"}, true},
		{"int slice", []int{1, 2, 3}, true},
		{"empty slice", []string{}, true},
		{"interface slice", []any{"a", 1, true}, true},
		{"byte slice", []byte{1, 2, 3}, true},

		// Arrays
		{"string array", [3]string{"a", "b", "c"}, true},
		{"int array", [3]int{1, 2, 3}, true},
		{"empty array", [0]int{}, true},

		// Pointers to slices/arrays
		{"pointer to slice", &[]string{"a", "b"}, true},
		{"pointer to array", &[2]int{1, 2}, true},

		// Non-slice/array types
		{"string", "not a slice", false},
		{"empty string", "", false},
		{"integer", 42, false},
		{"float", 3.14, false},
		{"bool", true, false},
		{"nil", nil, false},
		{"map", map[string]int{"a": 1}, false},
		{"struct", struct{ Name string }{"test"}, false},

		// Edge cases
		{"pointer to string", func() any { s := "test"; return &s }(), false},
		{"pointer to int", func() any { i := 42; return &i }(), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := AsValue(tt.input)
			result := v.IsSliceOrArray()
			if result != tt.expected {
				t.Errorf("IsSliceOrArray() = %v, want %v for input %T(%v)", result, tt.expected, tt.input, tt.input)
			}
		})
	}
}

func TestValueIsMap(t *testing.T) {
	tests := []struct {
		name     string
		input    any
		expected bool
	}{
		// Maps
		{"string to int map", map[string]int{"a": 1}, true},
		{"int to string map", map[int]string{1: "one"}, true},
		{"empty map", map[string]int{}, true},
		{"interface map", map[string]any{"a": 1}, true},

		// Pointers to maps
		{"pointer to map", &map[string]int{"a": 1}, true},

		// Non-map types
		{"string", "not a map", false},
		{"integer", 42, false},
		{"slice", []int{1, 2, 3}, false},
		{"array", [3]int{1, 2, 3}, false},
		{"struct", struct{ Name string }{"test"}, false},
		{"nil", nil, false},
		{"bool", true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := AsValue(tt.input)
			result := v.IsMap()
			if result != tt.expected {
				t.Errorf("IsMap() = %v, want %v for input %T(%v)", result, tt.expected, tt.input, tt.input)
			}
		})
	}
}

func TestValueIsStruct(t *testing.T) {
	type TestStruct struct {
		Name string
		Age  int
	}

	tests := []struct {
		name     string
		input    any
		expected bool
	}{
		// Structs
		{"named struct", TestStruct{Name: "test", Age: 25}, true},
		{"anonymous struct", struct{ Name string }{"test"}, true},
		{"empty struct", struct{}{}, true},

		// Pointers to structs
		{"pointer to struct", &TestStruct{Name: "test"}, true},

		// Non-struct types
		{"string", "not a struct", false},
		{"integer", 42, false},
		{"slice", []int{1, 2, 3}, false},
		{"map", map[string]int{"a": 1}, false},
		{"nil", nil, false},
		{"bool", true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := AsValue(tt.input)
			result := v.IsStruct()
			if result != tt.expected {
				t.Errorf("IsStruct() = %v, want %v for input %T(%v)", result, tt.expected, tt.input, tt.input)
			}
		})
	}
}

func TestValueGetItem(t *testing.T) {
	type Person struct {
		Name string
		Age  int
	}

	t.Run("map with string key", func(t *testing.T) {
		m := map[string]int{"a": 1, "b": 2, "c": 3}
		v := AsValue(m)

		result := v.GetItem(AsValue("b"))
		if result.IsNil() {
			t.Error("GetItem should return a value for existing key")
		}
		if result.Integer() != 2 {
			t.Errorf("GetItem(\"b\") = %d, want 2", result.Integer())
		}
	})

	t.Run("map with non-existent key", func(t *testing.T) {
		m := map[string]int{"a": 1}
		v := AsValue(m)

		result := v.GetItem(AsValue("z"))
		if !result.IsNil() {
			t.Error("GetItem should return nil for non-existent key")
		}
	})

	t.Run("map with int key", func(t *testing.T) {
		m := map[int]string{1: "one", 2: "two", 3: "three"}
		v := AsValue(m)

		result := v.GetItem(AsValue(2))
		if result.IsNil() {
			t.Error("GetItem should return a value for existing int key")
		}
		if result.String() != "two" {
			t.Errorf("GetItem(2) = %q, want %q", result.String(), "two")
		}
	})

	t.Run("struct field access", func(t *testing.T) {
		p := Person{Name: "Alice", Age: 30}
		v := AsValue(p)

		nameResult := v.GetItem(AsValue("Name"))
		if nameResult.IsNil() {
			t.Error("GetItem should return value for existing field")
		}
		if nameResult.String() != "Alice" {
			t.Errorf("GetItem(\"Name\") = %q, want %q", nameResult.String(), "Alice")
		}

		ageResult := v.GetItem(AsValue("Age"))
		if ageResult.Integer() != 30 {
			t.Errorf("GetItem(\"Age\") = %d, want 30", ageResult.Integer())
		}
	})

	t.Run("struct non-existent field", func(t *testing.T) {
		p := Person{Name: "Alice", Age: 30}
		v := AsValue(p)

		result := v.GetItem(AsValue("NonExistent"))
		if !result.IsNil() {
			t.Error("GetItem should return nil for non-existent field")
		}
	})

	t.Run("pointer to struct", func(t *testing.T) {
		p := &Person{Name: "Bob", Age: 25}
		v := AsValue(p)

		result := v.GetItem(AsValue("Name"))
		if result.IsNil() {
			t.Error("GetItem should work with pointer to struct")
		}
		if result.String() != "Bob" {
			t.Errorf("GetItem(\"Name\") = %q, want %q", result.String(), "Bob")
		}
	})

	t.Run("pointer to map", func(t *testing.T) {
		m := &map[string]int{"x": 10}
		v := AsValue(m)

		result := v.GetItem(AsValue("x"))
		if result.IsNil() {
			t.Error("GetItem should work with pointer to map")
		}
		if result.Integer() != 10 {
			t.Errorf("GetItem(\"x\") = %d, want 10", result.Integer())
		}
	})

	t.Run("nil key", func(t *testing.T) {
		m := map[string]int{"a": 1}
		v := AsValue(m)

		result := v.GetItem(AsValue(nil))
		if !result.IsNil() {
			t.Error("GetItem with nil key should return nil")
		}
	})

	t.Run("unsupported type", func(t *testing.T) {
		v := AsValue("not a map or struct")
		result := v.GetItem(AsValue("key"))
		if !result.IsNil() {
			t.Error("GetItem on unsupported type should return nil")
		}
	})

	t.Run("slice type", func(t *testing.T) {
		v := AsValue([]int{1, 2, 3})
		result := v.GetItem(AsValue(0))
		if !result.IsNil() {
			t.Error("GetItem on slice should return nil (use Index instead)")
		}
	})

	t.Run("integer type", func(t *testing.T) {
		v := AsValue(42)
		result := v.GetItem(AsValue("key"))
		if !result.IsNil() {
			t.Error("GetItem on integer should return nil")
		}
	})

	t.Run("map with float64 key - convertible", func(t *testing.T) {
		m := map[float64]string{1.5: "one-half", 2.5: "two-half"}
		v := AsValue(m)

		// Float key access - should work with direct conversion
		result := v.GetItem(AsValue(1.5))
		if result.IsNil() {
			t.Error("GetItem should return value for existing float64 key")
		}
		if result.String() != "one-half" {
			t.Errorf("GetItem(1.5) = %q, want %q", result.String(), "one-half")
		}
	})

	t.Run("map with float64 key - non-existent", func(t *testing.T) {
		m := map[float64]string{1.5: "one-half"}
		v := AsValue(m)

		result := v.GetItem(AsValue(9.9))
		if !result.IsNil() {
			t.Error("GetItem should return nil for non-existent float64 key")
		}
	})

	t.Run("map with bool key - convertible", func(t *testing.T) {
		m := map[bool]string{true: "yes", false: "no"}
		v := AsValue(m)

		result := v.GetItem(AsValue(true))
		if result.IsNil() {
			t.Error("GetItem should return value for existing bool key")
		}
		if result.String() != "yes" {
			t.Errorf("GetItem(true) = %q, want %q", result.String(), "yes")
		}
	})

	t.Run("map with uint key", func(t *testing.T) {
		m := map[uint]string{1: "one", 2: "two"}
		v := AsValue(m)

		// uint keys are handled by the default case with direct conversion
		result := v.GetItem(AsValue(uint(1)))
		if result.IsNil() {
			t.Error("GetItem should return value for existing uint key")
		}
		if result.String() != "one" {
			t.Errorf("GetItem(uint(1)) = %q, want %q", result.String(), "one")
		}
	})

	t.Run("map with incompatible key type", func(t *testing.T) {
		// Create a map with a complex key type that can't be converted from string/int
		type customKey struct {
			id int
		}
		m := map[customKey]string{{id: 1}: "value"}
		v := AsValue(m)

		// String key can't be converted to customKey
		result := v.GetItem(AsValue("key"))
		if !result.IsNil() {
			t.Error("GetItem should return nil when key can't be converted")
		}
	})
}

func TestValueIntegerOverflow(t *testing.T) {
	t.Run("uint64 overflow clamps to MaxInt", func(t *testing.T) {
		// Value larger than MaxInt should be clamped
		var bigUint uint64 = 1<<63 + 100 // Larger than MaxInt64
		v := AsValue(bigUint)
		result := v.Integer()
		if result < 0 {
			t.Errorf("Integer() should not overflow to negative: got %d", result)
		}
	})

	t.Run("uint64 within range converts correctly", func(t *testing.T) {
		var smallUint uint64 = 12345
		v := AsValue(smallUint)
		result := v.Integer()
		if result != 12345 {
			t.Errorf("Integer() = %d, want 12345", result)
		}
	})

	t.Run("uint8 converts correctly", func(t *testing.T) {
		var u uint8 = 255
		v := AsValue(u)
		result := v.Integer()
		if result != 255 {
			t.Errorf("Integer() = %d, want 255", result)
		}
	})

	t.Run("uint32 converts correctly", func(t *testing.T) {
		var u uint32 = 4294967295 // MaxUint32
		v := AsValue(u)
		result := v.Integer()
		if result != 4294967295 {
			t.Errorf("Integer() = %d, want 4294967295", result)
		}
	})
}

func TestValueIterateOrder(t *testing.T) {
	t.Run("sorted iteration", func(t *testing.T) {
		arr := []int{3, 1, 2}
		v := AsValue(arr)

		var items []int
		v.IterateOrder(func(idx, count int, key, value *Value) bool {
			items = append(items, key.Integer())
			return true
		}, func() {}, false, true)

		if items[0] != 1 || items[1] != 2 || items[2] != 3 {
			t.Errorf("Sorted iteration order wrong: %v", items)
		}
	})

	t.Run("reverse iteration", func(t *testing.T) {
		arr := []int{3, 1, 2}
		v := AsValue(arr)

		var items []int
		v.IterateOrder(func(idx, count int, key, value *Value) bool {
			items = append(items, key.Integer())
			return true
		}, func() {}, true, false)

		if items[0] != 2 || items[1] != 1 || items[2] != 3 {
			t.Errorf("Reverse iteration order wrong: %v", items)
		}
	})

	t.Run("map sorted iteration", func(t *testing.T) {
		m := map[string]int{"c": 3, "a": 1, "b": 2}
		v := AsValue(m)

		var keys []string
		v.IterateOrder(func(idx, count int, key, value *Value) bool {
			keys = append(keys, key.String())
			return true
		}, func() {}, false, true)

		if keys[0] != "a" || keys[1] != "b" || keys[2] != "c" {
			t.Errorf("Map sorted iteration order wrong: %v", keys)
		}
	})

	t.Run("string sorted iteration", func(t *testing.T) {
		str := "cba"
		v := AsValue(str)

		var chars []string
		v.IterateOrder(func(idx, count int, key, value *Value) bool {
			chars = append(chars, key.String())
			return true
		}, func() {}, false, true)

		if chars[0] != "a" || chars[1] != "b" || chars[2] != "c" {
			t.Errorf("String sorted iteration order wrong: %v", chars)
		}
	})
}

// TestValueContainsMapKeys tests Contains with various map key types.
// This is a regression test for the bug where Contains only worked with
// string and int keys, failing silently for float64 and other types.
func TestValueContainsMapKeys(t *testing.T) {
	t.Run("map with float64 keys", func(t *testing.T) {
		m := map[float64]string{1.5: "one-half", 2.5: "two-half", 3.0: "three"}
		v := AsValue(m)

		// These should all return true
		if !v.Contains(AsValue(1.5)) {
			t.Error("Contains(1.5) should return true for existing float64 key")
		}
		if !v.Contains(AsValue(2.5)) {
			t.Error("Contains(2.5) should return true for existing float64 key")
		}
		if !v.Contains(AsValue(3.0)) {
			t.Error("Contains(3.0) should return true for existing float64 key")
		}

		// This should return false
		if v.Contains(AsValue(4.5)) {
			t.Error("Contains(4.5) should return false for non-existing key")
		}
	})

	t.Run("map with bool keys", func(t *testing.T) {
		m := map[bool]string{true: "yes", false: "no"}
		v := AsValue(m)

		if !v.Contains(AsValue(true)) {
			t.Error("Contains(true) should return true for existing bool key")
		}
		if !v.Contains(AsValue(false)) {
			t.Error("Contains(false) should return true for existing bool key")
		}
	})

	t.Run("in operator with float64 key in template", func(t *testing.T) {
		tpl, err := FromString(`{% if key in mymap %}found{% else %}not found{% endif %}`)
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}

		result, err := tpl.Execute(Context{
			"mymap": map[float64]string{1.5: "value", 2.5: "other"},
			"key":   1.5,
		})
		if err != nil {
			t.Fatalf("Execute error: %v", err)
		}
		if result != "found" {
			t.Errorf("'in' operator should find float64 key, got %q", result)
		}

		// Test with non-existing key
		result, err = tpl.Execute(Context{
			"mymap": map[float64]string{1.5: "value"},
			"key":   9.9,
		})
		if err != nil {
			t.Fatalf("Execute error: %v", err)
		}
		if result != "not found" {
			t.Errorf("'in' operator should not find non-existing key, got %q", result)
		}
	})

	t.Run("in operator with bool key in template", func(t *testing.T) {
		tpl, err := FromString(`{% if key in mymap %}found{% else %}not found{% endif %}`)
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}

		result, err := tpl.Execute(Context{
			"mymap": map[bool]string{true: "yes"},
			"key":   true,
		})
		if err != nil {
			t.Fatalf("Execute error: %v", err)
		}
		if result != "found" {
			t.Errorf("'in' operator should find bool key, got %q", result)
		}
	})
}

func TestBugContainsPointerKey(t *testing.T) {
	// Contains() should dereference pointer values before type-checking
	// against map key types.
	m := map[string]int{"hello": 42, "world": 99}
	s := "hello"
	ptr := &s

	mv := AsValue(m)
	kv := AsValue(ptr) // pointer to string

	if !mv.Contains(kv) {
		t.Error("Contains() should find key through pointer dereference")
	}

	// Also test via template
	tpl, err := FromString(`{% if key in mymap %}found{% else %}not found{% endif %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err := tpl.Execute(Context{"key": ptr, "mymap": m})
	if err != nil {
		t.Fatalf("execute error: %v", err)
	}
	if result != "found" {
		t.Errorf("'in' operator should find pointer key, got %q", result)
	}
}

func TestBugIndexNegative(t *testing.T) {
	// Index() with negative index must not panic; it should return
	// nil for arrays/slices and empty string for strings.

	t.Run("slice negative index", func(t *testing.T) {
		v := AsValue([]int{10, 20, 30})
		result := v.Index(-1)
		if !result.IsNil() {
			t.Errorf("Index(-1) on slice should return nil, got %v", result.Interface())
		}
	})

	t.Run("array negative index", func(t *testing.T) {
		v := AsValue([3]int{10, 20, 30})
		result := v.Index(-1)
		if !result.IsNil() {
			t.Errorf("Index(-1) on array should return nil, got %v", result.Interface())
		}
	})

	t.Run("string negative index", func(t *testing.T) {
		v := AsValue("hello")
		result := v.Index(-1)
		if result.String() != "" {
			t.Errorf("Index(-1) on string should return empty, got %q", result.String())
		}
	})

	t.Run("string negative index multi-byte", func(t *testing.T) {
		v := AsValue("你好世界")
		result := v.Index(-1)
		if result.String() != "" {
			t.Errorf("Index(-1) on multi-byte string should return empty, got %q", result.String())
		}
	})
}

func TestBugSliceBounds(t *testing.T) {
	// Slice() with out-of-bounds indices must not panic;
	// it should clamp to valid bounds.

	t.Run("slice negative start", func(t *testing.T) {
		v := AsValue([]int{10, 20, 30})
		result := v.Slice(-1, 2)
		if result.Len() != 2 {
			t.Errorf("Slice(-1, 2) should clamp start to 0, got len %d", result.Len())
		}
	})

	t.Run("slice end beyond length", func(t *testing.T) {
		v := AsValue([]int{10, 20, 30})
		result := v.Slice(1, 100)
		if result.Len() != 2 {
			t.Errorf("Slice(1, 100) should clamp end to len, got len %d", result.Len())
		}
	})

	t.Run("slice both negative", func(t *testing.T) {
		v := AsValue([]int{10, 20, 30})
		result := v.Slice(-5, -2)
		if result.Len() != 0 {
			t.Errorf("Slice(-5, -2) should return empty, got len %d", result.Len())
		}
	})

	t.Run("string negative start", func(t *testing.T) {
		v := AsValue("hello")
		result := v.Slice(-1, 3)
		if result.String() != "hel" {
			t.Errorf("Slice(-1, 3) on string should clamp start, got %q", result.String())
		}
	})

	t.Run("string end beyond length", func(t *testing.T) {
		v := AsValue("hello")
		result := v.Slice(2, 100)
		if result.String() != "llo" {
			t.Errorf("Slice(2, 100) on string should clamp end, got %q", result.String())
		}
	})

	t.Run("string both out of bounds", func(t *testing.T) {
		v := AsValue("hello")
		result := v.Slice(-3, -1)
		if result.String() != "" {
			t.Errorf("Slice(-3, -1) on string should return empty, got %q", result.String())
		}
	})

	t.Run("multi-byte string clamp", func(t *testing.T) {
		v := AsValue("你好世界")
		result := v.Slice(1, 100)
		if result.String() != "好世界" {
			t.Errorf("Slice(1, 100) on multi-byte string should clamp, got %q", result.String())
		}
	})
}

func TestBugSortedKeysMixedIntFloat(t *testing.T) {
	// When sorting a slice with mixed int and float values, the comparator
	// should use numeric comparison, not fall back to string comparison
	// where "5" > "10" lexicographically.
	items := []any{10, 5.5, 3, 20.1, 1}

	tpl, err := FromString("{% for item in items sorted %}{{ item }},{% endfor %}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err := tpl.Execute(Context{"items": items})
	if err != nil {
		t.Fatalf("execute error: %v", err)
	}
	expected := "1,3,5.500000,10,20.100000,"
	if result != expected {
		t.Errorf("got %q, want %q", result, expected)
	}
}

func TestValueSafetyAndComparisons(t *testing.T) {
	t.Run("EqualValueTo uncomparable dynamic field does not panic", func(t *testing.T) {
		type Box struct{ V any }
		a := AsValue(Box{V: []int{1}})
		b := AsValue(Box{V: []int{1}})
		if a.EqualValueTo(b) {
			t.Error("expected false for uncomparable dynamic struct values")
		}
		arrA := AsValue([1]any{[]int{1}})
		arrB := AsValue([1]any{[]int{1}})
		if arrA.EqualValueTo(arrB) {
			t.Error("expected false for uncomparable dynamic array values")
		}
	})

	t.Run("EqualValueTo uint64 beyond MaxInt and pointers", func(t *testing.T) {
		if AsValue(uint64(math.MaxUint64)).EqualValueTo(AsValue(int(math.MaxInt))) {
			t.Error("MaxUint64 must not equal MaxInt")
		}
		if AsValue(uint64(math.MaxUint64)).EqualValueTo(AsValue(uint64(math.MaxUint64 - 1))) {
			t.Error("distinct large uint64 values must not compare equal")
		}
		if !AsValue(uint64(42)).EqualValueTo(AsValue(42)) {
			t.Error("uint64(42) should equal int(42)")
		}
		if AsValue(uint64(1)).EqualValueTo(AsValue(-1)) {
			t.Error("uint64(1) must not equal -1")
		}
		s := "hello"
		if !AsValue(&s).EqualValueTo(AsValue("hello")) {
			t.Error("*string pointer should equal its dereferenced string")
		}
		var nilStr *string
		if !AsValue(nilStr).EqualValueTo(AsValue(nil)) {
			t.Error("typed nil pointer should equal nil")
		}
	})

	t.Run("IsTime and Time dereference pointer", func(t *testing.T) {
		now := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
		v := AsValue(&now)
		if !v.IsTime() {
			t.Fatal("expected IsTime() true for *time.Time")
		}
		if !v.Time().Equal(now) {
			t.Errorf("Time() = %v, want %v", v.Time(), now)
		}
		if !v.EqualValueTo(AsValue(now)) {
			t.Error("*time.Time should equal time.Time")
		}
	})

	t.Run("Contains map with typed nil and unhashable struct key", func(t *testing.T) {
		m := AsValue(map[string]int{"a": 1})
		if m.Contains(AsValue((*string)(nil))) {
			t.Error("expected false for typed nil key")
		}
		type Key struct{ X any }
		km := AsValue(map[Key]int{{X: 1}: 1})
		if km.Contains(AsValue(Key{X: []int{1}})) {
			t.Error("expected false for unhashable struct key")
		}
	})

	t.Run("GetItem named string key, unhashable key, and int map keys", func(t *testing.T) {
		type Key string
		nm := AsValue(map[Key]int{"name": 7})
		if got := nm.GetItem(AsValue("name")).Integer(); got != 7 {
			t.Errorf("GetItem named string key = %d, want 7", got)
		}

		am := AsValue(map[any]int{"a": 1})
		if !am.GetItem(AsValue([]int{1})).IsNil() {
			t.Error("expected nil for unhashable key on map[any]int")
		}

		im := AsValue(map[int]string{0: "zero", 5: "five"})
		if !im.GetItem(AsValue("nonexistent")).IsNil() {
			t.Error("non-numeric string must not map to key 0 in map[int]string")
		}
		if got := im.GetItem(AsValue("5")).String(); got != "five" {
			t.Errorf("GetItem(\"5\") = %q, want \"five\"", got)
		}

		i8m := AsValue(map[int8]string{0: "zero"})
		if !i8m.GetItem(AsValue(256)).IsNil() {
			t.Error("out-of-range int 256 must not wrap to int8(0)")
		}
	})

	t.Run("getResolvedValue terminates on cyclic pointer", func(t *testing.T) {
		var x any
		x = &x
		v := AsValue(x)
		_ = v.String()
		_ = v.IsTrue()
		_ = v.Integer()
	})

	t.Run("Integer preserves 64-bit strings and rejects NaN/Inf", func(t *testing.T) {
		if got := AsValue("9007199254740993").Integer(); got != 9007199254740993 {
			t.Errorf("got %d, want 9007199254740993", got)
		}
		if got := AsValue("9223372036854775807").Integer(); got != math.MaxInt64 {
			t.Errorf("got %d, want %d", got, int64(math.MaxInt64))
		}
		if got := AsValue("NaN").Integer(); got != 0 {
			t.Errorf("Integer(\"NaN\") = %d, want 0", got)
		}
		if got := AsValue("Inf").Integer(); got != 0 {
			t.Errorf("Integer(\"Inf\") = %d, want 0", got)
		}
		if got := AsValue(math.NaN()).Integer(); got != 0 {
			t.Errorf("Integer(NaN) = %d, want 0", got)
		}
	})

	t.Run("sorted valuesList is transitive on mixed types and precise on int64", func(t *testing.T) {
		list := valuesList{AsValue(10), AsValue("2"), AsValue(3)}
		// Numbers sort before non-numbers, so no cycle 10 < "2" < 3 < 10.
		if !list.Less(2, 0) || !list.Less(0, 1) || !list.Less(2, 1) {
			t.Errorf("comparator not transitive: (3<10)=%v (10<\"2\")=%v (3<\"2\")=%v",
				list.Less(2, 0), list.Less(0, 1), list.Less(2, 1))
		}
		big := valuesList{AsValue(int64(1<<53 + 1)), AsValue(int64(1 << 53))}
		if !big.Less(1, 0) || big.Less(0, 1) {
			t.Error("int64 values above 2^53 lost precision during sort comparison")
		}
	})

	t.Run("String does not panic on nil embedded value-receiver Stringer", func(t *testing.T) {
		type outer struct {
			*time.Time
		}
		if got := AsValue(outer{}).String(); got != "" {
			t.Errorf("got %q, want empty string", got)
		}
	})
}

func TestValueHelpers(t *testing.T) {
	t.Run("Int64 parses prefixes and clamps", func(t *testing.T) {
		tests := []struct {
			in   any
			want int64
		}{
			{"0x1f", 31},
			{"0b101", 5},
			{"0o17", 15},
			{"42", 42},
			{"9007199254740993", 9007199254740993},
			{"2.9", 2},
			{"abc", 0},
			{uint64(math.MaxUint64), math.MaxInt64},
			{math.Inf(1), 0},
			{1e300, math.MaxInt64},
			{-1e300, math.MinInt64},
		}
		for _, tt := range tests {
			if got := AsValue(tt.in).Int64(); got != tt.want {
				t.Errorf("AsValue(%v).Int64() = %d, want %d", tt.in, got, tt.want)
			}
		}
		if got := AsValue("0x1f").Integer(); got != 31 {
			t.Errorf("Integer(0x1f) = %d, want 31", got)
		}
	})

	t.Run("kind checks", func(t *testing.T) {
		tpl, err := FromString("x")
		if err != nil {
			t.Fatalf("FromString: %v", err)
		}
		if !AsValue(tpl).IsTemplate() || !AsValue(tpl).IsString() || !AsValue(tpl).IsScalar() {
			t.Error("a *Template value must be a template, a string and a scalar")
		}
		if AsValue(nil).IsTemplate() || AsValue(struct{}{}).IsScalar() {
			t.Error("nil is not a template and a plain struct is not a scalar")
		}
		if !AsValue(int64(1)).Is64BitInteger() || AsValue(int32(1)).Is64BitInteger() {
			t.Error("Is64BitInteger must accept only int64/uint64")
		}
		if !AsValue("s").IsIterable() || !AsValue(map[string]int{}).IsIterable() || AsValue(1).IsIterable() {
			t.Error("IsIterable must accept strings and maps, not integers")
		}
	})

	t.Run("element access", func(t *testing.T) {
		v := AsValue(map[string]any{"a": map[string]any{"b": 7}})
		if got := v.Attribute("a.b").Integer(); got != 7 {
			t.Errorf("Attribute(a.b) = %d, want 7", got)
		}
		if !v.Attribute("a.x.y").IsNil() || !AsValue(1).Element("a").IsNil() {
			t.Error("a missing key or a non-map must give a nil value")
		}
		m := map[string]int{"a": 1}
		AsValue(m).SetElement("b", AsValue(2))
		if m["b"] != 2 {
			t.Errorf("SetElement did not set the key: %v", m)
		}
		s := []int{1, 2}
		AsValue(s).SetIndex(1, AsValue(5))
		if s[1] != 5 {
			t.Errorf("SetIndex did not set the item: %v", s)
		}
	})

	t.Run("Map", func(t *testing.T) {
		double := func(_, _ int, key, value *Value) (*Value, *Value, error) {
			return key, AsValue(value.Integer() * 2), nil
		}
		out, err := AsValue([]int{1, 2, 3}).Map(double)
		if err != nil || out.Len() != 3 || out.Index(2).Integer() != 6 {
			t.Errorf("slice Map = %v, %v", out.Interface(), err)
		}
		out, err = AsValue(map[string]int{"a": 1}).Map(double)
		if err != nil || out.Attribute("a").Integer() != 2 {
			t.Errorf("map Map = %v, %v", out.Interface(), err)
		}
	})

	t.Run("ShallowCopy", func(t *testing.T) {
		m := map[string]int{"a": 1}
		c := AsValue(m).ShallowCopy()
		c.SetElement("a", AsValue(2))
		if m["a"] != 1 || c.Attribute("a").Integer() != 2 {
			t.Errorf("ShallowCopy shares the map: original %v, copy %v", m, c.Interface())
		}
	})

	t.Run("Compare", func(t *testing.T) {
		early := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
		tests := []struct {
			a, b any
			want int
		}{
			{1, 2, -1},
			{2.5, 1.5, 1},
			{true, false, 1},
			{early, early.Add(time.Hour), -1},
			{"b", "a", 1},
			{"a", "a", 0},
		}
		for _, tt := range tests {
			if got := AsValue(tt.a).Compare(AsValue(tt.b)); got != tt.want {
				t.Errorf("Compare(%v, %v) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
		}
		if got := AsValue("A").CompareCaseFold(AsValue("a")); got != 0 {
			t.Errorf("CompareCaseFold(A, a) = %d, want 0", got)
		}
	})
}

type valueTestPtrStringer struct{}

func (*valueTestPtrStringer) String() string { return "ptr" }

func TestValueIsStringer(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want bool
	}{
		{"string", "a", true},
		{"pointer to string", new(string), true},
		{"time", time.Unix(0, 0), true},
		{"pointer receiver", &valueTestPtrStringer{}, true},
		{"value of pointer-receiver type", valueTestPtrStringer{}, false},
		{"int", 1, false},
		{"slice", []string{"a"}, false},
		{"nil", nil, false},
		{"wrapped *Value", AsValue(time.Unix(0, 0)), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := AsValue(tt.in).IsStringer(); got != tt.want {
				t.Errorf("IsStringer() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValueTypeAssert(t *testing.T) {
	tm := time.Unix(100, 0)

	if got, ok := TypeAssertResolved[time.Time](AsValue(&tm)); !ok || !got.Equal(tm) {
		t.Errorf("TypeAssertResolved(&time) = %v, %v; want %v, true", got, ok, tm)
	}
	if _, ok := TypeAssert[time.Time](AsValue(&tm)); ok {
		t.Error("TypeAssert[time.Time](&time) = true, want false (pointer is not resolved)")
	}
	if got, ok := TypeAssert[*time.Time](AsValue(&tm)); !ok || got != &tm {
		t.Errorf("TypeAssert[*time.Time](&time) = %v, %v; want the pointer", got, ok)
	}
	if s, ok := TypeAssert[fmt.Stringer](AsValue(tm)); !ok || s.String() != tm.String() {
		t.Errorf("TypeAssert[fmt.Stringer](time) = %v, %v", s, ok)
	}
	if _, ok := TypeAssert[int](AsValue(nil)); ok {
		t.Error("TypeAssert on nil Value = true, want false")
	}

	hidden := reflect.ValueOf(struct{ t time.Time }{tm}).Field(0)
	if _, ok := TypeAssertResolved[time.Time](&Value{val: hidden}); ok {
		t.Error("TypeAssertResolved on an unexported field = true, want false")
	}
	if got := (&Value{val: hidden}).Time(); !got.IsZero() {
		t.Errorf("Time() on an unexported field = %v, want zero time", got)
	}
	v := AsValue(tm)
	if got := v.Time(); !got.Equal(tm) {
		t.Errorf("Time() = %v, want %v", got, tm)
	}
	if allocs := testing.AllocsPerRun(100, func() { _ = v.Time() }); allocs != 0 {
		t.Errorf("Time() allocates %v times, want 0", allocs)
	}
}

// TestValueShallowCopyUnexportedFields checks that a struct with unexported
// fields is copied whole.
func TestValueShallowCopyUnexportedFields(t *testing.T) {
	type withHidden struct {
		Name   string
		hidden int
	}
	in := withHidden{Name: "a", hidden: 7}
	got, ok := AsValue(in).ShallowCopy().Interface().(withHidden)
	if !ok || got != in {
		t.Errorf("ShallowCopy = %#v, want %#v", got, in)
	}
	gotPtr, ok := AsValue(&in).ShallowCopy().Interface().(*withHidden)
	if !ok || *gotPtr != in || gotPtr == &in {
		t.Errorf("ShallowCopy of a pointer = %#v, want a new pointer to %#v", gotPtr, in)
	}
}

// TestValueCompareContainers checks that slices and maps compare by length,
// with opposite results when the operands are swapped.
func TestValueCompareContainers(t *testing.T) {
	tests := []struct {
		name string
		a, b any
		want int
	}{
		{"longer slice", []int{1, 2}, []int{1}, 1},
		{"equal slices", []int{1}, []int{2}, 0},
		{"shorter map", map[string]int{"a": 1}, map[string]int{"a": 1, "b": 2}, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := AsValue(tt.a).Compare(AsValue(tt.b)); got != tt.want {
				t.Errorf("Compare(a, b) = %d, want %d", got, tt.want)
			}
			if got := AsValue(tt.b).Compare(AsValue(tt.a)); got != -tt.want {
				t.Errorf("Compare(b, a) = %d, want %d", got, -tt.want)
			}
		})
	}
}

// TestValueElementKeyTypes checks Element with map key types other than string.
func TestValueElementKeyTypes(t *testing.T) {
	type key string
	tests := []struct {
		name string
		m    any
		want any // nil: no element
	}{
		{"string key", map[string]int{"a": 1}, 1},
		{"named string key", map[key]int{"a": 2}, 2},
		{"interface key", map[any]int{"a": 3}, 3},
		{"int key", map[int]int{1: 4}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := AsValue(tt.m).Element("a").Interface(); got != tt.want {
				t.Errorf("Element = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestValueSwapSort checks that Swap exchanges the elements, so that
// sort.Sort can sort a Value.
func TestValueSwapSort(t *testing.T) {
	ints := []int{3, 1, 2}
	sort.Sort(AsValue(ints))
	if want := []int{1, 2, 3}; !reflect.DeepEqual(ints, want) {
		t.Errorf("sorted ints = %v, want %v", ints, want)
	}
	items := []any{"c", "a", "b"}
	v := AsValue(items)
	v.Swap(0, 2)
	if want := []any{"b", "a", "c"}; !reflect.DeepEqual(items, want) {
		t.Errorf("swapped items = %v, want %v", items, want)
	}
}

// TestValueMapString checks that Map on a string uses the value that the
// MapFunc returns, as for slices.
func TestValueMapString(t *testing.T) {
	upper := func(_, _ int, key, value *Value) (*Value, *Value, error) {
		return key, AsValue(strings.ToUpper(string(rune(value.Integer())))), nil
	}
	out, err := AsValue("abc").Map(upper)
	if err != nil || out.Interface() != "ABC" {
		t.Errorf("string Map = %v, %v; want %q", out.Interface(), err, "ABC")
	}
	codes := func(_, _ int, key, value *Value) (*Value, *Value, error) {
		return key, AsValue(int(value.Integer())), nil
	}
	out, err = AsValue("ab").Map(codes)
	if want := []any{97, 98}; err != nil || !reflect.DeepEqual(out.Interface(), want) {
		t.Errorf("string Map = %v, %v; want %v", out.Interface(), err, want)
	}
}

// TestValuePrefixedIntegerStrings checks the conversion of strings with a
// base prefix to integers.
func TestValuePrefixedIntegerStrings(t *testing.T) {
	tests := map[string]int{"012": 10, "0o12": 10, "0x1f": 31, "0b101": 5, "07": 7, "00": 0}
	for in, want := range tests {
		if got := AsValue(in).Integer(); got != want {
			t.Errorf("AsValue(%q).Integer() = %d, want %d", in, got, want)
		}
		if got := AsValue(in).Int64(); got != int64(want) {
			t.Errorf("AsValue(%q).Int64() = %d, want %d", in, got, want)
		}
	}
}
