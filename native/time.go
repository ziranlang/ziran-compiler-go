package main

import "go/types"

// The common fixed-width fields fit in the caller's formatting buffer.
// Keep the original append sequence for growth, signs and wider values.
func (f *fn) appendTimeDigits(sig *types.Signature) {
	p, r := sig.Params(), sig.Results()
	bytes := types.NewSlice(types.Typ[types.Byte])
	if sig.Recv() != nil || p.Len() != 3 || r.Len() != 1 ||
		!types.Identical(p.At(0).Type(), bytes) || !types.Identical(r.At(0).Type(), bytes) ||
		p.At(1).Type() != types.Typ[types.Int] || p.At(2).Type() != types.Typ[types.Int] {
		return
	}
	f.line("if (%s((p2 == 2 && (uint64_t)p1 < 100) || (p2 == 4 && (uint64_t)p1 < 10000)) && p2 <= p0.c - p0.n) {", f.unprofiled())
	f.line("uint8_t *out = p0.p + p0.n;")
	f.line("uint32_t value = (uint32_t)p1;")
	f.line("if (p2 == 4) {")
	f.line("out[0] = '0' + value / 1000;")
	f.line("out[1] = '0' + value / 100 %% 10;")
	f.line("out += 2;")
	f.line("}")
	f.line("out[0] = '0' + value / 10 %% 10;")
	f.line("out[1] = '0' + value %% 10;")
	f.line("p0.n += p2;")
	f.traceEnd()
	f.line("return p0;")
	f.line("}")
}
