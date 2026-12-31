package main

import (
	"go/token"
	"go/types"
	"testing"
)

func TestMultiResultLiveness(t *testing.T) {
	word := types.Typ[types.Uint64]
	pair := func(a, b types.Type) *types.Tuple {
		return types.NewTuple(types.NewVar(token.NoPos, nil, "", a), types.NewVar(token.NoPos, nil, "", b))
	}
	f := &fn{temps: []heldTemp{}}
	f.temporary("words", pair(word, word))
	f.temporary("array", pair(types.NewArray(word, 2), word))
	f.temporary("text", pair(types.Typ[types.String], word))
	f.temporary("pointer", pair(word, types.NewPointer(word)))
	if len(f.temps) != 2 || f.temps[0].name != "text" || f.temps[1].name != "pointer" {
		t.Fatalf("unexpected live result slots %v", f.temps)
	}
}

func TestWordRecord(t *testing.T) {
	field := func(name string, typ types.Type) *types.Var {
		return types.NewField(token.NoPos, nil, name, typ, false)
	}
	word := field("n", types.Typ[types.Int64])
	ptr := field("p", types.NewPointer(types.Typ[types.Byte]))
	text := field("s", types.Typ[types.String])
	flag := field("ok", types.Typ[types.Bool])
	for _, tc := range []struct {
		typ  types.Type
		want bool
	}{
		{types.NewStruct([]*types.Var{word, ptr, text}, nil), true},
		{types.NewTuple(text, word, ptr), true},
		{types.NewStruct([]*types.Var{flag, ptr}, nil), false},
		{types.NewTuple(ptr, flag), false},
		{types.NewTuple(word, ptr, text, ptr, text), false},
		{types.NewTuple(ptr, field("nested", types.NewStruct([]*types.Var{flag, ptr}, nil))), false},
		{types.Typ[types.UnsafePointer], false},
	} {
		if got := wordRecord(tc.typ); got != tc.want {
			t.Errorf("wordRecord(%v) = %v, want %v", tc.typ, got, tc.want)
		}
	}
}

func TestByteResult(t *testing.T) {
	f := &fn{temps: []heldTemp{}}
	word := types.Typ[types.Uint64]
	flag := types.Typ[types.Bool]
	ptr := types.NewPointer(word)
	pair := func(a, b types.Type) *types.Tuple {
		return types.NewTuple(types.NewVar(token.NoPos, nil, "", a), types.NewVar(token.NoPos, nil, "", b))
	}
	record := func(a, b types.Type) *types.Struct {
		return types.NewStruct([]*types.Var{
			types.NewField(token.NoPos, nil, "a", a, false),
			types.NewField(token.NoPos, nil, "b", b, false),
		}, nil)
	}
	if !f.byteResult(record(ptr, flag)) || !f.byteResult(record(flag, ptr)) {
		t.Fatal("padded struct result needs a complete byte clear")
	}
	for _, typ := range []types.Type{record(ptr, word), record(flag, word), record(ptr, types.NewArray(word, copyLimit))} {
		if f.byteResult(typ) {
			t.Errorf("unexpected byte overlay for %v", typ)
		}
	}
	if !f.byteResult(pair(ptr, flag)) || !f.byteResult(pair(flag, ptr)) {
		t.Fatal("padded pointer result needs a complete byte clear")
	}
	for _, typ := range []types.Type{ptr, pair(ptr, word), pair(flag, word), pair(ptr, types.NewArray(word, copyLimit))} {
		if f.byteResult(typ) {
			t.Errorf("unexpected byte overlay for %v", typ)
		}
	}
	f.temps = nil
	if f.byteResult(pair(ptr, flag)) || f.byteResult(record(ptr, flag)) {
		t.Fatal("no clear needed outside a tracked expression")
	}
}

func TestResultOwnership(t *testing.T) {
	typ := types.NewStruct([]*types.Var{
		types.NewField(token.NoPos, nil, "s", types.Typ[types.String], false),
		types.NewField(token.NoPos, nil, "ok", types.Typ[types.Bool], false),
	}, nil)
	v := types.NewVar(token.NoPos, nil, "v", typ)
	f := &fn{names: map[types.Object]string{}, boxed: map[types.Object]bool{v: true}}
	f.temps = []heldTemp{{name: "previous"}, {name: "t_1", typ: typ, bytes: true}}
	if f.takeResult(v, typ, "t_1.v") {
		t.Fatal("boxed variable reused its initializer")
	}
	delete(f.boxed, v)
	if f.takeResult(v, typ, "t_1.v.s") || f.takeResult(v, typ, "t_2.v") || f.takeResult(v, types.Typ[types.String], "t_1.v") {
		t.Fatal("reused part of a result or unrelated storage")
	}
	f.local(v, "t_1.v")
	if f.localSlot(v) != "t_1.v" || f.byteLocals[v] != "t_1" || len(f.temps) != 1 || f.temps[0].name != "previous" || len(f.out) != 0 {
		t.Fatal("expected only the result slot to move to the local")
	}
}

func TestHeaderOwnership(t *testing.T) {
	for _, typ := range []types.Type{types.Typ[types.String], types.NewSlice(types.Typ[types.Byte]), types.NewPointer(types.Typ[types.Int])} {
		v := types.NewVar(token.NoPos, nil, "x", typ)
		f := &fn{names: map[types.Object]string{}, temps: []heldTemp{}}
		f.temporary("t_1", typ)
		if f.takeResult(v, typ, "t_1") {
			t.Fatal("ordinary temporary became mutable")
		}
		f.temporary("v_x_2", typ)
		f.local(v, "v_x_2")
		if len(f.out) != 0 || len(f.temps) != 1 || f.localSlot(v) != "v_x_2" || fixed(f.localSlot(v)) {
			t.Fatalf("expected a mutable local owning the %v result", typ)
		}
	}
}
