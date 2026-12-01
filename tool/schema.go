// Package tool implements the tool system. It depends only on core + stdlib.
package tool

import (
	"encoding/json"
	"reflect"
	"strings"
)

func reflectTypeOf[T any]() reflect.Type { return reflect.TypeOf((*T)(nil)).Elem() }

type schema map[string]any

func buildSchema(t reflect.Type) (json.RawMessage, error) {
	s, err := schemaFor(t)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func schemaFor(t reflect.Type) (schema, error) {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return nil, errUnsupported("nil type")
	}
	switch t.Kind() {
	case reflect.String:
		return schema{"type": "string"}, nil
	case reflect.Bool:
		return schema{"type": "boolean"}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return schema{"type": "integer"}, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return schema{"type": "integer"}, nil
	case reflect.Float32, reflect.Float64:
		return schema{"type": "number"}, nil
	case reflect.Slice, reflect.Array:
		elem, err := schemaFor(t.Elem())
		if err != nil {
			return nil, err
		}
		return schema{"type": "array", "items": elem}, nil
	case reflect.Struct:
		return structSchema(t)
	default:
		return nil, errUnsupported(t.Kind().String())
	}
}

func structSchema(t reflect.Type) (schema, error) {
	props := map[string]any{}
	var required []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue // unexported
		}
		name := f.Name
		omitempty := false
		optional := false
		forceRequired := false
		if tag := f.Tag.Get("json"); tag != "" {
			parts := strings.Split(tag, ",")
			if parts[0] == "-" {
				continue
			}
			if parts[0] != "" {
				name = parts[0]
			}
			for _, p := range parts[1:] {
				if p == "omitempty" {
					omitempty = true
				}
			}
		}
		fs, err := schemaFor(f.Type)
		if err != nil {
			return nil, err
		}
		if jst := f.Tag.Get("jsonschema"); jst != "" {
			for _, opt := range strings.Split(jst, ";") {
				opt = strings.TrimSpace(opt)
				switch {
				case opt == "optional":
					optional = true
				case opt == "required":
					optional = false
					forceRequired = true
				case strings.HasPrefix(opt, "description="):
					fs["description"] = strings.TrimPrefix(opt, "description=")
				}
			}
		}
		props[name] = fs
		k := f.Type.Kind()
		isPointer := k == reflect.Pointer
		isSlice := k == reflect.Slice || k == reflect.Array
		if forceRequired {
			required = append(required, name)
		} else if !optional && !isPointer && !isSlice && !omitempty {
			required = append(required, name)
		}
	}
	s := schema{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s, nil
}

type errUnsupported string

func (e errUnsupported) Error() string { return "tool: unsupported type: " + string(e) }
