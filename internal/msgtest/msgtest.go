// Package msgtest checks message objects in tests. The compiler catches a misspelled field
// but not one that was left empty.
package msgtest

import (
	"fmt"
	"reflect"
	"testing"
)

// Complete fails t for every empty string, function or map in the struct v, at any depth.
func Complete(t *testing.T, v any) {
	t.Helper()
	for _, path := range empty(reflect.ValueOf(v), reflect.TypeOf(v).Name()) {
		t.Errorf("%s has no text", path)
	}
}

// Covers fails t for every key that m has no text for.
func Covers[K comparable, V any](t *testing.T, name string, m map[K]V, keys ...K) {
	t.Helper()
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			t.Errorf("%s has no text for %v", name, k)
		}
	}
}

func empty(v reflect.Value, path string) []string {
	var out []string
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			out = append(out, empty(v.Field(i), path+"."+v.Type().Field(i).Name)...)
		}
		return out
	case reflect.Map:
		for it := v.MapRange(); it.Next(); {
			out = append(out, empty(it.Value(), fmt.Sprintf("%s[%v]", path, it.Key()))...)
		}
		if v.Len() > 0 {
			return out
		}
	default:
		if !v.IsZero() {
			return nil
		}
	}
	return []string{path}
}
