package main

import (
	"go/constant"
	"go/types"
)

// Go represents UTC with a nil location, independently of the exported
// time.UTC variable. Resolve the field from the toolchain's Time type.
func (f *fn) utcLocation(pkg *types.Package, t types.Type, value string) string {
	timeType, location := pkg.Scope().Lookup("Time"), pkg.Scope().Lookup("Location")
	if timeType == nil || location == nil || !types.Identical(t, timeType.Type()) {
		return ""
	}
	loc, path, _ := types.LookupFieldOrMethod(t, false, pkg, "loc")
	if loc == nil || len(path) != 1 || !types.Identical(loc.Type(), types.NewPointer(location.Type())) {
		return ""
	}
	field, _ := f.field(value, t, path)
	return field
}

// A wall-only Time already stores seconds separately. Leave unpacking a
// monotonic reading to the toolchain's setLoc and stripMono methods.
func (f *fn) timeUTC(obj *types.Func) {
	sig := obj.Signature()
	if sig.Recv() == nil || sig.Params().Len() != 0 || sig.Results().Len() != 1 || !types.Identical(sig.Recv().Type(), sig.Results().At(0).Type()) {
		return
	}
	t := sig.Recv().Type()
	loc := f.utcLocation(obj.Pkg(), t, "p_recv")
	flag, ok := obj.Pkg().Scope().Lookup("hasMonotonic").(*types.Const)
	wall, path, _ := types.LookupFieldOrMethod(t, false, obj.Pkg(), "wall")
	if loc == "" || !ok || wall == nil || len(path) != 1 || wall.Type() != types.Typ[types.Uint64] {
		return
	}
	mask, exact := constant.Uint64Val(flag.Val())
	if !exact || mask == 0 {
		return
	}
	bits, _ := f.field("p_recv", t, path)
	f.line("if (%s!(%s & %dull)) {", f.unprofiled(), bits, mask)
	f.line("%s = 0;", loc)
	f.traceEnd()
	f.line("return p_recv;")
	f.line("}")
}

// UTC dates with normalized clock fields need neither the five norm calls
// nor a zone transition lookup. Keep the calendar arithmetic and Time
// construction in the toolchain, including its special UTC representation.
func (f *fn) utcDate(obj *types.Func) {
	sig, scope := obj.Signature(), obj.Pkg().Scope()
	utc, u := scope.Lookup("utcLoc").(*types.Var)
	days, d := scope.Lookup("dateToAbsDays").(*types.Func)
	unix, x := scope.Lookup("unixTime").(*types.Func)
	epoch, e := scope.Lookup("absoluteToUnix").(*types.Const)
	if !u || !d || !x || !e || sig.Recv() != nil || sig.Params().Len() != 8 || sig.Results().Len() != 1 ||
		!types.Identical(sig.Params().At(7).Type(), types.NewPointer(utc.Type())) ||
		days.Signature().Params().Len() != 3 || unix.Signature().Params().Len() != 2 {
		return
	}
	offset, exact := constant.Int64Val(epoch.Val())
	if !exact || offset%86400 != 0 {
		return
	}
	zone, path, _ := types.LookupFieldOrMethod(utc.Type(), false, obj.Pkg(), "zone")
	loc := f.utcLocation(obj.Pkg(), sig.Results().At(0).Type(), "instant")
	if loc == "" || zone == nil || len(path) != 1 {
		return
	}
	if _, ok := under(zone.Type()).(*types.Slice); !ok {
		return
	}
	// UTC is exported and can be reassigned. Even the original location
	// can be overwritten through a pointer, so check its zone table too.
	name := f.g.global(utc)
	zones, _ := f.field(name, utc.Type(), path)
	f.line("if (%sp7 == &%s && !%s.n && (uint64_t)p0 < 10000 && p1 >= 1 && p1 <= 12 && p2 >= 1 && p2 <= 31 &&", f.unprofiled(), name, zones)
	f.line("(uint64_t)p3 < 24 && (uint64_t)p4 < 60 && (uint64_t)p5 < 60 && (uint64_t)p6 < 1000000000) {")
	// Subtract the Unix epoch in days first. Absolute seconds can exceed
	// INT64_MAX even when Unix seconds fit comfortably in an int64.
	f.line("int64_t days = (int64_t)%s(p0, p1, p2) + (%dll);", f.g.function(days, nil), offset/86400)
	f.line("int64_t sec = days * 86400 + p3 * 3600 + p4 * 60 + p5;")
	f.line("%s instant = %s(sec, (int32_t)p6);", f.g.result(sig), f.g.function(unix, nil))
	// unixTime constructs a wall-only instant, so no monotonic data needs stripping.
	f.line("%s = 0;", loc)
	f.traceEnd()
	f.line("return instant;")
	f.line("}")
}

// Time.Format's short-layout buffer only escapes to AppendFormat, which
// writes into it or grows the slice. Keep it in the caller's frame and
// copy just the resulting bytes into the immutable string before returning.
func (f *fn) formatTime(obj *types.Func) {
	sig := obj.Signature()
	if sig.Recv() == nil || !types.Identical(sig.Recv().Type(), obj.Pkg().Scope().Lookup("Time").Type()) ||
		sig.Params().Len() != 1 || sig.Params().At(0).Type() != types.Typ[types.String] ||
		sig.Results().Len() != 1 || sig.Results().At(0).Type() != types.Typ[types.String] {
		return
	}
	method, _, _ := types.LookupFieldOrMethod(sig.Recv().Type(), false, obj.Pkg(), "AppendFormat")
	appendFormat, ok := method.(*types.Func)
	if !ok {
		return
	}
	params := appendFormat.Signature().Params()
	if params.Len() != 2 || !types.Identical(params.At(0).Type(), types.NewSlice(types.Typ[types.Byte])) || params.At(1).Type() != types.Typ[types.String] {
		return
	}
	buf := f.g.c(params.At(0).Type())
	f.line("if (%sp0.n < 54) {", f.unprofiled())
	f.line("uint8_t storage[64] = {0};")
	f.line("%s formatted = %s(p_recv, (%s){storage, 0, 64}, p0);", buf, f.g.function(appendFormat, nil), buf)
	f.line("GoString text = go_text_of_bytes((GoBytes){formatted.p, formatted.n, formatted.c});")
	f.traceEnd()
	f.line("return text;")
	f.line("}")
}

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
	f.line("if (%s((p2 == 2 && (uint64_t)p1 < 100) || (p2 == 4 && (uint64_t)p1 < 10000) || (p2 == 9 && (uint64_t)p1 < 1000000000)) && p2 <= p0.c - p0.n) {", f.unprofiled())
	f.line("uint8_t *out = p0.p + p0.n;")
	f.line("uint32_t value = (uint32_t)p1;")
	// Fractional seconds always start with nine digits, even when the
	// layout subsequently truncates or trims the result.
	f.line("if (p2 == 9 && !value) {")
	f.line("memset(out, '0', 9);")
	f.line("} else {")
	f.line("if (p2 == 9) {")
	for i := 8; i >= 4; i-- {
		f.line("out[%d] = '0' + value %% 10;", i)
		f.line("value /= 10;")
	}
	f.line("}")
	f.line("if (p2 >= 4) {")
	f.line("out[0] = '0' + value / 1000;")
	f.line("out[1] = '0' + value / 100 %% 10;")
	f.line("out += 2;")
	f.line("}")
	f.line("out[0] = '0' + value / 10 %% 10;")
	f.line("out[1] = '0' + value %% 10;")
	f.line("}")
	f.line("p0.n += p2;")
	f.traceEnd()
	f.line("return p0;")
	f.line("}")
}

// Recognize numeric layout fields at the start or after one separator.
// Read the toolchain's field codes so parsing and formatting agree. The
// original scanner handles zone signs, fraction separators and all other text.
func (f *fn) timeChunk(obj *types.Func) {
	sig := obj.Signature()
	p, r := sig.Params(), sig.Results()
	if sig.Recv() != nil || p.Len() != 1 || r.Len() != 3 || p.At(0).Type() != types.Typ[types.String] ||
		r.At(0).Type() != types.Typ[types.String] || r.At(1).Type() != types.Typ[types.Int] || r.At(2).Type() != types.Typ[types.String] {
		return
	}
	scope := obj.Pkg().Scope()
	codes, ok := scope.Lookup("std0x").(*types.Var)
	hour, h := scope.Lookup("stdHour").(*types.Const)
	year, y := scope.Lookup("stdLongYear").(*types.Const)
	if !ok || !h || !y || !types.Identical(codes.Type(), types.NewArray(types.Typ[types.Int], 6)) {
		return
	}
	f.line("if (%sp0.n >= 2) {", f.unprofiled())
	f.line("uint8_t first = p0.p[0];")
	f.line("int64_t start = first == '-' || first == ':' || first == ' ' || first == '/' || first == 'T';")
	f.line("const uint8_t *field = p0.p + start;")
	f.line("int64_t code = 0, end = start + 2;")
	f.line("if (end <= p0.n) {")
	f.line("if (field[0] == '0' && field[1] >= '1' && field[1] <= '6') {")
	f.line("code = %s.v[field[1] - '1'];", f.g.global(codes))
	f.line("} else if (field[0] == '1' && field[1] == '5') {")
	f.line("code = %s;", hour.Val().ExactString())
	f.line("} else if (field[0] == '2' && end + 2 <= p0.n && field[1] == '0' && field[2] == '0' && field[3] == '6') {")
	f.line("code = %s; end += 2;", year.Val().ExactString())
	f.line("}")
	f.line("}")
	f.line("if (code) {")
	f.traceEnd()
	f.line("return (%s){(GoString){p0.p, start}, code, (GoString){end == p0.n ? p0.p : p0.p + end, p0.n - end}};", f.g.result(sig))
	f.line("}")
	f.line("}")
}

// With two decimal digits available, getnum consumes both regardless of
// the fixed-width flag. Let Go handle shorter fields and syntax errors.
func (f *fn) readTimeDigits(sig *types.Signature) {
	p, r := sig.Params(), sig.Results()
	if sig.Recv() != nil || p.Len() != 2 || r.Len() != 3 || p.At(0).Type() != types.Typ[types.String] ||
		p.At(1).Type() != types.Typ[types.Bool] || r.At(0).Type() != types.Typ[types.Int] ||
		r.At(1).Type() != types.Typ[types.String] || !types.Identical(r.At(2).Type(), types.Universe.Lookup("error").Type()) {
		return
	}
	f.line("if (%sp0.n >= 2) {", f.unprofiled())
	f.line("uint32_t a = p0.p[0] - '0', b = p0.p[1] - '0';")
	f.line("if (a < 10 && b < 10) {")
	f.traceEnd()
	f.line("return (%s){10 * a + b, (GoString){p0.n == 2 ? p0.p : p0.p + 2, p0.n - 2}, (GoAny){}};", f.g.result(sig))
	f.line("}")
	f.line("}")
}

var timestampPairs = [...]int{0, 2, 5, 8, 11, 14, 17}

// Emit the fixed date and clock together when they fit without growth. Go's
// formatter handles other suffixes and numeric zone offsets.
func (f *fn) appendTimePrefix(obj *types.Func) {
	sig := obj.Signature()
	p, r := sig.Params(), sig.Results()
	bytes := types.NewSlice(types.Typ[types.Byte])
	scope := obj.Pkg().Scope()
	if sig.Recv() == nil || !types.Identical(sig.Recv().Type(), scope.Lookup("Time").Type()) ||
		p.Len() != 2 || r.Len() != 1 || !types.Identical(p.At(0).Type(), bytes) || p.At(1).Type() != types.Typ[types.String] || !types.Identical(r.At(0).Type(), bytes) {
		return
	}
	// Use the same single zone lookup as time.Time.appendFormat. Date,
	// Clock and Zone would each resolve the location independently.
	method := func(receiver types.Type, name string, results int) *types.Func {
		m, _, _ := types.LookupFieldOrMethod(receiver, false, obj.Pkg(), name)
		fn, ok := m.(*types.Func)
		if !ok || fn.Signature().Params().Len() != 0 || fn.Signature().Results().Len() != results {
			return nil
		}
		return fn
	}
	locabs := method(sig.Recv().Type(), "locabs", 3)
	if locabs == nil || locabs.Signature().Results().At(1).Type() != types.Typ[types.Int] {
		return
	}
	abs := locabs.Signature().Results().At(2).Type()
	days, clock := method(abs, "days", 1), method(abs, "clock", 3)
	if days == nil || clock == nil {
		return
	}
	date := method(days.Signature().Results().At(0).Type(), "date", 3)
	if date == nil {
		return
	}
	f.line(`if (%sp0.c - p0.n >= 19 && p1.n >= 19 && (p1.p[10] == 'T' || p1.p[10] == ' ') && !memcmp(p1.p, "2006-01-02", 10) && !memcmp(p1.p + 11, "15:04:05", 8)) {`, f.unprofiled())
	f.line("%s local = %s(p_recv);", f.g.result(locabs.Signature()), f.g.function(locabs, nil))
	f.line("%s d = %s(%s(local.r2));", f.g.result(date.Signature()), f.g.function(date, nil), f.g.function(days, nil))
	f.line("if ((uint64_t)d.r0 < 10000) {")
	f.line("%s t = %s(local.r2);", f.g.result(clock.Signature()), f.g.function(clock, nil))
	f.line("uint8_t *out = p0.p + p0.n;")
	f.line("out[4] = out[7] = '-'; out[10] = p1.p[10]; out[13] = out[16] = ':';")
	// The year check and the calendar and clock ranges bound each pair to
	// 00..99. Copy bytes so unaligned destinations work on either byte order.
	var pairs [200]byte
	for i := range 100 {
		pairs[2*i], pairs[2*i+1] = '0'+byte(i/10), '0'+byte(i%10)
	}
	f.line("static const char pairs[] = %q;", string(pairs[:]))
	for i, field := range []string{"(uint32_t)d.r0 / 100", "(uint32_t)d.r0 % 100", "d.r1", "d.r2", "t.r0", "t.r1", "t.r2"} {
		f.line("memcpy(out + %d, pairs + 2 * (%s), 2);", timestampPairs[i], field)
	}
	f.line("p0.n += 19;")
	f.line("p1.p += 19; p1.n -= 19;")
	nano, _, _ := types.LookupFieldOrMethod(sig.Recv().Type(), false, obj.Pkg(), "Nanosecond")
	n, nok := nano.(*types.Func)
	appendInt, aok := scope.Lookup("appendInt").(*types.Func)
	if nok && aok {
		f.line(`if (p0.c - p0.n >= 10 && (p1.n == 10 || (p1.n == 16 && !memcmp(p1.p + 10, "Z07:00", 6))) && (p1.p[0] == '.' || p1.p[0] == ',') && !memcmp(p1.p + 1, "000000000", 9)) {`)
		f.line("p0.p[p0.n++] = p1.p[0];")
		f.line("p0 = %s(p0, %s(p_recv), 9);", f.g.function(appendInt, nil), f.g.function(n, nil))
		f.line("p1.p += 10; p1.n -= 10;")
		f.line("if (p1.n && p0.n < p0.c && local.r1 == 0) {")
		f.line("p0.p[p0.n++] = 'Z'; p1.n = 0;")
		f.line("}")
		f.line("}")
	}
	f.line("if (!p1.n) {")
	f.traceEnd()
	f.line("return p0;")
	f.line("}")
	f.line("}")
	f.line("}")
}

// Decode the same date and clock fields for DateTime and RFC 3339. Go's
// parser handles flexible layouts and ParseError details.
func (f *fn) parseTimestamp(obj *types.Func) {
	sig := obj.Signature()
	p, r := sig.Params(), sig.Results()
	scope := obj.Pkg().Scope()
	date, dok := scope.Lookup("Date").(*types.Func)
	days, ok := scope.Lookup("daysIn").(*types.Func)
	if !dok || !ok || sig.Recv() != nil || r.Len() != 2 || !types.Identical(r.At(0).Type(), scope.Lookup("Time").Type()) ||
		days.Signature().Params().Len() != 2 || days.Signature().Params().At(0).Type() != scope.Lookup("Month").Type() ||
		days.Signature().Params().At(1).Type() != types.Typ[types.Int] {
		return
	}
	location := types.NewPointer(scope.Lookup("Location").Type())
	zone, nanos, status := "p2", "0", "(GoAny){}"
	var addSec, unixSec, lookup, setLoc, fixed *types.Func
	if obj.Name() == "parseRFC3339" {
		utc, ok := scope.Lookup("UTC").(*types.Var)
		if !ok || p.Len() != 2 || !types.Identical(p.At(1).Type(), location) || r.At(1).Type() != types.Typ[types.Bool] {
			return
		}
		input := subst(p.At(0).Type(), f.with)
		if !isString(input) && !isBytes(input, types.Uint8) {
			return
		}
		// Use the same location lookup and time adjustment as the toolchain.
		// In particular, an explicit zero offset need not mean UTC.
		method := func(receiver types.Type, name string) *types.Func {
			m, _, _ := types.LookupFieldOrMethod(receiver, true, obj.Pkg(), name)
			fn, _ := m.(*types.Func)
			return fn
		}
		t := types.NewPointer(r.At(0).Type())
		addSec, unixSec, setLoc = method(t, "addSec"), method(t, "unixSec"), method(t, "setLoc")
		lookup = method(location, "lookup")
		fixed, _ = scope.Lookup("FixedZone").(*types.Func)
		if addSec == nil || unixSec == nil || setLoc == nil || lookup == nil || fixed == nil ||
			lookup.Signature().Results().Len() < 2 || lookup.Signature().Results().At(1).Type() != types.Typ[types.Int] {
			return
		}
		zone, nanos, status = f.g.global(utc), "ns", "true"
		// Reject a missing clock or wrong separator before allocating the
		// decimal parser closure. Callers retry with the general parser.
		f.line("if (%s(p0.n < 19 || p0.p[10] != 'T')) {", f.unprofiled())
		f.traceEnd()
		f.line("return (%s){};", f.g.result(sig))
		f.line("}")
		f.line("if (%s%s && p0.n >= 20 && p0.n <= 35) {", f.unprofiled(), zone)
		f.line("const uint8_t *s = p0.p;")
		f.line("int ns = 0, i = 19, offset = 0;")
		f.line("if (s[i] == '.') {")
		f.line("i++; while (i < p0.n && i < 29 && (uint32_t)(s[i] - '0') < 10) { ns = ns * 10 + (s[i] - '0'); i++; }")
		// One to eight parsed digits need right padding to nanoseconds.
		f.line("if (i > 20 && i < 29) {")
		f.line("static const int32_t scale[] = {100000000, 10000000, 1000000, 100000, 10000, 1000, 100, 10};")
		f.line("ns *= scale[i - 21];")
		f.line("}")
		f.line("}")
		f.line("bool numeric = p0.n - i == 6;")
		f.line("bool valid = p0.n - i == 1 && s[i] == 'Z';")
		f.line("if (numeric && (s[i] == '-' || s[i] == '+') && s[i+3] == ':' &&")
		f.line("(uint32_t)(s[i+1]-'0') < 10 && (uint32_t)(s[i+2]-'0') < 10 &&")
		f.line("(uint32_t)(s[i+4]-'0') < 6 && (uint32_t)(s[i+5]-'0') < 10) {")
		f.line("int h = 10 * (s[i+1]-'0') + (s[i+2]-'0');")
		f.line("valid = h < 24;")
		f.line("offset = (h * 60 + 10 * (s[i+4]-'0') + (s[i+5]-'0')) * (s[i] == '-' ? -60 : 60);")
		f.line("}")
		f.line("if (valid && i != 20")
	} else {
		if p.Len() != 4 || p.At(0).Type() != types.Typ[types.String] || p.At(1).Type() != types.Typ[types.String] ||
			!types.Identical(p.At(2).Type(), location) || !types.Identical(p.At(3).Type(), location) ||
			!types.Identical(r.At(1).Type(), types.Universe.Lookup("error").Type()) {
			return
		}
		f.line(`if (%sp0.n == 19 && p1.n == 19 && p2 && (p0.p[10] == 'T' || p0.p[10] == ' ') && !memcmp(p0.p, "2006-01-02", 10) && !memcmp(p0.p + 11, "15:04:05", 8)) {`, f.unprofiled())
		f.line("const uint8_t *s = p1.p;")
		f.line("if (s[10] == p0.p[10]")
	}
	f.line("&& s[4] == '-' && s[7] == '-' && s[13] == ':' && s[16] == ':'")
	for _, i := range timestampPairs {
		f.line("&& (uint32_t)(s[%d] - '0') < 10 && (uint32_t)(s[%d] - '0') < 10", i, i+1)
	}
	f.line(") {")
	for i, field := range []string{"century", "yy", "month", "day", "hour", "minute", "second"} {
		at := timestampPairs[i]
		f.line("int %s = 10 * (s[%d] - '0') + (s[%d] - '0');", field, at, at+1)
	}
	f.line("int year = century * 100 + yy;")
	f.line("if (month >= 1 && month <= 12 && hour < 24 && minute < 60 && second < 60) {")
	f.line("if (day >= 1 && day <= %s(month, year)) {", f.g.function(days, nil))
	f.line("%s parsed = %s(year, month, day, hour, minute, second, %s, %s);", f.g.result(date.Signature()), f.g.function(date, nil), nanos, zone)
	if fixed != nil {
		f.line("if (numeric) {")
		f.line("%s(&parsed, -offset);", f.g.function(addSec, nil))
		f.line("int localOffset = %s(p1, %s(&parsed)).r1;", f.g.function(lookup, nil), f.g.function(unixSec, nil))
		f.line("%s(&parsed, localOffset == offset ? p1 : %s((GoString){}, offset));", f.g.function(setLoc, nil), f.g.function(fixed, nil))
		f.line("}")
	}
	f.traceEnd()
	f.line("return (%s){parsed, %s};", f.g.result(sig), status)
	f.line("}")
	// Only the exact, fully consumed layout can report the day here. Invalid
	// clock fields and trailing input must retain the general parser's priority.
	if obj.Name() == "parse" {
		f.timestampError(obj, "(GoString){}", "(GoString){}", `GO_TEXT(": day out of range", 18)`)
	}
	f.line("}")
	f.line("}")
	f.line("}")
	if obj.Name() == "parse" {
		f.datePrefixError(obj)
	}
}

func (f *fn) timestampError(obj *types.Func, elem, rest, message string) {
	makeError, ok := obj.Pkg().Scope().Lookup("newParseError").(*types.Func)
	if !ok || makeError.Signature().Params().Len() != 5 || makeError.Signature().Results().Len() != 1 {
		return
	}
	t := makeError.Signature().Results().At(0).Type()
	if pointee(t) == nil {
		return
	}
	sig := obj.Signature()
	f.line("%s failure = %s(p0, p1, %s, %s, %s);", f.g.c(t), f.g.function(makeError, nil), elem, rest, message)
	f.traceEnd()
	f.line("return (%s){%s, %s};", f.g.result(sig), f.g.zero(sig.Results().At(0).Type()), f.convert("failure", t, sig.Results().At(1).Type()))
}

// A failed date prefix can be reported without scanning the rest of the
// layout. Keep newParseError's cloning and the first failing token. The
// general parser validates the day against the month only after the clock.
func (f *fn) datePrefixError(obj *types.Func) {
	fail := func(elem, rest string) {
		f.timestampError(obj, elem, rest, "(GoString){}")
	}
	f.line(`if (%sp0.n >= 4 && !memcmp(p0.p, "2006", 4)) {`, f.unprofiled())
	f.line("const uint8_t *s = p1.p;")
	f.line("if (p1.n < 4 || (uint32_t)(s[0]-'0') >= 10 || (uint32_t)(s[1]-'0') >= 10 || (uint32_t)(s[2]-'0') >= 10 || (uint32_t)(s[3]-'0') >= 10) {")
	fail("(GoString){p0.p, 4}", "p1")
	f.line("}")
	f.line(`if (p0.n >= 13 && p1.n >= 10 && (p1.n == 10 || s[10] != 'T') && !memcmp(p0.p + 4, "-01-02T15", 9) &&`)
	f.line("s[4] == '-' && s[7] == '-' && (uint32_t)(s[5]-'0') < 2 && (uint32_t)(s[6]-'0') < 10 &&")
	f.line("(uint32_t)(s[8]-'0') < 10 && (uint32_t)(s[9]-'0') < 10) {")
	f.line("int month = 10 * (s[5]-'0') + (s[6]-'0');")
	f.line("if (month >= 1 && month <= 12) {")
	fail("(GoString){p0.p + 10, 1}", "(GoString){s + 10, p1.n - 10}")
	f.line("}")
	f.line("}")
	f.line("}")
}

// ZX has an image-local filesystem, so /etc/localtime cannot identify the
// host zone. Resolve its IANA name against Go's embedded timezone database.
// Keep the standard library's explicit TZ handling, including TZ="".
func (f *fn) localTimezone(obj *types.Func) {
	scope := obj.Pkg().Scope()
	local, ok := scope.Lookup("localLoc").(*types.Var)
	load, found := scope.Lookup("loadLocation").(*types.Func)
	if !ok || !found || load.Signature().Params().Len() != 2 || load.Signature().Results().Len() != 2 {
		return
	}
	record, ok := under(local.Type()).(*types.Struct)
	if !ok || record.NumFields() == 0 || record.Field(0).Name() != "name" || !isString(record.Field(0).Type()) ||
		!types.Identical(load.Signature().Params().At(1).Type(), types.NewSlice(types.Typ[types.String])) ||
		!types.Identical(load.Signature().Results().At(0).Type(), types.NewPointer(local.Type())) {
		return
	}
	f.line("#ifdef GO_ON_ZX")
	f.line(`if (!getenv("TZ")) {`)
	f.line("zx_value zone = zxv_locale(8, zxv_array());")
	f.line("char *id = zxv_is_string(zone) ? zxv_utf8(zone) : NULL;")
	f.line("if (id) {")
	f.line("GoString *name = go_env_copy(id);")
	f.line("free(id);")
	f.line("%s location = %s(*name, (%s){});", f.g.result(load.Signature()), f.g.function(load, nil), f.g.c(load.Signature().Params().At(1).Type()))
	f.line("if (location.r0) {")
	f.line("%s = *location.r0;", f.g.global(local))
	f.line(`%s.%s = GO_TEXT("Local", 5);`, f.g.global(local), fieldName(record, 0))
	f.traceEnd()
	f.line("return;")
	f.line("}")
	f.line("}")
	f.line("}")
	f.line("#endif")
}
