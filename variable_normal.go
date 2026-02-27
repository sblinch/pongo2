//go:build !pongo2nomethods

package pongo2

import (
	"reflect"
)

// resolveNextPart resolves the next part of a variable path from the current value.
// Returns (resolved value, isNil, error).
func (vr *variableResolver) resolveNextPart(
	ctx *ExecutionContext,
	current reflect.Value,
	part *variablePart,
) (reflect.Value, bool, error) {
	// Check for method call first; this causes Go to have to retain all public methods on all structs, so we also
	// support building with -tags pongo2nomethods to disable this functionality and allow dead-code elimination
	if part.typ == varTypeIdent {
		funcValue := current.MethodByName(part.s)
		if funcValue.IsValid() {
			return funcValue, false, nil
		}
	}

	// Resolve pointer
	if current.Kind() == reflect.Ptr {
		current = current.Elem()
		if !current.IsValid() {
			return reflect.Value{}, true, nil
		}
	}

	return vr.resolvePartByType(ctx, current, part)
}
