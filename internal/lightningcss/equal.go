// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"reflect"
	"slices"
)

// lightningcss compares values with Rust's derived PartialEq: field by field,
// whatever they print as. So 1s and 1000ms are not equal, center and 50% are
// not, and a number that is NaN (a missing colour component) is not even equal
// to itself. Only angles have an equality of their own: 180deg is .5turn.
//
// reflect.DeepEqual is close, but it takes two pointers to the same value as
// equal without looking for a NaN, and an empty list and no list as unequal.

// valuesEqual compares two values; nil is no value.
func valuesEqual(a, b Value) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a, ok := a.(kwVal); ok {
		b, ok := b.(kwVal)
		return ok && a == b
	}
	return fieldsEqual(reflect.ValueOf(a), reflect.ValueOf(b))
}

// propertiesEqual compares two lists of declarations.
func propertiesEqual(a, b []Property) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !propertyEqual(&a[i], &b[i]) {
			return false
		}
	}
	return true
}

func propertyEqual(a, b *Property) bool {
	return a.ID.Equal(b.ID) && a.Unparsed == b.Unparsed && valuesEqual(a.Value, b.Value) && tokensEqual(a.Tokens, b.Tokens)
}

func tokensEqual(a, b TokenList) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].equal(&b[i]) {
			return false
		}
	}
	return true
}

// equal does without reflection, because most of what two rules are compared
// by is tokens. The parts that differ most often come first.
func (v *TokenOrValue) equal(o *TokenOrValue) bool {
	if v.Kind != o.Kind {
		return false
	}
	if v.Kind == tovAngle {
		return toDegrees(Num{V: v.Num, Unit: v.Unit}) == toDegrees(Num{V: o.Num, Unit: o.Unit})
	}
	return v.Name == o.Name && v.Num == o.Num && v.Unit == o.Unit && v.Tok == o.Tok &&
		v.C == o.C && slices.Equal(v.Indices, o.Indices) &&
		(v.Kind != tovColor || v.Color.equal(*o.Color)) &&
		argsEqual(v.Args, o.Args) && argsEqual(v.Dark, o.Dark)
}

func argsEqual(a, b *TokenList) bool {
	if a == nil || b == nil {
		return a == b
	}
	return tokensEqual(*a, *b)
}

var (
	angleType = reflect.TypeFor[angleVal]()
	numType   = reflect.TypeFor[Num]()
	tokenType = reflect.TypeFor[TokenOrValue]()
)

// degrees is the size of the angle that a struct holds, if it holds one.
func degrees(v reflect.Value) (deg float32, ok bool) {
	num, unit := "V", v.FieldByName("Unit").String()
	switch v.Type() {
	case tokenType:
		num, ok = "Num", tovKind(v.FieldByName("Kind").Uint()) == tovAngle
	case numType:
		ok = numKind(v.FieldByName("Kind").Uint()) == nDim && isAngleUnit(unit)
	default:
		ok = true
	}
	if !ok {
		return 0, false
	}
	return toDegrees(Num{V: float32(v.FieldByName(num).Float()), Unit: unit}), true
}

func fieldsEqual(a, b reflect.Value) bool {
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Interface, reflect.Pointer:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() && b.IsNil()
		}
		return fieldsEqual(a.Elem(), b.Elem())
	case reflect.Slice, reflect.Array:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !fieldsEqual(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Struct:
		if t := a.Type(); t == angleType || t == numType || t == tokenType {
			if x, ok := degrees(a); ok {
				y, ok := degrees(b)
				return ok && x == y
			}
		}
		for i := range a.NumField() {
			if !fieldsEqual(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	}
	return a.Equal(b)
}
