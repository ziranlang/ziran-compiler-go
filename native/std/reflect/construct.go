package reflect

import (
	"internal/reflectlite"
	"strconv"
	"unicode"
)

func ArrayOf(length int, elem Type) Type {
	return reflectlite.ArrayOf(length, elem, "["+strconv.Itoa(length)+"]"+elem.String())
}

func StructOf(fields []StructField) Type {
	seen := map[string]bool{}
	home := ""
	name := []byte("struct {")
	for i, f := range fields {
		if f.Name == "" {
			panic("reflect.StructOf: field " + strconv.Itoa(i) + " has no name")
		}
		for j, r := range f.Name {
			if r != '_' && !unicode.IsLetter(r) && (j == 0 || !unicode.IsDigit(r)) {
				panic("reflect.StructOf: field " + strconv.Itoa(i) + " has invalid name")
			}
		}
		if f.Type == nil {
			panic("reflect.StructOf: field " + strconv.Itoa(i) + " has no type")
		}
		if f.PkgPath != "" {
			if f.Anonymous {
				panic(`reflect.StructOf: field "` + f.Name + `" is anonymous but has PkgPath set`)
			}
			if home != "" && home != f.PkgPath {
				panic("reflect.StructOf: fields with different PkgPath " + home + " and " + f.PkgPath)
			}
			home = f.PkgPath
		} else if c := f.Name[0]; c == '_' || c >= 'a' && c <= 'z' {
			panic(`reflect.StructOf: field "` + f.Name + `" is unexported but missing PkgPath`)
		}
		if seen[f.Name] && f.Name != "_" {
			panic("reflect.StructOf: duplicate field " + f.Name)
		}
		seen[f.Name] = true
		if i > 0 {
			name = append(name, ';')
		}
		if !f.Anonymous {
			name = append(name, ' ')
			name = append(name, f.Name...)
		} else if f.Type.Kind() == Pointer && (f.Type.Elem().Kind() == Pointer || f.Type.Elem().Kind() == Interface) {
			panic("reflect.StructOf: illegal embedded field type " + f.Type.String())
		}
		name = append(name, ' ')
		name = append(name, f.Type.String()...)
		if f.Tag != "" {
			name = append(name, ' ')
			name = strconv.AppendQuote(name, string(f.Tag))
		}
	}
	if len(fields) > 0 {
		name = append(name, ' ')
	}
	name = append(name, '}')
	return reflectlite.StructOf(fields, string(name))
}
