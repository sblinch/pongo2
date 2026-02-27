//go:build pongo2nomethods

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
	// Resolve pointer
	if current.Kind() == reflect.Ptr {
		current = current.Elem()
		if !current.IsValid() {
			return reflect.Value{}, true, nil
		}
	}

	return vr.resolvePartByType(ctx, current, part)
}
