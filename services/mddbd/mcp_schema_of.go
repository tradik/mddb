package main

import (
	"reflect"
	"strings"
)

// Schemas from Go types, for tools whose arguments or answers are a type with
// many plain fields.

// mcpSchemaOf is the schema of the JSON a type marshals to, without
// descriptions. It knows the kinds the imaging answers are made of.
func mcpSchemaOf(t reflect.Type) map[string]interface{} {
	switch t.Kind() {
	case reflect.Pointer:
		return mcpSchemaOf(t.Elem())
	case reflect.String:
		return outType("string")
	case reflect.Bool:
		return outType("boolean")
	case reflect.Int, reflect.Int64:
		return outType("integer")
	case reflect.Float64:
		return outType("number")
	case reflect.Slice, reflect.Array:
		return outArray(mcpSchemaOf(t.Elem()))
	case reflect.Map:
		if t.Elem().Kind() == reflect.Interface {
			return map[string]interface{}{"type": "object"}
		}
		return outMap(mcpSchemaOf(t.Elem()))
	}
	props := map[string]interface{}{}
	for name, field := range typesInJSON(t) {
		props[name] = mcpSchemaOf(field)
	}
	return outObject(props)
}

// typesInJSON are the types of the members a struct marshals to, by name.
// reflect.VisibleFields would lose a field that has the name of the embedded
// type it is in, which JSON keeps.
func typesInJSON(t reflect.Type) map[string]reflect.Type {
	out := map[string]reflect.Type{}
	for f := range t.Fields() {
		switch name, _, _ := strings.Cut(f.Tag.Get("json"), ","); {
		case name == "-":
		case name != "":
			out[name] = f.Type
		case f.Anonymous && f.Type.Kind() == reflect.Struct:
			for inner, field := range typesInJSON(f.Type) {
				if out[inner] == nil {
					out[inner] = field
				}
			}
		}
	}
	return out
}

// mcpOptions is the schema of the options of an analysis.
func mcpOptions(description string, options any) map[string]interface{} {
	schema := mcpSchemaOf(reflect.TypeOf(options))
	schema["description"] = description
	return schema
}
