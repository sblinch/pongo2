package pongo2

import (
	"errors"
	"fmt"
	"go/token"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	minCachedInt = -16
	maxCachedInt = 256
)

var (
	valueNil       = &Value{}
	valueTrue      = &Value{val: reflect.ValueOf(true)}
	valueFalse     = &Value{val: reflect.ValueOf(false)}
	valueEmpty     = &Value{val: reflect.ValueOf("")}
	valueSafeEmpty = &Value{val: reflect.ValueOf(""), safe: true}
	valueStrS      = &Value{val: reflect.ValueOf("s")}

	cachedIntValues [maxCachedInt - minCachedInt + 1]Value

	typeOfStringer         = reflect.TypeFor[fmt.Stringer]()
	typeOfTime             = reflect.TypeFor[time.Time]()
	typeOfTemplate         = reflect.TypeFor[Template]()
	typeOfTagCycleValuePtr = reflect.TypeFor[*tagCycleValue]()
)

func init() {
	for i := minCachedInt; i <= maxCachedInt; i++ {
		cachedIntValues[i-minCachedInt] = Value{val: reflect.ValueOf(i)}
	}
}

func asBoolValue(b bool) *Value {
	if b {
		return valueTrue
	}
	return valueFalse
}

func asIntValue(n int) *Value {
	if n >= minCachedInt && n <= maxCachedInt {
		return &cachedIntValues[n-minCachedInt]
	}
	return &Value{val: reflect.ValueOf(n)}
}

// Value wraps any Go value for use in templates and tracks whether it is marked safe.
type Value struct {
	val  reflect.Value
	safe bool // used to indicate whether a Value needs explicit escaping in the template
}

// AsValue converts any given value to a pongo2.Value
// Usually being used within own functions passed to a template
// through a Context or within filter functions.
//
// Example:
//
//	AsValue("my string")
func AsValue(i any) *Value {
	if i == nil {
		return valueNil
	}
	switch v := i.(type) {
	case *Value:
		if v == nil {
			return valueNil
		}
		return v
	case Value:
		return &v
	case bool:
		return asBoolValue(v)
	case int:
		return asIntValue(v)
	case string:
		if v == "" {
			return valueEmpty
		}
	}
	return &Value{
		val: reflect.ValueOf(i),
	}
}

// AsSafeValue works like AsValue, but does not apply the 'escape' filter.
func AsSafeValue(i any) *Value {
	switch v := i.(type) {
	case *Value:
		if v == nil {
			return &Value{safe: true}
		}
		return &Value{val: v.val, safe: true}
	case Value:
		return &Value{val: v.val, safe: true}
	case string:
		if v == "" {
			return valueSafeEmpty
		}
	}
	return &Value{
		val:  reflect.ValueOf(i),
		safe: true,
	}
}

// valueFromReflect unwraps any nested interfaces and *Value wrappers from rv,
// preserving whether any wrapper was marked safe.
func valueFromReflect(rv reflect.Value) Value {
	var safe bool
	for depth := 0; depth < maxDerefDepth && rv.IsValid(); depth++ {
		if rv.Kind() == reflect.Interface {
			rv = rv.Elem()
			continue
		}
		if rv.Type() == typeOfValuePtr && rv.CanInterface() {
			vp := rv.Interface().(*Value)
			if vp == nil {
				return Value{}
			}
			if vp.safe {
				safe = true
			}
			rv = vp.val
			continue
		}
		break
	}
	return Value{val: rv, safe: safe}
}

func (v *Value) unpackedValue() reflect.Value {
	rv := v.val
	for rv.IsValid() && rv.Kind() == reflect.Interface {
		rv = rv.Elem()
	}
	return rv
}

// maxSafeUnwrapDepth bounds the wrapper chain isMarkedSafe inspects, so
// self-referencing cycle values cannot make it loop forever.
const maxSafeUnwrapDepth = 16

// isMarkedSafe reports whether v, or a *Value or cycle value it wraps, is
// marked safe and must therefore not be autoescaped.
func (v *Value) isMarkedSafe() bool {
	for depth := 0; v != nil && depth < maxSafeUnwrapDepth; depth++ {
		if v.safe {
			return true
		}
		rv := v.unpackedValue()
		if !rv.IsValid() || rv.Kind() != reflect.Pointer || !rv.CanInterface() {
			return false
		}
		switch rv.Type() {
		case typeOfValuePtr:
			v = rv.Interface().(*Value)
		case typeOfTagCycleValuePtr:
			inner := rv.Interface().(*tagCycleValue)
			if inner == nil {
				return false
			}
			v = inner.value
		default:
			return false
		}
	}
	return false
}

// maxDerefDepth bounds pointer/interface dereferencing so cyclic pointers
// cannot cause an infinite loop.
const maxDerefDepth = 64

func (v *Value) getResolvedValue() reflect.Value {
	rv := v.val
	// Unwrap interfaces, *Value wrappers, and pointers to get to the underlying value.
	for depth := 0; depth < maxDerefDepth && rv.IsValid(); depth++ {
		if rv.Kind() == reflect.Interface {
			rv = rv.Elem()
			continue
		}
		if rv.Type() == typeOfValuePtr && rv.CanInterface() {
			vp := rv.Interface().(*Value)
			if vp == nil {
				return reflect.Value{}
			}
			rv = vp.val
			continue
		}
		if rv.Kind() == reflect.Pointer {
			rv = rv.Elem()
			continue
		}
		break
	}
	return rv
}

// IsString checks whether the underlying value is a string
func (v *Value) IsString() bool {
	return v.getResolvedValue().Kind() == reflect.String || v.IsTemplate()
}

// IsStringer checks whether the underlying value is a string or implements
// fmt.Stringer.
func (v *Value) IsStringer() bool {
	return v.IsString() || hasStringMethod(v.unpackedValue())
}

// hasStringMethod reports whether String uses the String method of the
// unpacked value ut.
func hasStringMethod(ut reflect.Value) bool {
	return ut.IsValid() && ut.CanInterface() && ut.Type().NumMethod() > 0 && ut.Type().Implements(typeOfStringer)
}

// IsBool checks whether the underlying value is a bool
func (v *Value) IsBool() bool {
	return v.getResolvedValue().Kind() == reflect.Bool
}

// IsFloat checks whether the underlying value is a float
func (v *Value) IsFloat() bool {
	kind := v.getResolvedValue().Kind()
	return kind == reflect.Float32 || kind == reflect.Float64
}

// IsInteger checks whether the underlying value is an integer
func (v *Value) IsInteger() bool {
	kind := v.getResolvedValue().Kind()
	return kind == reflect.Int ||
		kind == reflect.Int8 ||
		kind == reflect.Int16 ||
		kind == reflect.Int32 ||
		kind == reflect.Int64 ||
		kind == reflect.Uint ||
		kind == reflect.Uint8 ||
		kind == reflect.Uint16 ||
		kind == reflect.Uint32 ||
		kind == reflect.Uint64
}

// Is64BitInteger checks whether the underlying value is an int64 or a uint64.
func (v *Value) Is64BitInteger() bool {
	kind := v.getResolvedValue().Kind()
	return kind == reflect.Int64 || kind == reflect.Uint64
}

// IsNumber checks whether the underlying value is either an integer
// or a float.
func (v *Value) IsNumber() bool {
	return v.IsInteger() || v.IsFloat()
}

// IsTime checks whether the underlying value is a time.Time.
func (v *Value) IsTime() bool {
	rv := v.getResolvedValue()
	return rv.IsValid() && rv.Type() == typeOfTime
}

// IsNil checks whether the underlying value is NIL
func (v *Value) IsNil() bool {
	// fmt.Printf("%+v\n", v.getResolvedValue().Type().String())
	return !v.getResolvedValue().IsValid()
}

// IsScalar checks whether the underlying value is a string, a number, a bool
// or a Template.
func (v *Value) IsScalar() bool {
	kind := v.getResolvedValue().Kind()
	switch kind {
	case reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64,
		reflect.Bool:
		return true
	case reflect.Struct:
		return v.IsTemplate()
	}
	return false
}

// IsTemplate checks whether the underlying value is a Template.
func (v *Value) IsTemplate() bool {
	rv := v.getResolvedValue()
	return rv.IsValid() && rv.Type() == typeOfTemplate
}

// EvaluateTemplate evaluates the underlying *Template with ctx (see
// Template.Evaluate). If the underlying value is not a template, it returns a
// nil value.
func (v *Value) EvaluateTemplate(ctx Context) (*Value, error) {
	val := v.val
	for val.IsValid() {
		switch val.Kind() {
		case reflect.Interface, reflect.Ptr:
			val = val.Elem()
		case reflect.Struct:
			if val.Type() != typeOfTemplate {
				return AsValue(nil), nil
			}
			if !val.CanAddr() {
				// A copy of a Template shares its tokens but not its whitespace
				// state, so evaluating it could trim the tokens again.
				return nil, errors.New("a template held by value cannot be evaluated, use *Template")
			}
			tpl, _ := reflect.TypeAssert[*Template](val.Addr())
			evaluated, err := tpl.Evaluate(ctx)
			if err != nil {
				return nil, err
			}
			return AsValue(evaluated), nil
		default:
			return AsValue(nil), nil
		}
	}

	return AsValue(nil), nil
}

// String returns a string for the underlying value. If this value is not
// of type string, pongo2 tries to convert it. Currently the following
// types for underlying values are supported:
//
//  1. string
//  2. int/uint (any size)
//  3. float (any precision)
//  4. bool
//  5. time.Time
//  6. String() will be called on the underlying value if provided
//
// NIL values will lead to an empty string. Unsupported types are leading
// to their respective type name.
func (v *Value) String() string {
	if v.IsNil() {
		return ""
	}

	if ut := v.unpackedValue(); hasStringMethod(ut) {
		return safeStringer(ut)
	}

	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.String:
		return rv.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(rv.Uint(), 10)
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(rv.Float(), 'f', 6, 64)
	case reflect.Bool:
		if rv.Bool() {
			return "True"
		}
		return "False"
	default:
		logf("Value.String() not implemented for type: %s\n", rv.Kind().String())
		return rv.String()
	}
}

// safeStringer calls ut.Interface().(fmt.Stringer).String(), guarding against
// the Go runtime wrapper panic when a struct embeds a nil pointer whose element
// type promotes a value-receiver String() method.
func safeStringer(ut reflect.Value) (out string) {
	if ut.Kind() == reflect.Struct && hasNilEmbeddedValueStringer(ut, 0) {
		defer func() {
			if recover() != nil {
				out = ""
			}
		}()
	}
	return ut.Interface().(fmt.Stringer).String()
}

// hasNilEmbeddedValueStringer reports whether struct value v has a nil
// anonymous pointer field (directly or through nested embedded structs) whose
// element type implements fmt.Stringer.
func hasNilEmbeddedValueStringer(v reflect.Value, depth int) bool {
	if depth >= maxDerefDepth || v.Kind() != reflect.Struct {
		return false
	}
	t := v.Type()
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.Anonymous {
			continue
		}
		fv := v.Field(i)
		switch fv.Kind() {
		case reflect.Pointer:
			if fv.IsNil() {
				if sf.Type.Elem().Implements(typeOfStringer) {
					return true
				}
				continue
			}
			if fv.Elem().Kind() == reflect.Struct && hasNilEmbeddedValueStringer(fv.Elem(), depth+1) {
				return true
			}
		case reflect.Struct:
			if hasNilEmbeddedValueStringer(fv, depth+1) {
				return true
			}
		default:
			// Non-struct, non-pointer anonymous fields cannot be nil pointers.
		}
	}
	return false
}

// floatToInt converts f to int, returning 0 for NaN/Inf and clamping
// out-of-range magnitudes instead of triggering architecture-dependent overflow.
func floatToInt(f float64) int {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	if f >= float64(math.MaxInt) {
		return math.MaxInt
	}
	if f <= float64(math.MinInt) {
		return math.MinInt
	}
	return int(f)
}

// floatToInt64 converts f to int64, clamping out-of-range values and mapping
// NaN and infinities to 0.
func floatToInt64(f float64) int64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	if f >= math.MaxInt64 {
		return math.MaxInt64
	}
	if f <= math.MinInt64 {
		return math.MinInt64
	}
	return int64(f)
}

// parsePrefixedInteger parses s as a hexadecimal (0x), binary (0b) or octal
// (0o or 0) integer. It returns false if s has none of these prefixes.
func parsePrefixedInteger(s string) (int64, bool) {
	if len(s) < 2 || s[0] != '0' {
		return 0, false
	}
	var base int
	digits := s[2:]
	switch s[1] {
	case 'x':
		base = 16
	case 'b':
		base = 2
	case 'o':
		base = 8
	case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		// Only the leading 0 is the prefix.
		base = 8
		digits = s[1:]
	default:
		return 0, false
	}
	i, _ := strconv.ParseInt(digits, base, 64)
	return i, true
}

// Integer returns the underlying value as an integer (converts the underlying
// value, if necessary). If it's not possible to convert the underlying value,
// it will return 0.
func (v *Value) Integer() int {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u := rv.Uint()
		if u > math.MaxInt {
			return math.MaxInt
		}
		return int(u)
	case reflect.Float32, reflect.Float64:
		return floatToInt(rv.Float())
	case reflect.String:
		s := rv.String()
		if i, ok := parsePrefixedInteger(s); ok {
			return int(i)
		}
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return int(i)
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0
		}
		return floatToInt(f)
	default:
		logf("Value.Integer() not available for type: %s\n", rv.Kind().String())
		return 0
	}
}

// Int64 is like Integer but returns an int64
func (v *Value) Int64() int64 {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u := rv.Uint()
		if u > math.MaxInt64 {
			return math.MaxInt64
		}
		return int64(u)
	case reflect.Float32, reflect.Float64:
		return floatToInt64(rv.Float())
	case reflect.String:
		s := rv.String()
		if i, ok := parsePrefixedInteger(s); ok {
			return i
		}
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0
		}
		return floatToInt64(f)
	default:
		logf("Value.Int64() not available for type: %s\n", rv.Kind().String())
		return 0
	}
}

// Float returns the underlying value as a float (converts the underlying
// value, if necessary). If it's not possible to convert the underlying value,
// it will return 0.0.
func (v *Value) Float() float64 {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(rv.Uint())
	case reflect.Float32, reflect.Float64:
		return rv.Float()
	case reflect.String:
		// Try to convert from string to float64 (base 10)
		f, err := strconv.ParseFloat(rv.String(), 64)
		if err != nil {
			return 0.0
		}
		return f
	default:
		logf("Value.Float() not available for type: %s\n", rv.Kind().String())
		return 0.0
	}
}

// Bool returns the underlying value as bool. If the value is not bool, false
// will always be returned. If you're looking for true/false-evaluation of the
// underlying value, have a look on the IsTrue()-function.
func (v *Value) Bool() bool {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Bool:
		return rv.Bool()
	default:
		logf("Value.Bool() not available for type: %s\n", rv.Kind().String())
		return false
	}
}

// Time returns the underlying value as time.Time.
// If the underlying value is not a time.Time, it returns the zero value of time.Time.
func (v *Value) Time() time.Time {
	if tm, ok := TypeAssertResolved[time.Time](v); ok {
		return tm
	}
	return time.Time{}
}

// IsTrue tries to evaluate the underlying value the Pythonic-way:
//
// Returns TRUE in one the following cases:
//
//   - int != 0
//   - uint != 0
//   - float != 0.0
//   - len(array/chan/map/slice/string) > 0
//   - bool == true
//   - underlying value is a struct
//
// Otherwise returns always FALSE.
func (v *Value) IsTrue() bool {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return rv.Uint() != 0
	case reflect.Float32, reflect.Float64:
		return rv.Float() != 0
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		return rv.Len() > 0
	case reflect.Bool:
		return rv.Bool()
	case reflect.Struct:
		return true // struct instance is always true
	default:
		logf("Value.IsTrue() not available for type: %s\n", rv.Kind().String())
		return false
	}
}

// Negate tries to negate the underlying value. It's mainly used for
// the NOT-operator and in conjunction with a call to
// return_value.IsTrue() afterwards.
//
// Example:
//
//	AsValue(1).Negate().IsTrue() == false
func (v *Value) Negate() *Value {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.Integer() != 0 {
			return asIntValue(0)
		}
		return asIntValue(1)
	case reflect.Float32, reflect.Float64:
		if v.Float() != 0.0 {
			return AsValue(float64(0.0))
		}
		return AsValue(float64(1.0))
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		return asBoolValue(rv.Len() == 0)
	case reflect.Bool:
		return asBoolValue(!rv.Bool())
	case reflect.Struct:
		return valueFalse
	default:
		logf("Value.IsTrue() not available for type: %s\n", rv.Kind().String())
		return valueTrue
	}
}

// Len returns the length for an array, chan, map, slice or string.
// Otherwise it will return 0.
func (v *Value) Len() int {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice:
		return rv.Len()
	case reflect.String:
		return utf8.RuneCountInString(rv.String())
	default:
		logf("Value.Len() not available for type: %s\n", rv.Kind().String())
		return 0
	}
}

// Slice slices an array, slice or string. Otherwise it will
// return nil.
func (v *Value) Slice(i, j int) *Value {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Array, reflect.Slice:
		length := rv.Len()
		i = max(i, 0)
		j = max(j, i)
		j = min(j, length)
		i = min(i, j)
		if rv.Kind() == reflect.Array && !rv.CanAddr() {
			// reflect can only slice addressable arrays, so slice a copy.
			cp := reflect.New(rv.Type()).Elem()
			cp.Set(rv)
			rv = cp
		}
		return AsValue(rv.Slice(i, j).Interface())
	case reflect.String:
		runes := []rune(rv.String())
		length := len(runes)
		i = max(i, 0)
		j = max(j, i)
		j = min(j, length)
		i = min(i, j)
		return AsValue(string(runes[i:j]))
	default:
		logf("Value.Slice() not available for type: %s\n", rv.Kind().String())
		return valueNil
	}
}

// Index gets the i-th item of an array, slice or string. Otherwise
// it will return NIL.
func (v *Value) Index(i int) *Value {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Array, reflect.Slice:
		if i < 0 || i >= rv.Len() {
			return valueNil
		}
		item := valueFromReflect(rv.Index(i))
		return &item
	case reflect.String:
		runes := []rune(rv.String())
		if i < 0 || i >= len(runes) {
			return valueEmpty
		}
		return AsValue(string(runes[i]))
	default:
		logf("Value.Index() not available for type: %s\n", rv.Kind().String())
		return valueNil
	}
}

// SetIndex sets the i-th item of an array or slice. Will panic if the underlying value of val does not match the
// element type of the array or slice.
func (v *Value) SetIndex(i int, val *Value) {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Array, reflect.Slice:
		if i < v.Len() {
			rv.Index(i).Set(val.getResolvedValue())
		}
	default:
		logf("Value.SetIndex() not available for type: %s\n", rv.Kind().String())
	}
}

// Contains checks whether the underlying value (which must be of type struct, map,
// string, array or slice) contains of another Value (e. g. used to check
// whether a struct contains of a specific field or a map contains a specific key).
//
// Example:
//
//	AsValue("Hello, World!").Contains(AsValue("World")) == true
func (v *Value) Contains(other *Value) bool {
	baseValue := v.getResolvedValue()
	switch baseValue.Kind() {
	case reflect.Struct:
		return exportedFieldByName(baseValue, other.String()).IsValid()
	case reflect.Map:
		// We can't check against invalid or unhashable types.
		if !other.val.IsValid() {
			return false
		}
		otherResolved := other.getResolvedValue()
		if !otherResolved.IsValid() || !otherResolved.Comparable() {
			return false
		}
		// Ensure that map key type is equal to the resolved other type.
		if baseValue.Type().Key() != otherResolved.Type() {
			return false
		}

		mapValue := baseValue.MapIndex(otherResolved)
		return mapValue.IsValid()
	case reflect.String:
		return strings.Contains(baseValue.String(), other.String())

	case reflect.Slice, reflect.Array:
		for i := 0; i < baseValue.Len(); i++ {
			itemVal := valueFromReflect(baseValue.Index(i))
			if other.EqualValueTo(&itemVal) {
				return true
			}
		}
		return false

	default:
		logf("Value.Contains() not available for type: %s\n", baseValue.Kind().String())
		return false
	}
}

// CanSlice checks whether the underlying value is of type array, slice or string.
// You normally would use CanSlice() before using the Slice() operation.
func (v *Value) CanSlice() bool {
	switch v.getResolvedValue().Kind() {
	case reflect.Array, reflect.Slice, reflect.String:
		return true
	default:
		return false
	}
}

// IsSliceOrArray returns true if the value is a slice or array (not a string)
func (v *Value) IsSliceOrArray() bool {
	switch v.getResolvedValue().Kind() {
	case reflect.Array, reflect.Slice:
		return true
	default:
		return false
	}
}

// IsIterable checks whether the underlying value is iterable
func (v *Value) IsIterable() bool {
	switch v.getResolvedValue().Kind() {
	case reflect.Array, reflect.Slice, reflect.Map, reflect.String:
		return true
	}
	return false
}

// IsMap checks whether the underlying value is a map
func (v *Value) IsMap() bool {
	return v.getResolvedValue().Kind() == reflect.Map
}

// IsStruct checks whether the underlying value is a struct
func (v *Value) IsStruct() bool {
	return v.getResolvedValue().Kind() == reflect.Struct
}

// exportedFieldByName returns the struct field called name, or an invalid value
// if it is missing, unexported or behind a nil embedded pointer.
func exportedFieldByName(v reflect.Value, name string) reflect.Value {
	sf, ok := v.Type().FieldByName(name)
	if !ok {
		return reflect.Value{}
	}
	return exportedField(v, sf)
}

// variableFieldByName returns the field of struct v that a template variable
// part name refers to (see variableStructField), or the zero Value.
func variableFieldByName(v reflect.Value, name string, ignoreCase bool) reflect.Value {
	sf, _, ok := variableStructField(v.Type(), name, ignoreCase)
	if !ok {
		return reflect.Value{}
	}
	return exportedField(v, sf)
}

// variableStructField finds the exported field name of struct type t: first by
// exact name, then (if ignoreCase is true) ignoring case. Each search uses Go's
// rules for promoted fields, and then it searches the embedded structs depth
// first in declaration order, so a name that more embedded structs have
// resolves to the first one. folded reports that the field was found by
// ignoring case.
func variableStructField(t reflect.Type, name string, ignoreCase bool) (sf reflect.StructField, folded, ok bool) {
	if sf, ok := searchStructField(t, name, false); ok {
		return sf, false, true
	}
	if ignoreCase {
		if sf, ok := searchStructField(t, name, true); ok {
			return sf, true, true
		}
	}
	return reflect.StructField{}, false, false
}

// searchStructField does one search of variableStructField. If fold is true,
// it compares names under Unicode case folding.
func searchStructField(t reflect.Type, name string, fold bool) (reflect.StructField, bool) {
	if sf, ok := promotedStructField(t, name, fold); ok {
		return sf, true
	}
	return embeddedStructField(t, name, fold, map[reflect.Type]bool{t: true})
}

// promotedStructField finds the exported field name of struct type t by Go's
// rules. If fold is true, it compares names under Unicode case folding.
func promotedStructField(t reflect.Type, name string, fold bool) (reflect.StructField, bool) {
	if fold {
		return t.FieldByNameFunc(foldedExportedName(name))
	}
	sf, ok := t.FieldByName(name)
	return sf, ok && sf.IsExported()
}

// embeddedStructField does the depth-first search of searchStructField in the
// structs embedded in t. seen holds the struct types already searched, so a
// type that embeds a pointer to itself cannot cause an infinite loop.
func embeddedStructField(t reflect.Type, name string, fold bool, seen map[reflect.Type]bool) (reflect.StructField, bool) {
	for i := range t.NumField() {
		embedded := t.Field(i)
		et := embedded.Type
		if et.Kind() == reflect.Pointer {
			et = et.Elem()
		}
		if !embedded.Anonymous || et.Kind() != reflect.Struct || seen[et] {
			continue
		}
		seen[et] = true
		sf, ok := promotedStructField(et, name, fold)
		if !ok {
			sf, ok = embeddedStructField(et, name, fold, seen)
		}
		if ok {
			sf.Index = append([]int{i}, sf.Index...)
			return sf, true
		}
	}
	return reflect.StructField{}, false
}

// exportedField returns the field sf of struct v, or the zero Value if the
// field is hidden or behind a nil embedded pointer.
func exportedField(v reflect.Value, sf reflect.StructField) reflect.Value {
	f, err := v.FieldByIndexErr(sf.Index)
	if err != nil || !f.CanInterface() {
		return reflect.Value{}
	}
	return f
}

// foldedExportedName returns a FieldByNameFunc match function for the exported
// names that are equal to name under Unicode case folding.
func foldedExportedName(name string) func(string) bool {
	return func(fieldName string) bool {
		return token.IsExported(fieldName) && strings.EqualFold(fieldName, name)
	}
}

// lookupFolded returns the value of the key of m that is equal to key under
// Unicode case folding. If more keys match, the lowest key is used, so the
// result does not depend on the map order.
func lookupFolded(m map[string]any, key string) (any, bool) {
	var (
		val   any
		match string
		found bool
	)
	for k, v := range m {
		if strings.EqualFold(k, key) && (!found || k < match) {
			val, match, found = v, k, true
		}
	}
	return val, found
}

// foldedMapIndex is like lookupFolded for a map value with string keys (or
// interface keys that hold strings).
func foldedMapIndex(m reflect.Value, key string) reflect.Value {
	var (
		val   reflect.Value
		match string
		found bool
	)
	iter := m.MapRange()
	for iter.Next() {
		k := iter.Key()
		if k.Kind() == reflect.Interface {
			k = k.Elem()
		}
		if k.Kind() != reflect.String {
			continue
		}
		if ks := k.String(); strings.EqualFold(ks, key) && (!found || ks < match) {
			val, match, found = iter.Value(), ks, true
		}
	}
	return val
}

// Element returns a Value of the key name from a map[string]T. If the underlying value is not a map, an empty value
// will be returned.
func (v *Value) Element(name string) *Value {
	rv := v.getResolvedValue()
	for rv.Kind() == reflect.Interface && !rv.IsNil() {
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Map:
		key := reflect.ValueOf(name)
		keyType := rv.Type().Key()
		if keyType.Kind() == reflect.String {
			key = key.Convert(keyType)
		} else if !key.Type().AssignableTo(keyType) {
			return &Value{}
		}
		return &Value{val: rv.MapIndex(key)}
	}
	return &Value{}
}

// SetElement sets the key name of a map[string]T to value. If the underlying
// value is not a map, it does nothing.
func (v *Value) SetElement(name string, value *Value) {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Map:
		rv.SetMapIndex(reflect.ValueOf(name), value.getResolvedValue())
	}
}

// NestedElement is similar to Element, but accepts a string slice of strings representing a list of nested keys. For
// example, names={"foo","bar"} would attempt to return v.Element("foo").Element("bar").
func (v *Value) NestedElement(names []string) *Value {
	r := v
	for len(names) > 0 {
		if !r.IsMap() {
			return &Value{}
		}
		r = r.Element(names[0])
		names = names[1:]
	}

	return r
}

// Attribute returns the specified map attribute if the underlying value is a map. Dot-separated values are supported
// to access nested keys, eg: Attribute("foo") == map["foo"] and Attribute("foo.bar") == map["foo"]["bar"].
func (v *Value) Attribute(attribute string) *Value {
	return v.NestedElement(strings.Split(attribute, "."))
}

// GetItem retrieves a value from a map by key or a field from a struct by name.
// For maps, it attempts to convert the key to the map's key type.
// For structs, it uses the key's string representation as the field name.
// Returns nil Value if the key/field doesn't exist or the type doesn't support item access.
func (v *Value) GetItem(key *Value) *Value {
	if key.IsNil() {
		return valueNil
	}

	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Map:
		keyStr := key.String()
		mapKeyType := rv.Type().Key()

		// Try to get the map value using appropriate key type
		var mapKey reflect.Value
		switch mapKeyType.Kind() {
		case reflect.String:
			mapKey = reflect.ValueOf(keyStr).Convert(mapKeyType)
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			n, ok := exactInt64(key)
			if !ok || reflect.Zero(mapKeyType).OverflowInt(n) {
				return valueNil
			}
			mapKey = reflect.ValueOf(n).Convert(mapKeyType)
		default:
			// Try direct conversion if the key type matches and is hashable.
			keyResolved := key.getResolvedValue()
			if !keyResolved.IsValid() || !keyResolved.Comparable() || !keyResolved.Type().ConvertibleTo(mapKeyType) {
				return valueNil
			}
			mapKey = keyResolved.Convert(mapKeyType)
			if !mapKey.Comparable() {
				return valueNil
			}
		}

		val := rv.MapIndex(mapKey)
		if val.IsValid() {
			item := valueFromReflect(val)
			return &item
		}
		return valueNil

	case reflect.Struct:
		field := exportedFieldByName(rv, key.String())
		if field.IsValid() {
			item := valueFromReflect(field)
			return &item
		}
		return valueNil

	default:
		return valueNil
	}
}

// Iterate iterates over a map, array, slice or a string. It calls the
// function's first argument for every value with the following arguments:
//
//	idx      current 0-index
//	count    total amount of items
//	key      *Value for the key or item
//	value    *Value (only for maps, the respective value for a specific key)
//
// If the underlying value has no items or is not one of the types above,
// the empty function (function's second argument) will be called; it may be nil.
func (v *Value) Iterate(fn func(idx, count int, key, value *Value) bool, empty func()) {
	v.IterateOrder(fn, empty, false, false)
}

const iterateChunkSize = 64

// IterateOrder behaves like Value.Iterate, but can iterate through an array/slice/string in reverse. Does
// not affect the iteration through a map because maps don't have any particular order.
// However, you can force an order using the `sorted` keyword (and even use `reversed sorted`).
func (v *Value) IterateOrder(fn func(idx, count int, key, value *Value) bool, empty func(), reverse bool, sorted bool) {
	if empty == nil {
		empty = func() {}
	}
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Map:
		iterateMap(rv, fn, empty, reverse, sorted)
		return
	case reflect.Array, reflect.Slice:
		iterateSlice(rv, fn, empty, reverse, sorted)
		return
	case reflect.String:
		iterateString(rv.String(), fn, empty, reverse, sorted)
		return
	default:
		logf("Value.Iterate() not available for type: %s\n", rv.Kind().String())
	}
	empty()
}

func iterateMap(rv reflect.Value, fn func(idx, count int, key, value *Value) bool, empty func(), reverse, sorted bool) {
	keyLen := rv.Len()
	if keyLen == 0 {
		empty()
		return
	}
	if !sorted {
		iter := rv.MapRange()
		var chunk []Value
		offset := 0
		for idx := 0; iter.Next(); idx++ {
			if offset == len(chunk) {
				chunk = make([]Value, min(keyLen-idx, iterateChunkSize)*2)
				offset = 0
			}
			chunk[offset] = valueFromReflect(iter.Key())
			chunk[offset+1] = valueFromReflect(iter.Value())
			kPtr, vPtr := &chunk[offset], &chunk[offset+1]
			offset += 2
			if !fn(idx, keyLen, kPtr, vPtr) {
				return
			}
		}
		return
	}
	keys := sortedKeys(rv.MapKeys())
	if reverse {
		sort.Sort(sort.Reverse(keys))
	} else {
		sort.Sort(keys)
	}
	var chunk []Value
	offset := 0
	for idx, key := range keys {
		if offset == len(chunk) {
			chunk = make([]Value, min(keyLen-idx, iterateChunkSize)*2)
			offset = 0
		}
		chunk[offset] = valueFromReflect(key)
		chunk[offset+1] = valueFromReflect(rv.MapIndex(key))
		kPtr, vPtr := &chunk[offset], &chunk[offset+1]
		offset += 2
		if !fn(idx, keyLen, kPtr, vPtr) {
			return
		}
	}
}

func iterateSlice(rv reflect.Value, fn func(idx, count int, key, value *Value) bool, empty func(), reverse, sorted bool) {
	itemCount := rv.Len()
	if itemCount == 0 {
		empty()
		return
	}
	if !sorted {
		var chunk []Value
		offset := 0
		for i := range itemCount {
			if offset == len(chunk) {
				chunk = make([]Value, min(itemCount-i, iterateChunkSize))
				offset = 0
			}
			srcIdx := i
			if reverse {
				srcIdx = itemCount - 1 - i
			}
			chunk[offset] = valueFromReflect(rv.Index(srcIdx))
			ptr := &chunk[offset]
			offset++
			if !fn(i, itemCount, ptr, nil) {
				return
			}
		}
		return
	}
	vals := make([]Value, itemCount)
	items := make(valuesList, itemCount)
	for i := range itemCount {
		vals[i] = valueFromReflect(rv.Index(i))
		items[i] = &vals[i]
	}
	if reverse {
		sort.Sort(sort.Reverse(items))
	} else {
		sort.Sort(items)
	}
	for idx, item := range items {
		if !fn(idx, itemCount, item, nil) {
			return
		}
	}
}

func iterateString(s string, fn func(idx, count int, key, value *Value) bool, empty func(), reverse, sorted bool) {
	if s == "" {
		empty()
		return
	}
	if !sorted {
		charCount := utf8.RuneCountInString(s)
		var chunk []Value
		offset := 0
		if !reverse {
			pos := 0
			for i := range charCount {
				if offset == len(chunk) {
					chunk = make([]Value, min(charCount-i, iterateChunkSize))
					offset = 0
				}
				r, size := utf8.DecodeRuneInString(s[pos:])
				pos += size
				chunk[offset] = Value{val: reflect.ValueOf(string(r))}
				ptr := &chunk[offset]
				offset++
				if !fn(i, charCount, ptr, nil) {
					return
				}
			}
			return
		}
		pos := len(s)
		for i := range charCount {
			if offset == len(chunk) {
				chunk = make([]Value, min(charCount-i, iterateChunkSize))
				offset = 0
			}
			r, size := utf8.DecodeLastRuneInString(s[:pos])
			pos -= size
			chunk[offset] = Value{val: reflect.ValueOf(string(r))}
			ptr := &chunk[offset]
			offset++
			if !fn(i, charCount, ptr, nil) {
				return
			}
		}
		return
	}
	rs := []rune(s)
	charCount := len(rs)
	sort.SliceStable(rs, func(i, j int) bool {
		return rs[i] < rs[j]
	})
	if reverse {
		for i, j := 0, charCount-1; i < j; i, j = i+1, j-1 {
			rs[i], rs[j] = rs[j], rs[i]
		}
	}
	var chunk []Value
	offset := 0
	for i := range charCount {
		if offset == len(chunk) {
			chunk = make([]Value, min(charCount-i, iterateChunkSize))
			offset = 0
		}
		chunk[offset] = Value{val: reflect.ValueOf(string(rs[i]))}
		ptr := &chunk[offset]
		offset++
		if !fn(i, charCount, ptr, nil) {
			return
		}
	}
}

// MapFunc is the function called by Map() for each item in the Iterable. Note that unlike Iterate which (for backward
// compatibility) provides the item value as `key` when iterating over slices, Map always provides the item value as
// `value` for maps, slices, and strings. For slices and strings, `key` is nil.
type MapFunc func(idx, count int, key, value *Value) (newKey, newValue *Value, err error)

// Map is similar to Iterate, but it returns a new Value of the same kind as the underlying value which contains the
// Values returned by fn. If fn returns (nil, nil, nil) for any item, it will be omitted. If fn returns a non-nil Error,
// Map will abort and return the same Error with a nil Value.
//
// The types returned are:
// - If the underlying value is a Map: map[string]interface{}
// - If a slice: []interface{}
// - If a string: string if all returned Values are strings, bytes, or runes; otherwise []interface{}
// - Otherwise: nil
func (v *Value) Map(fn MapFunc) (*Value, error) {
	switch v.getResolvedValue().Kind() {
	case reflect.Map:
		keys := sortedKeys(v.getResolvedValue().MapKeys())
		keyLen := len(keys)
		r := make(map[string]interface{}, keyLen)
		for idx, key := range keys {
			value := v.getResolvedValue().MapIndex(key)
			newKey, newValue, err := fn(idx, keyLen, &Value{val: key}, &Value{val: value})
			if err != nil {
				return nil, err
			}
			if newKey != nil && newValue != nil {
				r[newKey.String()] = newValue.Interface()
			}
		}
		return AsValue(r), nil
	case reflect.Array, reflect.Slice:
		itemCount := v.getResolvedValue().Len()
		r := make([]interface{}, 0, itemCount)
		for idx := 0; idx < itemCount; idx++ {
			_, newItem, err := fn(idx, itemCount, nil, &Value{val: v.getResolvedValue().Index(idx)})
			if err != nil {
				return nil, err
			}
			if newItem != nil {
				r = append(r, newItem.Interface())
			}
		}
		return AsValue(r), nil
	case reflect.String:
		inputString := v.getResolvedValue().String()
		charCount := utf8.RuneCountInString(inputString)

		var (
			b strings.Builder
			r []interface{}
		)
		toString := true

	stringAgain:
		for i, c := range inputString {
			_, newC, err := fn(i, charCount, nil, &Value{val: reflect.ValueOf(c)})
			if err != nil {
				return nil, err
			}
			if newC == nil {
				continue
			}

			if toString {
				switch newC.getResolvedValue().Kind() {
				case reflect.Int8, reflect.Int32:
					// we can't know for certain that the map function is returning byte/rune values in this case, but it's
					// probably a fair bet
					b.WriteRune(rune(newC.Integer()))
				case reflect.String:
					b.WriteString(newC.String())
				default:
					toString = false
					r = make([]interface{}, 0, charCount)
					goto stringAgain
				}
			} else {
				r = append(r, newC.Interface())
			}
		}

		if toString {
			return AsValue(b.String()), nil
		} else {
			return AsValue(r), nil
		}
	default:
		return AsValue(nil), nil
	}
}

// ShallowCopy makes a shallow copy of the underlying value. If the underlying value is wrapped in pointer or
// interface{} values, those layers of indirection are removed in the returned value; otherwise the returned value is of
// the same type as the original.
func (v *Value) ShallowCopy() *Value {
	var r reflect.Value
	rv := v.getResolvedValue()
	wasPtr := v.val.Kind() == reflect.Ptr

	if v.IsMap() {
		r = reflect.MakeMapWithSize(rv.Type(), v.Len())
		for _, k := range rv.MapKeys() {
			r.SetMapIndex(k, rv.MapIndex(k))
		}

	} else if v.IsSliceOrArray() {
		r = reflect.MakeSlice(rv.Type(), 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			r = reflect.Append(r, rv.Index(i))
		}

	} else if rv.Kind() == reflect.Struct {
		r = reflect.New(rv.Type())
		rmap := r.Elem()
		// Set copies the whole struct, also its unexported fields.
		rmap.Set(rv)

		if !wasPtr {
			r = rmap
		}

	} else {
		r = reflect.New(rv.Type())
		rd := r.Elem()
		rd.Set(rv)
		r = rd
	}

	return &Value{val: r, safe: v.safe}
}

// Interface gives you access to the underlying value.
func (v *Value) Interface() any {
	if v.val.IsValid() {
		return v.val.Interface()
	}
	return nil
}

// isUnsignedKind reports whether k is an unsigned integer reflect.Kind.
func isUnsignedKind(k reflect.Kind) bool {
	switch k {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	default:
		return false
	}
}

// exactInt64 extracts an exact int64 from an integer or base-10 integer string.
func exactInt64(v *Value) (int64, bool) {
	rv := v.getResolvedValue()
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u := rv.Uint()
		if u > math.MaxInt64 {
			return 0, false
		}
		return int64(u), true
	case reflect.String:
		n, err := strconv.ParseInt(rv.String(), 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

// compareIntegers compares two integer reflect.Values accurately across signed
// and unsigned kinds without precision loss or clamping.
func compareIntegers(a, b reflect.Value) int {
	aUnsigned := isUnsignedKind(a.Kind())
	bUnsigned := isUnsignedKind(b.Kind())
	switch {
	case !aUnsigned && !bUnsigned:
		ai, bi := a.Int(), b.Int()
		if ai < bi {
			return -1
		}
		if ai > bi {
			return 1
		}
		return 0
	case aUnsigned && bUnsigned:
		au, bu := a.Uint(), b.Uint()
		if au < bu {
			return -1
		}
		if au > bu {
			return 1
		}
		return 0
	case aUnsigned:
		bi := b.Int()
		if bi < 0 {
			return 1
		}
		au, bu := a.Uint(), uint64(bi)
		if au < bu {
			return -1
		}
		if au > bu {
			return 1
		}
		return 0
	default:
		ai := a.Int()
		if ai < 0 {
			return -1
		}
		au, bu := uint64(ai), b.Uint()
		if au < bu {
			return -1
		}
		if au > bu {
			return 1
		}
		return 0
	}
}

// EqualValueTo checks whether two values are containing the same value or object (if comparable).
func (v *Value) EqualValueTo(other *Value) bool {
	// Handle numeric comparison: float vs int should compare by value (e.g., 8.0 == 8)
	// Also handles uint vs int comparison (see issue #64)
	if v.IsNumber() && other.IsNumber() {
		// If either is a float, compare as floats
		if v.IsFloat() || other.IsFloat() {
			return v.Float() == other.Float()
		}
		// Both are integers (includes uint vs int)
		return compareIntegers(v.getResolvedValue(), other.getResolvedValue()) == 0
	}
	if v.IsTime() && other.IsTime() {
		return v.Time().Equal(other.Time())
	}
	// Handle nil/undefined and typed nil values (see issue #341).
	vNil, oNil := v.IsNil(), other.IsNil()
	if vNil && oNil {
		return true
	}
	if vNil || oNil {
		return false
	}
	rv1 := v.getResolvedValue()
	rv2 := other.getResolvedValue()
	return rv1.CanInterface() && rv2.CanInterface() &&
		rv1.Comparable() && rv2.Comparable() &&
		rv1.Interface() == rv2.Interface()
}

// compareValuesLess defines a strict weak ordering for template sorting:
// numbers precede non-numbers, integers compare accurately, NaN precedes finite floats,
// and non-numbers compare lexicographically by string representation.
func compareValuesLess(vi, vj *Value) bool {
	ni, nj := vi.IsNumber(), vj.IsNumber()
	if ni != nj {
		return ni
	}
	if ni && nj {
		if vi.IsInteger() && vj.IsInteger() {
			return compareIntegers(vi.getResolvedValue(), vj.getResolvedValue()) < 0
		}
		fi, fj := vi.Float(), vj.Float()
		if math.IsNaN(fi) {
			return !math.IsNaN(fj)
		}
		if math.IsNaN(fj) {
			return false
		}
		return fi < fj
	}
	return vi.String() < vj.String()
}

// Less implements sort.Interface, and (when the underlying value is a slice) indicates whether the value at index i
// is less than the value at index j.
func (v *Value) Less(i, j int) bool {
	if !v.IsSliceOrArray() || i >= v.Len() || j >= v.Len() {
		return false
	}

	return v.Index(i).Compare(v.Index(j)) == -1
}

// Swap implements sort.Interface, and (when the underlying value is a slice) swaps the elements with indexes i and j.
func (v *Value) Swap(i, j int) {
	if !v.IsSliceOrArray() || i >= v.Len() || j >= v.Len() {
		return
	}

	rv := v.getResolvedValue()
	// rv.Index refers to the element itself, so keep a copy of element i.
	vi := reflect.New(rv.Type().Elem()).Elem()
	vi.Set(rv.Index(i))
	rv.Index(i).Set(rv.Index(j))
	rv.Index(j).Set(vi)
}

// CompareCaseFold is like Compare, but compares strings without regard to case.
func (v *Value) CompareCaseFold(other *Value) int {
	return v.compare(other, false)
}

// Compare returns -1, 0 or 1 when v is less than, equal to or greater than
// other. Numbers, times and bools compare by value, slices and maps by length,
// and other values by their string. A nil value is less than any other.
func (v *Value) Compare(other *Value) int {
	return v.compare(other, true)
}

func (v *Value) compare(other *Value, caseSensitive bool) int {
	if !v.val.IsValid() {
		return -1
	}
	if !other.val.IsValid() {
		return 1
	}

	switch {
	case v.IsInteger() && other.IsInteger():
		va := v.Int64()
		vb := other.Int64()
		if va < vb {
			return -1
		} else if va > vb {
			return 1
		} else {
			return 0
		}
	case v.IsFloat() && other.IsFloat():
		va := v.Float()
		vb := other.Float()
		if va < vb {
			return -1
		} else if va > vb {
			return 1
		} else {
			return 0
		}
	case v.IsTime() && other.IsTime():
		va := v.Time()
		vb := other.Time()
		if va.Before(vb) {
			return -1
		} else if va.After(vb) {
			return 1
		} else {
			return 0
		}
	case v.IsBool() && other.IsBool():
		va := v.Bool()
		vb := other.Bool()
		if va && !vb {
			return 1
		} else if vb && !va {
			return -1
		} else {
			return 0
		}
	case v.IsSliceOrArray() && other.IsSliceOrArray(), v.IsMap() && other.IsMap():
		va := v.getResolvedValue().Len()
		vb := other.getResolvedValue().Len()
		if va < vb {
			return -1
		} else if va > vb {
			return 1
		} else {
			return 0
		}
	default:
		if !v.val.Type().Comparable() {
			return -1
		}
		if !other.val.Type().Comparable() {
			return 1
		}
		if v.IsNil() && !other.IsNil() {
			return -1
		} else if other.IsNil() && !v.IsNil() {
			return 1
		}

		va := v.String()
		vb := other.String()

		if !caseSensitive {
			va = strings.ToLower(va)
			vb = strings.ToLower(vb)
		}

		if va < vb {
			return -1
		} else if va > vb {
			return 1
		} else {
			return 0
		}
	}
}

type sortedKeys []reflect.Value

func (sk sortedKeys) Len() int {
	return len(sk)
}

func (sk sortedKeys) Less(i, j int) bool {
	return compareValuesLess(&Value{val: sk[i]}, &Value{val: sk[j]})
}

func (sk sortedKeys) Swap(i, j int) {
	sk[i], sk[j] = sk[j], sk[i]
}

type valuesList []*Value

func (vl valuesList) Len() int {
	return len(vl)
}

func (vl valuesList) Less(i, j int) bool {
	return compareValuesLess(vl[i], vl[j])
}

func (vl valuesList) Swap(i, j int) {
	vl[i], vl[j] = vl[j], vl[i]
}

// writeEscapedHTML writes s to writer with HTML metacharacters escaped,
// matching htmlEscapeReplacer without intermediate string allocations.
func writeEscapedHTML(writer TemplateWriter, s string) error {
	last := 0
	for i := 0; i < len(s); i++ {
		var esc string
		switch s[i] {
		case '&':
			esc = "&amp;"
		case '>':
			esc = "&gt;"
		case '<':
			esc = "&lt;"
		case '"':
			esc = "&quot;"
		case '\'':
			esc = "&#39;"
		default:
			continue
		}
		if i > last {
			if _, err := writer.WriteString(s[last:i]); err != nil {
				return err
			}
		}
		if _, err := writer.WriteString(esc); err != nil {
			return err
		}
		last = i + 1
	}
	if last < len(s) {
		_, err := writer.WriteString(s[last:])
		return err
	}
	return nil
}

// escapesOutput reports whether output is escaped: autoescape is on and
// Options.AutoescapeFilter names a filter. An empty name turns escaping off.
func (ctx *ExecutionContext) escapesOutput() bool {
	return ctx.Autoescape && ctx.autoescapeFilter != ""
}

// escapesHTML reports whether output is escaped by the "escape" filter. Only
// then do the builtin filters in autoescapingFilters and unescapedFilters
// escape their input; another autoescape filter escapes the final value only.
func (ctx *ExecutionContext) escapesHTML() bool {
	return ctx.Autoescape && ctx.autoescapeFilter == "escape"
}

// autoescapeFunc returns the filter that escapes output while escapesOutput
// reports true, or nil if the builtin HTML escaping applies.
func (ctx *ExecutionContext) autoescapeFunc() (FilterFunction, error) {
	name := ctx.autoescapeFilter
	if name == "escape" {
		return ctx.template.set.getCustomEscape(), nil
	}
	fn, argsFn, ok := ctx.template.set.lookupFilter(name)
	if !ok {
		return nil, ctx.Error(fmt.Sprintf("Autoescape filter '%s' not found.", name), nil)
	}
	if argsFn != nil {
		return adaptFilterArgs(ctx.template.set, argsFn), nil
	}
	return fn, nil
}

// autoescapeValue returns v escaped by the autoescape filter when output is
// escaped and v is not marked safe. Otherwise it returns v.
func autoescapeValue(ctx *ExecutionContext, v *Value) (*Value, error) {
	if !ctx.escapesOutput() || v.isMarkedSafe() {
		return v, nil
	}
	escape, err := ctx.autoescapeFunc()
	if err != nil {
		return nil, err
	}
	if escape != nil {
		return escape(v, valueNil)
	}
	return AsSafeValue(htmlEscapeReplacer.Replace(v.String())), nil
}

// writeValue renders v directly to writer, applying the autoescape filter when
// output is escaped and v is not marked safe.
func writeValue(ctx *ExecutionContext, writer TemplateWriter, v Value) error {
	needsEscape := ctx.escapesOutput() && !v.isMarkedSafe()
	if needsEscape {
		customEscape, err := ctx.autoescapeFunc()
		if err != nil {
			return err
		}
		if customEscape != nil {
			vc := v
			escaped, err := customEscape(&vc, valueNil)
			if err != nil {
				return err
			}
			_, err = writer.WriteString(escaped.String())
			return err
		}
	}

	ut := v.unpackedValue()
	if !ut.IsValid() {
		return nil
	}
	if ut.Type().NumMethod() == 0 || !ut.Type().Implements(typeOfStringer) {
		rv := v.getResolvedValue()
		switch rv.Kind() {
		case reflect.String:
			s := rv.String()
			if s == "" {
				return nil
			}
			if needsEscape {
				return writeEscapedHTML(writer, s)
			}
			_, err := writer.WriteString(s)
			return err
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			b := strconv.AppendInt(ctx.numBuf[:0], rv.Int(), 10)
			_, err := writer.Write(b)
			return err
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			b := strconv.AppendUint(ctx.numBuf[:0], rv.Uint(), 10)
			_, err := writer.Write(b)
			return err
		case reflect.Bool:
			if rv.Bool() {
				_, err := writer.WriteString("True")
				return err
			}
			_, err := writer.WriteString("False")
			return err
		case reflect.Float32, reflect.Float64:
			b := strconv.AppendFloat(ctx.numBuf[:0], rv.Float(), 'f', 6, 64)
			_, err := writer.Write(b)
			return err
		default:
			// Nil pointers and unsupported types fall through to v.String().
		}
	}

	s := v.String()
	if s == "" {
		return nil
	}
	if needsEscape {
		return writeEscapedHTML(writer, s)
	}
	_, err := writer.WriteString(s)
	return err
}

func writeStringValue(ctx *ExecutionContext, writer TemplateWriter, s string, safe bool) error {
	needsEscape := ctx.escapesOutput() && !safe
	if needsEscape {
		customEscape, err := ctx.autoescapeFunc()
		if err != nil {
			return err
		}
		if customEscape != nil {
			escaped, err := customEscape(AsValue(s), valueNil)
			if err != nil {
				return err
			}
			_, err = writer.WriteString(escaped.String())
			return err
		}
	}
	if s == "" {
		return nil
	}
	if needsEscape {
		return writeEscapedHTML(writer, s)
	}
	_, err := writer.WriteString(s)
	return err
}

// TypeAssertResolved is like reflect.TypeAssert for the underlying value of v
// after interfaces, *Value wrappers and pointers are resolved. It does not
// allocate when T is a concrete type.
func TypeAssertResolved[T any](v *Value) (t T, ok bool) {
	return typeAssert[T](v.getResolvedValue())
}

// TypeAssert is like reflect.TypeAssert for the value that v holds. It does
// not allocate when T is a concrete type.
func TypeAssert[T any](v *Value) (t T, ok bool) {
	return typeAssert[T](v.val)
}

// typeAssert is reflect.TypeAssert, but returns false for an invalid value or
// a value read from an unexported field instead of a panic.
func typeAssert[T any](rv reflect.Value) (t T, ok bool) {
	if !rv.IsValid() || !rv.CanInterface() {
		return t, false
	}
	return reflect.TypeAssert[T](rv)
}
