/* Helpers for statically typed encoding/json calls. Keep structural bytes
 * together and use Go's escape table and number formatting. */
static void go_json_append(GoBytes *b, const char *text, int64_t n) {
  if (n > b->c - b->n) {
    int64_t room = b->c ? 2 * b->c : 128;
    if (room < b->n + n || room > 2147483647) {
      room = b->n + n;
    }
    GO_MAKE(room, room, 1);
    uint8_t *p = go_new_plain(room);
    go_copy(p, b->p, b->n);
    b->p = p;
    b->c = room;
  }
  go_copy(b->p + b->n, text, n);
  b->n += n;
}

/* Go strings are immutable. Within a single Marshal, consecutive uses of
 * the same string storage and length can share the quoting work. Keep an
 * offset so output growth between fields never leaves a dangling pointer. */
typedef struct {
  GoString value;
  int64_t start, size;
} GoJSONQuote;

static inline bool go_json_repeat(GoBytes *b, GoString value, GoJSONQuote previous) {
  if (!previous.size || value.p != previous.value.p || value.n != previous.value.n ||
      previous.size > b->c - b->n) {
    return false;
  }
  go_copy(b->p + b->n, b->p + previous.start, previous.size);
  b->n += previous.size;
  return true;
}

static bool go_json_ascii(GoBytes *b, GoString value, const char *escapes) {
  static const char hex[] = "0123456789abcdef";
  // Only commit the length for a complete ASCII string. The Go encoder
  // handles non-ASCII text and allocations when the remaining room is small.
  int64_t room = b->c - b->n;
  if (room < 2 || value.n > (room - 2) / 6) {
    return false;
  }
  uint8_t *p = b->p + b->n;
  *p++ = '"';
  for (int64_t i = 0; i < value.n; i++) {
    uint8_t c = value.p[i];
    if (c >= 128) {
      return false;
    }
    uint8_t escape = escapes[c];
    if (!escape) {
      *p++ = c;
      continue;
    }
    *p++ = '\\';
    *p++ = escape;
    if (escape == 'u') {
      *p++ = '0';
      *p++ = '0';
      *p++ = hex[c >> 4];
      *p++ = hex[c & 15];
    }
  }
  *p++ = '"';
  b->n = p - b->p;
  return true;
}

/* Recognize the record layout before allocating a result.
 * Keep the input immutable. A string in the result owns its own bytes. */
typedef struct {
  uint8_t *p;
  int64_t n;
} GoJSON;

static inline bool go_json_byte(GoJSON *s, uint8_t c) {
  if (!s->n || *s->p != c) {
    return false;
  }
  s->p++;
  s->n--;
  return true;
}

static inline bool go_json_literal(GoJSON *s, const char *p, int64_t n) {
  if (s->n < n || memcmp(s->p, p, n)) {
    return false;
  }
  s->p += n;
  s->n -= n;
  return true;
}

/* Leave the cursor at the opening quote if jsonwire needs to process an
 * escape sequence or replace invalid UTF-8. */
static bool go_json_string(GoJSON *cursor, GoString *dst) {
  GoJSON s = *cursor;
  if (!go_json_byte(&s, '"')) {
    return false;
  }
  int64_t i = 0;
  const uint64_t ones = UINT64_C(0x0101010101010101);
  /* Stop at non-ASCII, controls, quotes or escapes. A borrow can only
   * move the stop earlier. The byte loop decides the actual boundary. */
  while (s.n - i >= 8) {
    uint64_t x;
    memcpy(&x, s.p + i, 8);
    if ((x | (x - 32 * ones) | ((x ^ (34 * ones)) - ones) |
         ((x ^ (92 * ones)) - ones)) &
        (128 * ones)) {
      break;
    }
    i += 8;
  }
  for (; i < s.n; i++) {
    uint8_t c = s.p[i];
    if (c == '"') {
      if (dst) {
        *dst = go_text_of_bytes((GoBytes){s.p, i, i});
      }
      s.p += i + 1;
      s.n -= i + 1;
      *cursor = s;
      return true;
    }
    if (c < 32 || c == '\\') {
      return false;
    }
    if (c >= 128) {
      int64_t width;
      go_decode((GoString){s.p, s.n}, i, &width);
      if (width == 1) {
        return false;
      }
      i += width - 1;
    }
  }
  return false;
}

static bool go_json_integer(GoJSON *s, bool sign, uint64_t max, uint64_t *dst) {
  bool neg = sign && go_json_byte(s, '-');
  if (!s->n || *s->p < '0' || *s->p > '9') {
    return false;
  }
  uint64_t n = 0, limit = max + neg;
  do {
    unsigned digit = *s->p - '0';
    if (n > limit / 10 || (n == limit / 10 && digit > limit % 10)) {
      return false;
    }
    n = n * 10 + digit;
    s->p++;
    s->n--;
  } while (n && s->n && *s->p >= '0' && *s->p <= '9');
  *dst = neg ? 0 - n : n;
  return true;
}
