//go:build !pongo2nomethods

package pongo2

import (
	"reflect"
)

// typeMethod returns the method of t called name, for method calls in
// templates. A method lookup by a name that is not constant makes the linker
// keep all exported methods of all types; build with -tags pongo2nomethods to
// disable method calls and allow dead-code elimination of these methods.
func typeMethod(t reflect.Type, name string) (reflect.Method, bool) {
	return t.MethodByName(name)
}

// methodValue returns the method of v with the index that typeMethod found.
func methodValue(v reflect.Value, index int) reflect.Value {
	return v.Method(index)
}
