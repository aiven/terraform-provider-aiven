package protocore

import (
	"fmt"
	"reflect"
)

// Equal compares an API value with a configured one as text, dereferencing pointers:
// an enum matches its string, and 7 matches "7". nil, or a nil pointer, matches only nil.
func Equal(a, b any) bool {
	a, b = deref(a), deref(b)
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

// deref returns what a points to, nil for a nil pointer, or a itself.
func deref(a any) any {
	v := reflect.ValueOf(a)
	if v.Kind() != reflect.Pointer {
		return a
	}
	if v.IsNil() {
		return nil
	}
	return v.Elem().Interface()
}
