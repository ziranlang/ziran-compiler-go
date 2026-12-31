package main

import (
	"go/ast"
	"go/constant"
	"go/parser"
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

func TestLoopIndexProof(t *testing.T) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "scan.go", `package p
func scan(s string, b []byte) {
	var i int64
	for i < int64(len(s)) { if s[i] == 0 { i++; continue }; _ = s[i]; i++ }
	for j := 0; j < len(b); j++ { b[j] = b[j]; _ = s[j] }
	for h := 0; h < len(s); h++ {
		_, _, _, _ = s[:h], s[h+1:], s[h:h+1], s[:h+1]
		_, _, _, _ = s[h+1:h], s[:h+2], b[h:], b[:h:h+1]
	}
	for k := 0; k < len(s); k++ { k++; _ = s[k] }
	for m := 0; m < len(s); m++ { _, p := 0, &m; *p = 4; _ = s[m] }
	for n := -1; n < len(s); n++ { _ = s[n] }
	for q := 0; q < len(s); q++ { if q == 0 { q++; continue }; _ = s[q] }
}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := new(types.Config).Check("p", files, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	body := file.Decls[0].(*ast.FuncDecl).Body
	f := &fn{info: info, mutable: map[*types.Var]bool{}}
	f.loopBounds(body, body)
	var count, slices int
	ast.Inspect(body, func(node ast.Node) bool {
		if x, ok := node.(*ast.SliceExpr); ok {
			if f.loopSafe[x] != (slices < 4) {
				t.Errorf("unexpected proof for %s at %v", types.ExprString(x), files.Position(x.Pos()))
			}
			slices++
		}
		if x, ok := node.(*ast.IndexExpr); ok {
			want := count < 4
			if f.safeIndex(x) != want {
				t.Errorf("unexpected proof for %s at %v", types.ExprString(x), files.Position(x.Pos()))
			}
			count++
		}
		return true
	})
	if slices != 8 {
		t.Fatalf("checked %d slices", slices)
	}
	if count != 9 {
		t.Fatalf("checked %d sites", count)
	}
}

func TestSliceBoundEffects(t *testing.T) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "bounds.go", `package p
func bounds(s string, b []byte, next func() string, c chan int) {
 _ = s[:int64(len(s))-2]
 _ = b[:len(b):cap(b)]
 _ = s[:int64(len(next()))]
 _ = b[:int(<-c)]
 len := func(string) int { return 1 }
 _ = s[:len(s)]
}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := new(types.Config).Check("p", files, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	var checked int
	ast.Inspect(file, func(n ast.Node) bool {
		if x, ok := n.(*ast.SliceExpr); ok {
			for _, bound := range []ast.Expr{x.High, x.Max} {
				if bound == nil {
					continue
				}
				if runsWithInfo(bound, info) != (checked >= 3) {
					t.Errorf("wrong effects for %s at %v", types.ExprString(bound), files.Position(bound.Pos()))
				}
				checked++
			}
		}
		return true
	})
	if checked != 6 {
		t.Fatalf("checked %d bounds", checked)
	}
}

func TestLengthGuardProof(t *testing.T) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "guard.go", `package p
func scan(s string, b []byte, flag bool) {
 if len(s) < 2 || flag {return}
 _, _, _, _ = s[0], s[1], s[2], b[0]
 if len(b) != 1 {return}
 _, _ = b[0], b[1]
 if len(s) < 3 && flag {return}
 _ = s[2]
 if len(s) < 4 {return}
 _ = func() byte {return s[3]}
 len := func(string) int {return 4}
 if len(s) < 4 {return}
 _ = s[3]
}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := new(types.Config).Check("p", files, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	body := file.Decls[0].(*ast.FuncDecl).Body
	f := &fn{info: info, mutable: map[*types.Var]bool{}}
	f.loopBounds(body, body)
	var reads []*ast.IndexExpr
	ast.Inspect(body, func(n ast.Node) bool {
		if x, ok := n.(*ast.IndexExpr); ok {
			reads = append(reads, x)
		}
		return true
	})
	if len(reads) != 9 {
		t.Fatalf("got %d reads", len(reads))
	}
	for i, x := range reads {
		if f.safeIndex(x) != (i == 0 || i == 1 || i == 4) {
			t.Errorf("wrong proof at %v", files.Position(x.Pos()))
		}
	}
	f.again = true
	if f.safeIndex(reads[0]) {
		t.Fatal("goto may bypass guard")
	}
	f.again = false
	f.loopSafe = nil
	f.mutable[info.Uses[reads[0].X.(*ast.Ident)].(*types.Var)] = true
	f.loopBounds(body, body)
	if f.safeIndex(reads[0]) {
		t.Fatal("mutable header")
	}
}

func TestSeparateIndexGuards(t *testing.T) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "guard.go", `package p
func read(s,other string,i,j int32){
 if i<0{return}; if i>=int32(int64(len(s))){j=0;return}; _,_,_,_=s[i],s[j],other[i],s[i+1]
 if j<0{return}; if i>=int32(len(s)){return}; _=s[i]
 if i<0{return}; if i>=int32(uint16(int8(len(s)))){return}; _=s[i]
 if i<0{return}; if i>=int32(float32(len(s))){return}; _=s[i]
 if i<0{return}; if i>=int32(len(s)){j=0}; _=s[i]
 if i<0{return}; if i>=int32(len(s)){return}; _=func()byte{return s[i]}
 len:=func(string)int32{return 100};if i<0{return};if i>=len(s){return};_=s[i]
}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := new(types.Config).Check("p", files, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	body := file.Decls[0].(*ast.FuncDecl).Body
	f := &fn{info: info, mutable: map[*types.Var]bool{}}
	f.loopBounds(body, body)
	var reads []*ast.IndexExpr
	ast.Inspect(body, func(n ast.Node) bool {
		if x, ok := n.(*ast.IndexExpr); ok {
			reads = append(reads, x)
		}
		return true
	})
	if len(reads) != 10 {
		t.Fatal(len(reads))
	}
	for i, x := range reads {
		if f.safeIndex(x) != (i == 0) {
			t.Errorf("wrong proof at %v", files.Position(x.Pos()))
		}
	}
	for _, v := range []ast.Expr{reads[0].X, reads[0].Index} {
		f.loopSafe = nil
		f.mutable = map[*types.Var]bool{info.Uses[v.(*ast.Ident)].(*types.Var): true}
		f.loopBounds(body, body)
		if f.safeIndex(reads[0]) {
			t.Error("mutable operand")
		}
	}
}
