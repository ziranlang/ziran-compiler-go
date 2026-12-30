package main

import (
	"encoding/json"
	"fmt"
	"go/types"
	"reflect"
	"strings"
)

// A plain record has a fixed set of members. Reject any type for which
// method dispatch, embedding, tag options or cycle detection can matter.
type jsonField struct {
	member string
	key    string
	typ    types.Type
}

func jsonRecord(t types.Type) []jsonField {
	if n, ok := types.Unalias(t).(*types.Named); ok && n.NumMethods() != 0 {
		return nil
	}
	s, ok := under(t).(*types.Struct)
	if !ok {
		return nil
	}
	var fields []jsonField
	names := map[string]bool{}
	for i := range s.NumFields() {
		field := s.Field(i)
		if field.Embedded() {
			return nil
		}
		tag := reflect.StructTag(s.Tag(i)).Get("json")
		if !field.Exported() || tag == "-" {
			continue
		}
		if tag == "" {
			tag = field.Name()
		}
		for _, c := range tag {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
				return nil
			}
		}
		if names[tag] {
			return nil
		}
		names[tag] = true
		ft := types.Unalias(field.Type())
		if list, ok := ft.(*types.Slice); ok {
			ft = types.Unalias(list.Elem())
			if b, ok := ft.(*types.Basic); ok && b.Kind() == types.Uint8 {
				return nil
			}
		}
		b, ok := ft.(*types.Basic)
		if !ok || b.Info()&(types.IsString|types.IsInteger|types.IsBoolean) == 0 {
			return nil
		}
		key := `"` + tag + `":`
		fields = append(fields, jsonField{fieldName(s, i), key, field.Type()})
	}
	return fields
}

// Finish the dispatcher after all reachable calls have been lowered, so an
// interface call can use a decoder generated later in a different function.
func (g *gen) jsonDispatch() {
	if g.jsonUnmarshal == "" {
		return
	}
	bytes := g.c(types.NewSlice(types.Typ[types.Byte]))
	head := fmt.Sprintf("static GoAny go_json_unmarshal(%s data, GoAny dst)", bytes)
	fmt.Fprintf(&g.prototypes, "%s;\n", head)
	fmt.Fprintf(&g.code, "%s {\n%s  return %s(data, dst);\n}\n", head, g.jsonCases.String(), g.jsonUnmarshal)
}

// The calling convention still boxes arguments once, in normal Go order.
func (g *gen) jsonCall(fn *types.Func, original string, t types.Type) string {
	decode := fn.Name() == "Unmarshal"
	if decode {
		if isInterface(t) {
			g.jsonUnmarshal = original
			return "go_json_unmarshal"
		}
		ptr, ok := types.Unalias(t).(*types.Pointer)
		if !ok {
			return original
		}
		t = ptr.Elem()
	} else if fn.Name() != "Marshal" {
		return original
	}
	elem := t
	list, array := types.Unalias(t).(*types.Slice)
	if decode && !array {
		return original
	}
	if array {
		elem = list.Elem()
	}
	fields := jsonRecord(elem)
	if len(fields) == 0 {
		return original
	}
	wire, opts := g.p.packages["encoding/json/internal/jsonwire"], g.p.packages["encoding/json/internal/jsonopts"]
	if wire == nil || opts == nil {
		return original
	}
	key := original + "_" + g.c(t)
	if g.jsonCalls == nil {
		g.jsonCalls = map[string]string{}
	}
	if name := g.jsonCalls[key]; name != "" {
		return name
	}
	bytes := g.c(types.NewSlice(types.Typ[types.Byte]))
	name := "typed_" + key
	g.jsonCalls[key] = name
	if decode {
		g.jsonDecoder(name, original, bytes, g.c(t), g.c(elem), fields)
		fmt.Fprintf(&g.jsonCases, "  if (dst.t == %s) return %s(data, dst);\n", g.descriptor(types.NewPointer(t)), name)
		return name
	}
	result := g.result(fn.Signature())
	head := fmt.Sprintf("static %s %s(GoAny input)", result, name)
	fmt.Fprintf(&g.prototypes, "%s;\n", head)
	var out strings.Builder
	emit := func(format string, a ...any) { fmt.Fprintf(&out, format+"\n", a...) }
	put := func(text string) { emit("  go_json_append(&b, %s, %d);", quote(text), len(text)) }
	emit("%s {", head)
	emit("  const %s *src = input.data;", g.c(t))
	emit("  GoBytes b = {0};")
	emit("  GoJSONQuote previous = {0};")
	if array {
		emit("  if (!src->p) {")
		put("null")
		emit("  } else {")
		// Reserve at least the punctuation, keys and shortest possible values.
		// This bound needs no pass over the input or guesses about text length.
		width := 2 // closing brace and the next comma or closing bracket
		for _, field := range fields {
			width += 1 + len(field.key) // opening brace or comma, key and colon
			_, slice := under(field.typ).(*types.Slice)
			switch {
			case isString(field.typ), slice:
				width += 2
			case basicInfo(field.typ)&types.IsBoolean != 0:
				width += 4
			default:
				width++
			}
		}
		emit("  if (src->n > 0) {")
		emit("    b.c = 1 + src->n * %d;", width)
		emit("    GO_MAKE(b.c, b.c, 1);")
		emit("    b.p = go_new_plain(b.c);")
		emit("  }")
		put("[")
		emit("  for (int64_t i = 0; i < src->n; i++) {")
		emit("  const %s *v = &src->p[i];", g.c(elem))
		emit("  if (i) {")
		put(",")
		emit("  }")
	} else {
		emit("  const %s *v = src;", g.c(elem))
	}
	for i, field := range fields {
		start := ","
		if i == 0 {
			start = "{"
		}
		put(start + field.key)
		value := "v->" + field.member
		typ := field.typ
		seq, isList := under(typ).(*types.Slice)
		emit("  {")
		if isList {
			emit("  if (!%s.p) {", value)
			put("null")
			emit("  } else {")
			put("[")
			emit("  for (int64_t j=0; j < %s.n; j++) {", value)
			emit("  if (j) {")
			put(",")
			emit("  }")
			value += ".p[j]"
			typ = seq.Elem()
		}
		info := basicInfo(typ)
		if info&types.IsBoolean != 0 {
			emit("  if (%s) {", value)
			put("true")
			emit("  } else {")
			put("false")
			emit("  }")
		} else if info&types.IsString != 0 {
			g.jsonASCII()
			emit("  int64_t start = b.n;")
			emit("  if (!go_json_repeat(&b, %s, previous) && !go_json_ascii(&b, %s, go_json_escapes)) {", value, value)
			emit("  %s dst = {b.p,b.n,b.c};", bytes)
			quoteFn := g.function(wire.types.Scope().Lookup("AppendQuote").(*types.Func), nil)
			flags := g.global(opts.types.Scope().Lookup("DefaultOptionsV1").(*types.Var))
			emit("  %s text = {(uint8_t *)%s.p,%s.n,%s.n};", bytes, value, value, value)
			emit("  %s quoted = %s(dst, text, &%s.Flags_0);", result, quoteFn, flags)
			emit("  if (quoted.r1.t) return quoted;")
			emit("  b = (GoBytes){quoted.r0.p,quoted.r0.n,quoted.r0.c};")
			emit("  }")
			emit("  previous = (GoJSONQuote){%s,start,b.n-start};", value)
		} else {
			negative := "false"
			if info&types.IsUnsigned == 0 {
				negative = value + " < 0"
			}
			emit("  %s(&b, (uint64_t)%s, %s);", g.jsonDecimal(bytes), value, negative)
		}
		if isList {
			emit("  }")
			put("]")
			emit("  }")
		}
		emit("  }")
	}
	put("}")
	if array {
		emit("  }")
		put("]")
		emit("  }")
	}
	emit("  return (%s){(%s){b.p,b.n,b.c}, (GoAny){0}};\n}", result, bytes)
	g.code.WriteString(out.String())
	return name
}

// Use the same digit count and formatter as strconv.AppendUint, writing
// directly into the record. Negate in unsigned arithmetic for MinInt64.
func (g *gen) jsonDecimal(bytes string) string {
	const name = "go_json_decimal"
	if g.jsonCalls[name] != "" {
		return name
	}
	g.jsonCalls[name] = name
	scope := g.p.packages["internal/strconv"].types.Scope()
	digits := g.function(scope.Lookup("numDigits").(*types.Func), nil)
	format := g.function(scope.Lookup("formatBase10").(*types.Func), nil)
	fmt.Fprintf(&g.code, `static void %s(GoBytes *b, uint64_t u, bool negative) {
  if (negative) u = 0 - u;
  int64_t n = u < 10 ? 1 : %s(u);
  go_json_reserve(b, n + negative);
  if (negative) b->p[b->n++] = '-';
  if (n == 1) {
    b->p[b->n++] = '0' + u;
  } else {
    %s((%s){b->p + b->n, n, n}, u);
    b->n += n;
  }
}
`, name, digits, format, bytes)
	return name
}

// Derive the escape table from Go's encoder. A zero entry means the byte
// passes through unchanged. Each escape is either two or six bytes long.
func (g *gen) jsonASCII() {
	const name = "go_json_ascii"
	if g.jsonCalls[name] != "" {
		return
	}
	g.jsonCalls[name] = name
	var escapes [128]byte
	for i := range escapes {
		b, err := json.Marshal(string(rune(i)))
		if err != nil {
			panic(err)
		}
		if len(b) > 3 {
			escapes[i] = b[2]
		}
	}
	fmt.Fprintf(&g.data, "static const char go_json_escapes[] = %s;\n", quote(string(escapes[:])))
}

// jsonQuoted keeps the record scanner active across string escapes and
// malformed UTF-8. The Go toolchain validates the entire token before we
// consume it. UnquoteMayCopy with isVerbatim=false always allocates separate
// storage, so the decoded string cannot alias the caller's input bytes.
func (g *gen) jsonQuoted(bytes string) string {
	const name = "go_json_quoted"
	if g.jsonCalls[name] != "" {
		return name
	}
	g.jsonCalls[name] = name
	wire := g.p.packages["encoding/json/internal/jsonwire"].types.Scope()
	consume := wire.Lookup("ConsumeString").(*types.Func)
	unquote := wire.Lookup("UnquoteMayCopy").(*types.Func)
	flags := wire.Lookup("ValueFlags").Type()
	fmt.Fprintf(&g.code, `static bool %s(GoJSON *s, GoString *dst) {
  %s flags = 0;
  %s input = {s->p, s->n, s->n};
  %s token = %s(&flags, input, false);
  if (token.r1.t || token.r0 < 2 || token.r0 > s->n) return false;
  if (dst) {
    input.n = input.c = token.r0;
    %s text = %s(input, false);
    *dst = (GoString){text.p, text.n};
  }
  s->p += token.r0;
  s->n -= token.r0;
  return true;
}
`, name, g.c(flags), bytes, g.result(consume.Signature()), g.function(consume, nil), bytes, g.function(unquote, nil))
	return name
}

// The same scanner proves eligibility and fills a fresh slice. Only a nil
// destination slice can be specialized: Go reuses existing slice elements,
// including unexported fields and backing arrays. General JSON syntax and
// errors remain the responsibility of the original Go Unmarshal function.
func (g *gen) jsonDecoder(name, original, bytes, list, elem string, fields []jsonField) {
	head := fmt.Sprintf("static GoAny %s(%s data, GoAny dest)", name, bytes)
	fmt.Fprintf(&g.prototypes, "%s;\n", head)
	var out strings.Builder
	emit := func(format string, a ...any) { fmt.Fprintf(&out, format+"\n", a...) }
	emit("static int64_t %s_scan(GoJSON s, %s *out, int64_t limit) {", name, elem)
	emit(`  if (!go_json_byte(&s, '[')) return -1;
  int64_t count = 0;
  if (!go_json_byte(&s, ']')) {
  do {
  if (out) GO_BOUND(count, limit, false);`)
	for i, field := range fields {
		start := ","
		if i == 0 {
			start = "{"
		}
		literal := start + field.key
		emit("  if (!go_json_literal(&s, %s, %d)) return -1;", quote(literal), len(literal))
		emit("  {")
		typ := field.typ
		dst := "out[count]." + field.member
		seq, isList := under(typ).(*types.Slice)
		if isList {
			typ = seq.Elem()
			emit("  if (!go_json_literal(&s, \"null\", 4)) {")
			emit("  if (!go_json_byte(&s, '[')) return -1;")
			emit("  %s *a = out ? &%s : NULL;", g.c(field.typ), dst)
			emit(`  if (go_json_byte(&s, ']')) {
    if (a) a->p = go_new(0);
  } else {
  do {
    if (a && a->n == a->c) {
      GoSlice more = go_grown((GoSlice){a->p,a->n,a->c}, 1, sizeof(*a->p), false);
      a->p = more.p;
      a->c = more.c;
    }`)
			dst = "a->p[a->n]"
		}
		info := basicInfo(typ)
		switch {
		case info&types.IsString != 0:
			emit("  GoString *str = out ? &%s : NULL;", dst)
			emit("  if (!go_json_string(&s, str) && !%s(&s, str)) return -1;", g.jsonQuoted(bytes))
		case info&types.IsBoolean != 0:
			emit(`  bool value = go_json_literal(&s, "true", 4);
  if (!value && !go_json_literal(&s, "false", 5)) return -1;`)
			emit("  if (out) %s = value;", dst)
		default:
			sign := info&types.IsUnsigned == 0
			bits := sizes.Sizeof(typ) * 8
			if sign {
				bits--
			}
			emit("  uint64_t value;")
			emit("  if (!go_json_integer(&s, %t, UINT64_C(%d), &value)) return -1;", sign, uint64(1)<<bits-1)
			emit("  if (out) %s = (%s)value;", dst, g.c(typ))
		}
		if isList {
			emit(`  if (a) a->n++;
  } while (go_json_byte(&s, ','));
  if (!go_json_byte(&s, ']')) return -1;
  }
  }`)
		}
		emit("  }")
	}
	emit(`  if (!go_json_byte(&s, '}')) return -1;
  count++;
  } while (go_json_byte(&s, ','));
  if (!go_json_byte(&s, ']')) return -1;
  }
  return s.n ? -1 : count;
}`)
	emit("%s {", head)
	emit("  %s *dst = dest.data;", list)
	emit("  GoJSON s = {data.p, data.n};")
	emit("  int64_t count = dst && !dst->p ? %s_scan(s, NULL, 0) : -1;", name)
	emit("  if (count < 0) return %s(data, dest);", original)
	emit("  GO_MAKE(count, count, sizeof(%s));", elem)
	emit("  %s *items = go_new(count * (int64_t)sizeof(*items));", elem)
	emit(`  if (%s_scan(s, items, count) != count) go_panic_text("JSON input changed during decoding");`, name)
	emit("  *dst = (%s){items, count, count};", list)
	emit("  return (GoAny){0};\n}")
	g.code.WriteString(out.String())
}
