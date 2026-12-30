/* Go 1.26 execution trace (internal/trace/tracev2). The cooperative scheduler
 * owns one processor on one thread. Its events are already totally ordered.
 * Keep packets off the Go heap so recording a collection cannot trigger one. */
static void go_park(const void *key);
static void go_wake(const void *key, bool all);

enum {
  GO_EV_BATCH = 1,
  GO_EV_STACKS = 2,
  GO_EV_STACK = 3,
  GO_EV_STRINGS = 4,
  GO_EV_STRING = 5,
  GO_EV_FREQ = 8,
  GO_EV_PROCS = 9,
  GO_EV_PROC_STATUS = 13,
  GO_EV_CREATE = 14,
  GO_EV_START = 16,
  GO_EV_DESTROY = 17,
  GO_EV_STOP = 19,
  GO_EV_BLOCK = 20,
  GO_EV_UNBLOCK = 21,
  GO_EV_STATUS = 25,
  GO_EV_HEAP = 37,
  GO_EV_GOAL = 38,
  GO_EV_TASK = 40,
  GO_EV_END_TASK = 41,
  GO_EV_REGION = 42,
  GO_EV_END_REGION = 43,
  GO_EV_LOG = 44,
  GO_EV_SYNC = 50,
  GO_EV_CLOCK = 51,
  GO_EV_END = 52
};

typedef struct GoPacket {
  struct GoPacket *next;
  size_t n;
  uint8_t data[];
} GoPacket;

typedef struct {
  size_t n;
  uint8_t data[16384];
} GoBatch;

static struct {
  bool active, header_written;
  uint8_t header[16];
  uint64_t generation, drained, base, last, strings, stacks;
  GoPacket *first, *tail, *reading;
  GoBatch events, names, frames;
} go_events;

static void go_event_packet(const void *header, size_t h, const void *body, size_t n) {
  GoPacket *p = malloc(sizeof *p + h + n);
  if (!p) {
    go_fatal("out of memory recording trace");
  }
  p->next = NULL;
  p->n = h + n;
  memcpy(p->data, header, h);
  if (n) {
    memcpy(p->data + h, body, n);
  }
  if (go_events.tail) {
    go_events.tail->next = p;
  } else {
    go_events.first = p;
  }
  go_events.tail = p;
}

static size_t go_varint(uint8_t *p, uint64_t x) {
  size_t n = 0;
  while (x >= 128) {
    p[n++] = (uint8_t)(x | 128);
    x >>= 7;
  }
  p[n++] = (uint8_t)x;
  return n;
}

static void go_event_word(GoBatch *b, uint64_t x) {
  b->n += go_varint(b->data + b->n, x);
}

static void go_event_flush(GoBatch *b) {
  if (!b->n) {
    return;
  }
  uint8_t head[32] = {GO_EV_BATCH};
  size_t n = 1;
  n += go_varint(head + n, go_events.generation);
  n += go_varint(head + n, 1); /* thread */
  n += go_varint(head + n, go_events.base);
  n += go_varint(head + n, b->n);
  go_event_packet(head, n, b->data, b->n);
  b->n = 0;
}

/* A repeated log point usually has the same frames, category and message.
 * Cache a bounded set of entries. An eviction only costs another table row. */
typedef struct {
  uint64_t id;
  size_t n;
  uint8_t data[1024];
} GoEventEntry;

static GoEventEntry go_names[64], go_stacks[32];

static GoEventEntry *go_event_entry(GoEventEntry *cache, size_t mask, const void *data,
                                    size_t n) {
  const uint8_t *p = data;
  uint32_t hash = 0;
  for (size_t i = 0; i < n; i++) {
    hash = hash * 31 + p[i];
  }
  GoEventEntry *e = &cache[hash & mask];
  if (e->n != n || memcmp(data, e->data, n)) {
    memcpy(e->data, data, n);
    e->n = n;
    e->id = 0;
  }
  return e;
}

static uint64_t go_event_name(GoString s) {
  if (!s.n) {
    return 0;
  }
  size_t n = s.n > 1024 ? 1024 : (size_t)s.n;
  GoEventEntry *e = go_event_entry(go_names, 63, s.p, n);
  if (e->id) {
    return e->id;
  }
  GoBatch *b = &go_events.names;
  if (b->n + n + 22 > sizeof b->data) {
    go_event_flush(b);
  }
  if (!b->n) {
    go_event_word(b, GO_EV_STRINGS);
  }
  e->id = ++go_events.strings;
  go_event_word(b, GO_EV_STRING);
  go_event_word(b, e->id);
  go_event_word(b, n);
  memcpy(b->data + b->n, s.p, n);
  b->n += n;
  return e->id;
}

static uint64_t go_event_stack(void) {
  uint32_t pcs[128];
  size_t n = 0;
  for (GoTrace *t = go_top; t && n < 128; t = t->outer) {
    if (t->pc >= 2) {
      pcs[n++] = t->pc;
    }
  }
  if (!n) {
    return 0;
  }
  GoEventEntry *e = go_event_entry(go_stacks, 31, pcs, n * sizeof *pcs);
  if (e->id) {
    return e->id;
  }
  GoBatch *b = &go_events.frames;
  if (b->n + n * 40 + 22 > sizeof b->data) {
    go_event_flush(b);
  }
  if (!b->n) {
    go_event_word(b, GO_EV_STACKS);
  }
  e->id = ++go_events.stacks;
  go_event_word(b, GO_EV_STACK);
  go_event_word(b, e->id);
  go_event_word(b, n);
  for (size_t i = 0; i < n; i++) {
    const GoSite *site = &go_sites[pcs[i] >> 1];
    go_event_word(b, pcs[i] + 1);
    go_event_word(b, go_event_name(GO_TEXT(site->name, strlen(site->name))));
    go_event_word(b, go_event_name(GO_TEXT(site->file, strlen(site->file))));
    go_event_word(b, site->line);
  }
  return e->id;
}

static uint64_t gort_runtime_trace_runtime_traceClockNow(void) {
  return (uint64_t)go_clock(CLOCK_MONOTONIC);
}

static uint64_t gort_runtime_trace_runtime_traceClockUnitsPerSecond(void) {
  return 1000000000;
}

static void go_event_record(uint8_t kind, const uint64_t *args, size_t n) {
  GoBatch *b = &go_events.events;
  uint64_t now = gort_runtime_trace_runtime_traceClockNow();
  if (now <= go_events.last) {
    now = go_events.last + 1;
  }
  go_event_word(b, kind);
  go_event_word(b, now - go_events.last);
  go_events.last = now;
  for (size_t i = 0; i < n; i++) {
    go_event_word(b, args[i]);
  }
  /* Leave space for the largest next event (delta and four fields).
   * Waking the reader may itself record an unblock on this processor. */
  if (b->n + 51 > sizeof b->data) {
    go_event_flush(b);
    go_events.base = now;
    go_wake(&go_events.first, false);
  }
}

#define GO_EVENT(kind, ...)                                                            \
  go_event_record(kind, (uint64_t[]){__VA_ARGS__},                                     \
                  sizeof((uint64_t[]){__VA_ARGS__}) / sizeof(uint64_t))

static void go_event_heap(void) {
  if (go_events.active) {
    GO_EVENT(GO_EV_HEAP, go_live);
    GO_EVENT(GO_EV_GOAL, (uint64_t)go_live + go_heap_limit);
  }
}

static void go_event_begin(void) {
  go_events.generation++;
  go_events.base = go_events.last = gort_runtime_trace_runtime_traceClockNow();
  int64_t wall = go_clock(CLOCK_REALTIME);
  GoBatch *b = &go_events.events;
  go_event_word(b, GO_EV_SYNC);
  go_event_word(b, GO_EV_FREQ);
  go_event_word(b, gort_runtime_trace_runtime_traceClockUnitsPerSecond());
  go_event_word(b, GO_EV_CLOCK);
  go_event_word(b, 0);
  go_event_word(b, go_events.base);
  go_event_word(b, wall / 1000000000);
  go_event_word(b, wall % 1000000000);
  go_event_flush(b);
  GO_EVENT(GO_EV_PROC_STATUS, 0, 1);
  for (GoRoutine *g = go_youngest; g; g = g->older) {
    g->event_seq = 0;
    g->event_waiting = g != go_current && !g->queued;
    GO_EVENT(GO_EV_STATUS, g->id, g == go_current ? 1 : UINT64_MAX,
             g == go_current    ? 2
             : g->event_waiting ? 4
                                : 1);
  }
  GO_EVENT(GO_EV_PROCS, 1, 0);
  go_events.active = true;
  go_event_heap();
}

static bool gort_runtime_startEvents(void) {
  if (go_events.active || go_events.drained != go_events.generation) {
    return false;
  }
  go_events.header_written = false;
  go_event_begin();
  return true;
}

static int64_t gort_runtime_readEvents(uint8_t **out) {
  GoPacket *p = go_events.reading;
  if (p) {
    if (p->n == 1 && p->data[0] == GO_EV_END) {
      go_events.drained++;
      go_wake(&go_events.drained, true);
    }
    free(p);
    go_events.reading = NULL;
  }
  if (!go_events.header_written) {
    memcpy(go_events.header, "go 1.26 trace\0\0\0", sizeof go_events.header);
    go_events.header_written = true;
    *out = go_events.header;
    return sizeof go_events.header;
  }
  while (!go_events.first) {
    if (!go_events.active) {
      return 0;
    }
    go_park(&go_events.first);
  }
  p = go_events.first;
  go_events.first = p->next;
  if (!go_events.first) {
    go_events.tail = NULL;
  }
  go_events.reading = p;
  *out = p->data;
  return (int64_t)p->n;
}

static void gort_runtime_trace_runtime_traceAdvance(bool stop) {
  if (!go_events.active) {
    return;
  }
  uint64_t target = go_events.generation;
  go_events.active = false;
  go_event_flush(&go_events.names);
  go_event_flush(&go_events.frames);
  go_event_flush(&go_events.events);
  uint8_t end = GO_EV_END;
  go_event_packet(&end, 1, NULL, 0);
  memset(go_names, 0, sizeof go_names);
  memset(go_stacks, 0, sizeof go_stacks);
  go_events.strings = go_events.stacks = 0;
  if (!stop) {
    go_event_begin();
  }
  go_wake(&go_events.first, false);
  while (go_events.drained < target) {
    go_park(&go_events.drained);
  }
  if (stop) {
    go_events.header_written = false;
  }
}

static void gort_runtime_StopTrace(void) {
  gort_runtime_trace_runtime_traceAdvance(true);
}

static void gort_runtime_trace_userTaskCreate(uint64_t id, uint64_t parent,
                                              GoString name) {
  if (go_events.active) {
    GO_EVENT(GO_EV_TASK, id, parent, go_event_name(name), go_event_stack());
  }
}

static void gort_runtime_trace_userTaskEnd(uint64_t id) {
  if (go_events.active) {
    GO_EVENT(GO_EV_END_TASK, id, go_event_stack());
  }
}

static void gort_runtime_trace_userRegion(uint64_t id, uint64_t mode, GoString name) {
  if (go_events.active) {
    GO_EVENT(mode ? GO_EV_END_REGION : GO_EV_REGION, id, go_event_name(name),
             go_event_stack());
  }
}

static void gort_runtime_trace_userLog(uint64_t id, GoString category,
                                       GoString message) {
  if (go_events.active) {
    GO_EVENT(GO_EV_LOG, id, go_event_name(category), go_event_name(message),
             go_event_stack());
  }
}
