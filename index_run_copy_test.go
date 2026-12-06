package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Keep the old serialization path as a compatibility oracle and benchmark.
func jsonRunCopy(d indexRunDocument) indexRunDocument {
	raw, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	var out indexRunDocument
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}

// Populate every nested reference, including legacy inline options. A newly
// added pointer or slice should exercise the isolation check automatically.
func populateRunCopyFixture(v reflect.Value) {
	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			populateRunCopyFixture(v.Field(i))
		}
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		populateRunCopyFixture(v.Elem())
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		for i := 0; i < v.Len(); i++ {
			populateRunCopyFixture(v.Index(i))
		}
	case reflect.String:
		v.SetString("saved-field")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int64:
		v.SetInt(42)
	case reflect.Uint64:
		v.SetUint(1<<54 + 1)
	default:
		panic("extend run fixture for " + v.Type().String())
	}
}

func TestIndexRunCopyIsolation(t *testing.T) {
	var full indexRunDocument
	populateRunCopyFixture(reflect.ValueOf(&full).Elem())
	empty := indexRunDocument{Run: &indexRunRecord{Consumers: []indexRunProgress{{Dependencies: []indexRunDependency{}, MissingRanges: []heightInterval{}}}, SourceFactErrors: []indexRunSourceFactError{}}}
	empty.Prepared.Consumers = []indexRunSelection{}
	for _, original := range []indexRunDocument{{}, empty, full} {
		copied := cloneIndexRunDocument(original)
		if !reflect.DeepEqual(copied, jsonRunCopy(original)) {
			t.Fatal("copy differs from persisted representation")
		}
		var check func(reflect.Value, reflect.Value)
		check = func(a, b reflect.Value) {
			switch a.Kind() {
			case reflect.Struct:
				for i := 0; i < a.NumField(); i++ {
					check(a.Field(i), b.Field(i))
				}
			case reflect.Pointer:
				if a.IsNil() {
					return
				}
				if a.Pointer() == b.Pointer() {
					t.Fatalf("shared pointer %s", a.Type())
				}
				check(a.Elem(), b.Elem())
			case reflect.Slice:
				if a.Len() > 0 && a.Pointer() == b.Pointer() {
					t.Fatalf("shared slice %s", a.Type())
				}
				for i := 0; i < a.Len(); i++ {
					check(a.Index(i), b.Index(i))
				}
			}
		}
		check(reflect.ValueOf(original), reflect.ValueOf(copied))
	}
}

var runCopySink indexRunDocument

func BenchmarkIndexRunCopy(b *testing.B) {
	var full indexRunDocument
	populateRunCopyFixture(reflect.ValueOf(&full).Elem())
	for _, fixture := range []struct {
		name string
		doc  indexRunDocument
	}{{"idle", indexRunDocument{Schema: 1, Prepared: indexRunRequest{Consumers: []indexRunSelection{}}}}, {"populated", full}} {
		b.Run(fixture.name, func(b *testing.B) {
			for _, method := range []struct {
				name string
				copy func(indexRunDocument) indexRunDocument
			}{{"json", jsonRunCopy}, {"current", cloneIndexRunDocument}} {
				b.Run(method.name, func(b *testing.B) {
					b.ReportAllocs()
					for i := 0; i < b.N; i++ {
						runCopySink = method.copy(fixture.doc)
					}
				})
			}
		})
	}
}
