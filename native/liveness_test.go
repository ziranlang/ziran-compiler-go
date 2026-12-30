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
