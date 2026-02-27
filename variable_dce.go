//go:build pongo2nomethods

package pongo2

import (
	"reflect"
)

// typeMethod finds no method, so templates cannot call methods and the linker
// can remove exported methods that nothing else uses. block.Super is the
// engine's own method and stays available; its name is constant, so it does
// not stop dead-code elimination.
func typeMethod(t reflect.Type, name string) (reflect.Method, bool) {
	if t == typeOfBlockInformation && name == "Super" {
		return t.MethodByName("Super")
	}
	return reflect.Method{}, false
}

// methodValue returns the method of v that typeMethod found. In this build
// that is always block.Super.
func methodValue(v reflect.Value, _ int) reflect.Value {
	return v.MethodByName("Super")
}
