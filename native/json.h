/* Helpers for statically typed encoding/json calls. Keep structural bytes
 * together and use Go's escape table and number formatting. */
static void go_json_reserve(GoBytes *b, int64_t n) {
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
}

static inline void go_json_append(GoBytes *b, const char *text, int64_t n) {
  go_json_reserve(b, n);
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
  if (!previous.size || value.p != previous.value.p || value.n != previous.value.n) {
    return false;
  }
  go_json_reserve(b, previous.size);
  go_copy(b->p + b->n, b->p + previous.start, previous.size);
  b->n += previous.size;
  return true;
}

static bool go_json_ascii(GoBytes *b, GoString value, const char *escapes) {
  static const char hex[] = "0123456789abcdef";
  // Near the end of the buffer measure the exact quoted length. Reserving
  // six bytes for every byte can reject a string whose encoding still fits.
  int64_t room = b->c - b->n;
  if (room < 2 || value.n > (room - 2) / 6) {
    int64_t size = value.n + 2;
    for (int64_t i = 0; i < value.n; i++) {
      uint8_t c = value.p[i];
      if (c >= 128) {
        return false;
      }
      size += escapes[c] == 'u' ? 5 : escapes[c] != 0;
    }
    go_json_reserve(b, size);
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

/* Decode single-byte escapes, including the HTML and control characters
 * written as \u00xx by encoding/json. Go's jsonwire still handles other
 * Unicode escapes, surrogate pairs, and malformed UTF-8. */
static inline int go_json_hex(uint8_t c) {
  if (c >= '0' && c <= '9') {
    return c - '0';
  }
  c |= 32;
  return c >= 'a' && c <= 'f' ? c - 'a' + 10 : -1;
}

static int go_json_escape(const uint8_t *p, int64_t n) {
  if (n < 2) {
    return -1;
  }
  switch (p[1]) {
  case '"':
  case '\\':
  case '/':
    return p[1];
  case 'b':
    return '\b';
  case 'f':
    return '\f';
  case 'n':
    return '\n';
  case 'r':
    return '\r';
  case 't':
    return '\t';
  case 'u': {
    if (n < 6 || p[2] != '0' || p[3] != '0') {
      return -1;
    }
    int hi = go_json_hex(p[4]), lo = go_json_hex(p[5]);
    return hi >= 0 && hi < 8 && lo >= 0 ? hi * 16 + lo : -1;
  }
  default:
    return -1;
  }
}

/* Leave the original cursor intact until the whole string is valid. */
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
  GoBytes text = {0};
  int64_t start = 0;
  for (; i < s.n; i++) {
    uint8_t c = s.p[i];
    if (c == '"') {
      if (dst) {
        if (start) {
          go_json_append(&text, (const char *)s.p + start, i - start);
          *dst = (GoString){text.p, text.n};
        } else {
          *dst = go_text_of_bytes((GoBytes){s.p, i, i});
        }
      }
      s.p += i + 1;
      s.n -= i + 1;
      *cursor = s;
      return true;
    }
    if (c == '\\') {
      int value = go_json_escape(s.p + i, s.n - i);
      if (value < 0) {
        return false;
      }
      if (dst) {
        if (!start) {
          // Keep the prefix and some room for the suffix. Never reserve
          // more than the remaining input just to decode a short string.
          text.c = s.n - i < 32 ? s.n : i + 32;
          text.p = go_new_plain(text.c);
        }
        // Copy the raw run and its backslash, then replace the backslash.
        go_json_append(&text, (const char *)s.p + start, i - start + 1);
        text.p[text.n - 1] = (uint8_t)value;
      }
      i += s.p[i + 1] == 'u' ? 5 : 1;
      start = i + 1;
      continue;
    }
    if (c < 32) {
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
