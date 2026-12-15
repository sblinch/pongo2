package pongo2

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// DeepResolver resolves values outside of a template like a variable of a
// template with DeepResolve set. Each call to Resolve or Evaluate is a render
// of its own with the limits of the template set.
type DeepResolver struct {
	vr     *variableResolver
	tpl    *Template
	public Context
	// opts are the execution settings of tpl.Options, with DeepResolve set.
	opts executionOptions
}

// DeepResolver returns a DeepResolver with the context ctx and a copy of the
// options of the set.
func (ts *TemplateSet) DeepResolver(ctx Context) *DeepResolver {
	if ctx == nil {
		ctx = Context{}
	}

	tpl := &Template{
		set:         ts,
		isTplString: true,
		name:        "<string>",
		Options:     newOptions().Update(ts.Options),
	}
	opts := newExecutionOptions(tpl.Options)
	opts.DeepResolve = true

	return &DeepResolver{
		vr:     &variableResolver{},
		tpl:    tpl,
		public: ctx,
		opts:   opts,
	}
}

// UpdateContext adds the entries of ctx to the context of the resolver.
func (dr *DeepResolver) UpdateContext(ctx Context) {
	dr.public.Update(ctx)
}

// UpdateOptions updates the options of the resolver from other, like
// Options.Update. DeepResolve stays set.
func (dr *DeepResolver) UpdateOptions(other *Options) {
	dr.tpl.Options.Update(other)
	dr.opts = newExecutionOptions(dr.tpl.Options)
	dr.opts.DeepResolve = true
}

// Evaluate resolves the expression s, as the variable tag {{ s }}, deeply.
func (dr *DeepResolver) Evaluate(s string) (*Value, error) {
	return dr.Resolve("{{ " + s + " }}")
}

// Resolve resolves i deeply: strings with template tags and *Template values
// are evaluated, also in maps and slices. If nothing changes, it returns i.
func (dr *DeepResolver) Resolve(i interface{}) (*Value, error) {
	ctx := acquireRootExecutionContext(dr.tpl, dr.public, nil)
	defer releaseRootExecutionContext(ctx)
	ctx.executionOptions = dr.opts

	r, modified, err := dr.vr.resolveInterface(ctx, i, nil)
	if err != nil {
		return nil, err
	}
	if !modified {
		r = i
	}
	return AsValue(r), nil
}

// resolveDeep resolves the value of a variable part deeply. A template string
// or *Template escapes its own variables by the autoescape state of ctx, so its
// string output is marked safe when ctx escapes output.
func (vr *variableResolver) resolveDeep(ctx *ExecutionContext, current reflect.Value) (resolved reflect.Value, safe, modified bool, err error) {
	r, modified, err := vr.resolveInterface(ctx, current.Interface(), nil)
	if err != nil || !modified {
		return reflect.Value{}, false, false, err
	}
	resolved = reflect.ValueOf(r)
	switch current.Interface().(type) {
	case string, *Template:
		safe = resolved.Kind() == reflect.String && ctx.escapesOutput()
	}
	return resolved, safe, true, nil
}

// containerID identifies a map, slice or array that holds the value being
// deeply resolved.
type containerID struct {
	ptr uintptr // zero for an array, which cannot hold itself
	len int
}

// enterContainer returns path with the map, slice or array rv added, before
// the items of rv are resolved. It fails if rv holds itself, if the containers
// nest deeper than maxRenderDepth, or if the items exceed the step limit.
func enterContainer(ctx *ExecutionContext, path []containerID, rv reflect.Value) ([]containerID, error) {
	if len(path) >= maxRenderDepth {
		return nil, deepDepthError(ctx)
	}
	id := containerID{len: rv.Len()}
	if rv.Kind() != reflect.Array {
		id.ptr = rv.Pointer()
		if slices.Contains(path, id) {
			return nil, ctx.stopError(errors.New("deep resolution of a value that contains itself is not possible"), nil)
		}
	}
	if err := ctx.countSteps(id.len); err != nil {
		return nil, err
	}
	return append(path, id), nil
}

func (vr *variableResolver) resolveMap(ctx *ExecutionContext, m map[string]interface{}, path []containerID) (map[string]interface{}, bool, error) {
	path, err := enterContainer(ctx, path, reflect.ValueOf(m))
	if err != nil {
		return nil, false, err
	}

	modified := false

	r := make(map[string]interface{})
	for k, v := range m {
		newV, elementModified, err := vr.resolveInterface(ctx, v, path)
		if err != nil {
			return nil, false, err
		}
		modified = modified || elementModified
		r[k] = newV
	}
	return r, modified, nil
}

func (vr *variableResolver) resolveSlice(ctx *ExecutionContext, s []interface{}, path []containerID) ([]interface{}, bool, error) {
	path, err := enterContainer(ctx, path, reflect.ValueOf(s))
	if err != nil {
		return nil, false, err
	}

	modified := false

	r := make([]interface{}, len(s))
	for k, v := range s {
		newV, elementModified, err := vr.resolveInterface(ctx, v, path)
		if err != nil {
			return nil, false, err
		}
		modified = modified || elementModified
		r[k] = newV
	}
	return r, modified, nil
}

// resolveInterface resolves i deeply. path holds the containers that hold i.
func (vr *variableResolver) resolveInterface(ctx *ExecutionContext, i interface{}, path []containerID) (interface{}, bool, error) {
	switch it := i.(type) {
	case map[string]interface{}:
		return vr.resolveMap(ctx, it, path)

	case Context:
		return vr.resolveMap(ctx, it, path)

	case []interface{}:
		return vr.resolveSlice(ctx, it, path)

	case MultiPart:
		resolved, _, err := vr.resolveSlice(ctx, it, path)
		if err != nil {
			return nil, false, err
		}

		b := strings.Builder{}
		for _, v := range resolved {
			s, ok := v.(string)
			if !ok {
				// String parts were escaped and counted as output when they were
				// evaluated; other parts are escaped here like a written value.
				escaped, err := autoescapeValue(ctx, AsValue(v))
				if err != nil {
					return nil, false, err
				}
				s = escaped.String()
				if err := ctx.countOutput(len(s)); err != nil {
					return nil, false, err
				}
			}
			b.WriteString(s)
		}

		return b.String(), true, nil

	case *Template:
		ok := ctx.enterNested()
		defer ctx.leaveNested()
		if !ok {
			return nil, false, deepDepthError(ctx)
		}

		resolved, err := it.evaluateNested(ctx, ctx.Public)
		if err != nil {
			return nil, false, err
		}

		return resolved, true, err

	case string:
		if !strings.Contains(it, "{{") && !strings.Contains(it, "{%") {
			return it, false, nil
		}

		// The level also covers the resolution of the result below.
		ok := ctx.enterNested()
		defer ctx.leaveNested()
		if !ok {
			return nil, false, deepDepthError(ctx)
		}

		tpl, err := ctx.template.set.FromString(it)
		if err != nil {
			return nil, false, err
		}
		resolved, err := tpl.evaluateNested(ctx, ctx.Public)
		if err != nil {
			return nil, false, err
		}
		if s, ok := resolved.(string); ok && s == it {
			return resolved, false, nil
		}

		r, _, err := vr.resolveInterface(ctx, resolved, path)

		if s, ok := r.(string); ok && s == it {
			return r, false, nil
		}

		return r, true, err

	default:
		v := AsValue(i)
		if v.IsMap() || v.IsSliceOrArray() {
			path, err := enterContainer(ctx, path, v.getResolvedValue())
			if err != nil {
				return nil, false, err
			}
			modified := false
			// custom map/slice type (not map[string]interface{}/[]interface{}
			newVal, err := v.Map(func(idx, count int, key, value *Value) (newKey, newValue *Value, err error) {
				val, elementModified, e := vr.resolveInterface(ctx, value.Interface(), path)
				if e != nil {
					return nil, nil, &Error{OrigError: e}
				}
				modified = modified || elementModified
				return key, AsValue(val), nil
			})
			if err != nil {
				return nil, false, err
			}
			return newVal.Interface(), modified, nil
		} else {
			return i, false, nil
		}
	}
}

// deepDepthError returns the error for deep resolution that nests deeper than
// maxRenderDepth.
func deepDepthError(ctx *ExecutionContext) error {
	return ctx.stopError(fmt.Errorf("maximum deep resolution depth reached (max is %v)", maxRenderDepth), nil)
}
