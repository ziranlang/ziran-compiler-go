package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"testing"
)

func TestArrayIndexRange(t *testing.T) {
	idx, mask := ast.NewIdent("index"), ast.NewIdent("mask")
	masked := &ast.BinaryExpr{X: idx, Op: token.AND, Y: mask}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	f := &fn{info: info}
	for _, tc := range []struct {
		kind types.BasicKind
		size int64
	}{{types.Uint8, 256}, {types.Uint16, 65536}, {types.Uint32, 1 << 32}} {
		info.Types[idx] = types.TypeAndValue{Type: types.Typ[tc.kind]}
		if !f.fitsRange(idx, tc.size) || f.fitsRange(idx, tc.size-1) {
			t.Errorf("wrong array bound for %v", types.Typ[tc.kind])
		}
	}
	for _, kind := range []types.BasicKind{types.Int8, types.Int, types.Uint64} {
		info.Types[idx] = types.TypeAndValue{Type: types.Typ[kind]}
		if f.fitsRange(idx, 256) {
			t.Errorf("unchecked %v index", types.Typ[kind])
		}
	}
	info.Types[idx] = types.TypeAndValue{Type: types.Typ[types.Int]}
	info.Types[masked] = info.Types[idx]
	for _, m := range []int64{-1, 0, 15, 16} {
		info.Types[mask] = types.TypeAndValue{Type: types.Typ[types.Int], Value: constant.MakeInt64(m)}
		if f.fitsRange(masked, 16) != (m >= 0 && m < 16) {
			t.Errorf("wrong array bound for mask %d", m)
		}
	}
}
