package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"
)

// Each instantiation of a function owns distinct definitions for its
// local types, even when their underlying types do not use a parameter.
type bindings struct {
	args   map[*types.TypeParam]types.Type
	locals map[*types.Named]*localType
}

type localDef struct {
	origin *types.Named
	id     int
}

type localType struct {
	id        int
	outer     string
	instances []localInstance
}

type localInstance struct {
	args []types.Type
	typ  *types.Named
}

// The Go compiler numbers non-alias local declarations in package source
// order. A local type used as a type argument retains this disambiguator.
func (g *gen) indexLocalTypes(item *pkg) {
	id := 0
	for _, file := range item.files {
		for _, decl := range file.Decls {
			var owner *types.Func
			if fn, ok := decl.(*ast.FuncDecl); ok {
				owner, _ = item.info.Defs[fn.Name].(*types.Func)
			}
			for node := range ast.Preorder(decl) {
				spec, ok := node.(*ast.TypeSpec)
				if !ok || spec.Assign.IsValid() {
					continue
				}
				obj, ok := item.info.Defs[spec.Name].(*types.TypeName)
				if !ok || obj.Parent() == item.types.Scope() {
					continue
				}
				if t, ok := obj.Type().(*types.Named); ok {
					id++
					g.localDefs[owner] = append(g.localDefs[owner], localDef{t, id})
				}
			}
		}
	}
}

func (g *gen) bind(made *instance) bindings {
	b := bindings{args: made.with}
	defs := g.localDefs[made.fn]
	if len(defs) == 0 {
		return b
	}
	var outer []string
	sig := made.fn.Signature()
	for _, ps := range []*types.TypeParamList{sig.RecvTypeParams(), sig.TypeParams()} {
		for i := range ps.Len() {
			outer = append(outer, typeSpelling(made.with[ps.At(i)], long, true))
		}
	}
	b.locals = map[*types.Named]*localType{}
	params := strings.Join(outer, ",")
	for _, def := range defs {
		b.locals[def.origin] = &localType{id: def.id, outer: params}
	}
	return b
}

func (l *localType) instantiate(t *types.Named, with bindings) *types.Named {
	args := make([]types.Type, t.TypeArgs().Len())
	for i := range args {
		args[i] = subst(t.TypeArgs().At(i), with)
	}
	for _, inst := range l.instances {
		same := len(inst.args) == len(args)
		for i, a := range args {
			same = same && types.Identical(a, inst.args[i])
		}
		if same {
			return inst.typ
		}
	}
	obj := t.Origin().Obj()
	name := obj.Name()
	params := l.outer
	if len(args) > 0 {
		if params != "" {
			params += ";"
		}
		var explicit []string
		for _, a := range args {
			explicit = append(explicit, typeSpelling(a, long, true))
		}
		params += strings.Join(explicit, ",")
	}
	if params != "" {
		name += "[" + params + "]"
	}
	name += fmt.Sprintf("·%d", l.id)
	concrete := types.NewNamed(types.NewTypeName(obj.Pos(), obj.Pkg(), name, nil), nil, nil)
	// Publish the identity before walking recursive fields.
	l.instances = append(l.instances, localInstance{args, concrete})
	concrete.SetUnderlying(subst(t.Underlying(), with))
	return concrete
}
