/* The Go heap: objects of one size share a span of pages, and a mark and sweep
 * collection finds the free ones. Words that a function still holds come from the ZX
 * runtime, which cannot tell an address from a number that looks like one. Such words
 * and those inside objects only keep memory; nothing ever moves. */

enum {
  GO_PAGE_BITS = 15,
  GO_PAGE = 1 << GO_PAGE_BITS,
  GO_SMALL = 512,   /* Up to here each multiple of 8 bytes is a size of its own. */
  GO_MEDIUM = 8192, /* From here on an object has pages of its own. */
  GO_TINY = GO_SMALL / 8 + 13, /* Pointer-free objects sharing a 16-byte block. */
  GO_CLASSES = GO_TINY + 1,
  GO_RUN = 4096, /* How much memory is cleared at once. */
  GO_ARENA = 128 /* Pages that the heap grows by, at least. */
};

#ifndef GO_HEAP_MINIMUM
#define GO_HEAP_MINIMUM (4 << 20) /* Allocated bytes before the first collection. */
#endif

typedef struct GoSpan {
  struct GoSpan *next; /* The next one of this class, or a spare record. */
  uint32_t start, size, reciprocal;
  int32_t count, pages;
  int32_t swept; /* Objects below this one are taken. */
  uint8_t class, plain;
  bool fresh;     /* No object of it was ever used. */
  bool survivors; /* At least one object survived the last collection. */
  uint32_t marks[GO_PAGE / 8 / 32];
} GoSpan;

/* The free objects that come next for each class, first of objects with pointers. */
typedef struct {
  uint32_t next, end;
} GoRun;

typedef struct {
  uint32_t at, size;
} GoPiece;

static GoRun go_runs[2][GO_CLASSES];
static GoRun go_tiny;
#ifdef GO_HAS_PROFILE
#ifndef GO_PROFILE_RATE
#error "Rebuild the Go frontend to supply runtime.MemProfileRate"
#endif
static int64_t GO_PROFILE_RATE;
static double go_profile_distance(int64_t rate);
static void go_profile_alloc(uint32_t offset, uint32_t size);
static void go_profile_sweep(void);
#endif
static GoSpan *go_spans[2][GO_CLASSES]; /* Those not swept completely. */
static GoSpan *go_spare_spans;
static GoSpan **go_pages; /* The span of each page of memory, if any. */
static uint8_t *go_page_state;
static uint32_t go_low_page = UINT32_MAX, go_high_page;
static uint32_t go_first_free = UINT32_MAX;
static int64_t go_allocated, go_heap_limit = GO_HEAP_MINIMUM, go_live;
static int64_t go_total, go_reserved, go_collections;
static int go_heap_percent = 100;
static bool go_heap_fixed; /* This host cannot tell what is in use. */
static GoPiece *go_marking;
static int32_t go_marking_count, go_marking_room;

enum { GO_PAGE_NONE, GO_PAGE_FRESH, GO_PAGE_FREE, GO_PAGE_USED };

static _Noreturn void go_no_memory(void) {
  fputs("fatal error: out of memory\n", stderr);
  exit(2);
}

static void *go_table(size_t count, size_t size) {
  void *p = calloc(count, size);
  if (!p) {
    go_no_memory();
  }
  return p;
}

static const uint16_t go_medium[] = {640,  768,  1024, 1280, 1536, 2048,
                                     2728, 3272, 4096, 5456, 6552, 8192};

static int32_t go_class(int64_t size) {
  if (size <= GO_SMALL) {
    return size ? (int32_t)(size + 7) >> 3 : 1;
  }
  int32_t i = 0;
  while (go_medium[i] < size) {
    i++;
  }
  return GO_SMALL / 8 + 1 + i;
}

/* ZX addresses already fit in a page-table index. On a 64-bit host keep
 * offsets in that same table and translate at the boundary. Reserve the
 * address range once. Only pages touched by allocations need physical RAM. */
#ifdef GO_ON_ZX
#define GO_HEAP_BASE ((uintptr_t)0)
typedef uint32_t GoRootWord;
#else
#include <sys/mman.h>
static uintptr_t go_heap_base;
#define GO_HEAP_BASE go_heap_base
typedef uintptr_t GoRootWord;
static void go_host_roots(void);
#endif

/* A live heap pointer must remain a full address across a collection. Do
 * not let an optimizing host compiler rematerialize it from a saved offset. */
#if !defined(GO_ON_ZX) && defined(__OPTIMIZE__)
static inline void *go_heap_pointer(uintptr_t p) {
  __asm__ volatile("" : "+r"(p));
  return (void *)p;
}
#else
#define go_heap_pointer(p) ((void *)(p))
#endif

static inline void *go_address(uint32_t offset) {
  return go_heap_pointer(GO_HEAP_BASE + offset);
}

static void go_grow_heap(int32_t pages) {
  int64_t room = pages > GO_ARENA ? pages : GO_ARENA;
  if (room < go_reserved / 4) {
    room = go_reserved / 4;
  }
#ifdef GO_ON_ZX
  uint32_t block = 0;
  if (room < 65536) {
    block = (uint32_t)(uintptr_t)calloc(1, (size_t)(room + 1) * GO_PAGE);
  }
  if (!block && pages < 65536) {
    room = pages;
    block = (uint32_t)(uintptr_t)calloc(1, (size_t)(room + 1) * GO_PAGE);
  }
  if (!block) {
    go_no_memory();
  }
  uint32_t first = (block + GO_PAGE - 1) >> GO_PAGE_BITS;
#else
  if (!go_heap_base) {
    void *base = mmap(NULL, (size_t)1 << 32, PROT_READ | PROT_WRITE,
                      MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE, -1, 0);
    if (base == MAP_FAILED) {
      go_no_memory();
    }
    go_heap_base = (uintptr_t)base;
  }
  uint32_t first = go_high_page ? go_high_page : 1;
  int64_t left = (UINT32_MAX >> GO_PAGE_BITS) - first;
  if (pages > left) {
    go_no_memory();
  }
  if (room > left) {
    room = left;
  }
#endif
  if (!go_pages) {
    go_pages = go_table(1u << (32 - GO_PAGE_BITS), sizeof *go_pages);
    go_page_state = go_table(1u << (32 - GO_PAGE_BITS), 1);
  }
  memset(go_page_state + first, GO_PAGE_FRESH, (size_t)room);
  go_reserved += room;
  if (first < go_first_free) {
    go_first_free = first;
  }
  if (first < go_low_page) {
    go_low_page = first;
  }
  if (first + room > go_high_page) {
    go_high_page = first + (uint32_t)room;
  }
}

/* The first of COUNT free pages in a row, or zero. */
static uint32_t go_find_pages(int32_t count) {
  int32_t found = 0;
  /* A short hole skipped by a large request can still serve a smaller one.
   * Advance only across the occupied prefix, never past that first hole. */
  while (go_first_free < go_high_page &&
         (go_page_state[go_first_free] == GO_PAGE_USED ||
          go_page_state[go_first_free] == GO_PAGE_NONE)) {
    go_first_free++;
  }
  for (uint32_t page = go_first_free; page < go_high_page; page++) {
    int state = go_page_state[page];
    found = state == GO_PAGE_FREE || state == GO_PAGE_FRESH ? found + 1 : 0;
    if (found == count) {
      uint32_t start = page + 1 - (uint32_t)count;
      if (start == go_first_free) {
        go_first_free = page + 1;
      }
      return start;
    }
  }
  return 0;
}

static GoSpan *go_new_span(int32_t class, int64_t size, int32_t pages, bool plain) {
  uint32_t page = go_find_pages(pages);
  if (!page) {
    go_grow_heap(pages);
    page = go_find_pages(pages);
  }
  GoSpan *span = go_spare_spans;
  if (span) {
    go_spare_spans = span->next;
  } else {
    span = go_table(1, sizeof *span);
  }
  span->next = 0;
  span->start = page << GO_PAGE_BITS;
  span->size = (uint32_t)size;
  span->pages = pages;
  span->count = class ? GO_PAGE / (int32_t)size : 1;
  span->reciprocal = class ? UINT32_MAX / (uint32_t)size + 1 : 0;
  span->swept = 0;
  span->class = (uint8_t)class;
  span->plain = plain;
  span->fresh = true;
  span->survivors = false;
  memset(span->marks, 0, sizeof span->marks);
  for (int32_t i = 0; i < pages; i++) {
    span->fresh = span->fresh && go_page_state[page + (uint32_t)i] == GO_PAGE_FRESH;
    go_page_state[page + (uint32_t)i] = GO_PAGE_USED;
    go_pages[page + (uint32_t)i] = span;
  }
  return span;
}

static inline bool go_marked(const GoSpan *span, int32_t i) {
  return span->marks[i >> 5] >> (i & 31) & 1;
}

/* Generated: marks what the variables of packages hold. */
static void go_mark_globals(void);

/* Marks the object that AT points into. */
static void go_mark(uintptr_t address) {
#ifndef GO_ON_ZX
  if (address - GO_HEAP_BASE > UINT32_MAX) {
    return;
  }
#endif
  uint32_t at = (uint32_t)(address - GO_HEAP_BASE);
  GoSpan *span = go_pages[at >> GO_PAGE_BITS];
  if (!span) {
    return;
  }
  uint32_t i = 0;
  if (span->reciprocal) {
    i = (uint32_t)((uint64_t)(at - span->start) * span->reciprocal >> 32);
    if (i >= (uint32_t)span->count) {
      return;
    }
  }
  uint32_t bit = 1u << (i & 31), marks = span->marks[i >> 5];
  if (marks & bit) {
    return;
  }
  span->marks[i >> 5] = marks | bit;
  if (span->plain) {
    return;
  }
  if (go_marking_count == go_marking_room) {
    go_marking_room = go_marking_room ? go_marking_room * 2 : 1024;
    go_marking = realloc(go_marking, (size_t)go_marking_room * sizeof *go_marking);
    if (!go_marking) {
      go_no_memory();
    }
  }
  go_marking[go_marking_count++] = (GoPiece){span->start + i * span->size, span->size};
}

static void go_mark_range(uintptr_t at, size_t size) {
  const GoRootWord *words = (const GoRootWord *)at;
  uintptr_t low = GO_HEAP_BASE + (go_low_page << GO_PAGE_BITS);
  uintptr_t room = (go_high_page - go_low_page) << GO_PAGE_BITS;
  for (size_t i = 0; i < size / sizeof(*words); i++) {
    if (words[i] - low < room) {
      go_mark(words[i]);
    }
  }
}

static void go_drain_marks(void) {
  while (go_marking_count) {
    GoPiece piece = go_marking[--go_marking_count];
    go_mark_range(GO_HEAP_BASE + piece.at, piece.size);
  }
}

#ifdef GO_HAS_CALLBACKS
static void go_mark_callbacks(void);
static void go_start_callbacks(void);
#endif

#ifdef GO_HAS_EVENTS
static void go_event_heap(void);
#endif

/* Marks what the program can still reach. False when the host does not know. */
static bool go_mark_live(void) {
#ifdef GO_ON_ZX
  static uint32_t *roots;
  static int32_t room;
  uint32_t bounds[2] = {go_low_page << GO_PAGE_BITS, go_high_page << GO_PAGE_BITS};
  int32_t count;
  while ((count = __c_live_words(bounds, roots, (unsigned)room)) > room) {
    free(roots);
    room = count + 256;
    roots = go_table((size_t)room, 4);
  }
  if (count < 0) {
    return false;
  }
  for (int32_t i = 0; i < count; i++) {
    /* An optimizer can keep an address just outside of the object that it steps
       through. */
    go_mark(roots[i]);
    go_mark(roots[i] - 16);
    go_mark(roots[i] + 16);
  }
#else
  go_host_roots();
#endif
  go_mark_globals();
#ifdef GO_HAS_CALLBACKS
  go_mark_callbacks();
#endif
  go_drain_marks();
  return true;
}

static void go_collect(void) {
  if (go_heap_fixed || !go_pages) {
    return;
  }
  go_tiny = (GoRun){0};
  memset(go_runs, 0, sizeof go_runs);
  for (uint32_t page = go_low_page; page < go_high_page; page++) {
    GoSpan *span = go_pages[page];
    if (span) {
      memset(span->marks, 0, sizeof span->marks);
      page += (uint32_t)span->pages - 1;
    }
  }
  if (!go_mark_live()) {
    go_heap_fixed = true;
    memset(go_spans, 0, sizeof go_spans); /* What is not swept stays taken. */
    return;
  }
  memset(go_spans, 0, sizeof go_spans);
#ifdef GO_HAS_PROFILE
  go_profile_sweep();
#endif
  go_first_free = go_low_page;
  go_live = 0;
  go_collections++;
  for (uint32_t page = go_high_page; page-- > go_low_page;) {
    GoSpan *span = go_pages[page];
    if (!span) {
      continue;
    }
    page = span->start >> GO_PAGE_BITS;
    int32_t used = 0;
    for (int32_t i = 0; i < (span->count + 31) >> 5; i++) {
      for (uint32_t marks = span->marks[i]; marks; marks &= marks - 1) {
        used++;
      }
    }
    go_live += used * (int64_t)span->size;
    if (used) {
      span->swept = span->class ? 0 : 1;
      span->fresh = false;
      span->survivors = true;
      if (used < span->count) {
        span->next = go_spans[span->plain][span->class];
        go_spans[span->plain][span->class] = span;
      }
      continue;
    }
    for (int32_t i = 0; i < span->pages; i++) {
      go_pages[page + (uint32_t)i] = 0;
      go_page_state[page + (uint32_t)i] = GO_PAGE_FREE;
    }
    span->next = go_spare_spans;
    go_spare_spans = span;
  }
  go_allocated = 0;
  int64_t more = go_heap_percent < 0 ? INT64_MAX : go_live / 100 * go_heap_percent;
  go_heap_limit = more > GO_HEAP_MINIMUM ? more : GO_HEAP_MINIMUM;
#ifdef GO_HAS_EVENTS
  go_event_heap();
#endif
#ifdef GO_HAS_CALLBACKS
  go_start_callbacks();
#endif
}

/* The next objects in a row that nothing uses. */
static bool go_sweep(GoSpan *span, GoRun *run) {
  int32_t i = span->swept;
  while (span->survivors && i < span->count && go_marked(span, i)) {
    i++;
  }
  if (i == span->count) {
    span->swept = i;
    return false;
  }
  int32_t first = i, slots = GO_RUN / (int32_t)span->size;
  int32_t most = first + (slots ? slots : 1);
  if (!span->survivors) {
    /* Even a recycled page starts with every slot available. It still
     * needs clearing below when its previous contents were not zero. */
    i = most < span->count ? most : span->count;
  } else {
    do {
      i++;
    } while (i < span->count && i < most && !go_marked(span, i));
  }
  span->swept = i;
  run->next = span->start + (uint32_t)first * span->size;
  run->end = span->start + (uint32_t)i * span->size;
  if (!span->fresh) {
    memset(go_address(run->next), 0, run->end - run->next);
  }
  go_allocated += run->end - run->next;
  go_total += run->end - run->next;
  return true;
}

static uint32_t go_refill(int64_t size, bool plain) {
  if (go_allocated >= go_heap_limit) {
    go_collect();
  }
  if (size > GO_MEDIUM) {
    if (size > INT32_MAX) {
      go_no_memory();
    }
    int32_t pages = (int32_t)((size + GO_PAGE - 1) >> GO_PAGE_BITS);
    GoSpan *span = go_new_span(0, (size + 7) & ~(int64_t)7, pages, plain);
    if (!span->fresh) {
      memset(go_address(span->start), 0, span->size);
    }
    go_allocated += span->size;
    go_total += span->size;
    return span->start;
  }
  int32_t class = plain && size > 0 && size < 8 ? GO_TINY : go_class(size);
  uint32_t rounded = class == GO_TINY       ? 16
                     : class > GO_SMALL / 8 ? go_medium[class - GO_SMALL / 8 - 1]
                                            : (uint32_t)class * 8;
  GoRun *run = &go_runs[plain][class];
  if (run->next + rounded > run->end) {
    GoSpan **spans = &go_spans[plain][class];
    while (*spans && !go_sweep(*spans, run)) {
      *spans = (*spans)->next;
    }
    if (!*spans) {
      *spans = go_new_span(class, rounded, 1, plain);
      go_sweep(*spans, run);
    }
  }
  uint32_t at = run->next;
  run->next = at + rounded;
  return at;
}

/* Keep the offset until the caller consumes it. Spilled host addresses in
 * the allocator's retired stack frames can otherwise look like live roots. */
static inline uint32_t go_block(int64_t size, bool plain) {
  if ((uint64_t)size - 1 < GO_SMALL) {
    uint32_t class = (uint32_t)(size + 7) >> 3;
    GoRun *run = &go_runs[plain][class];
    uint32_t at = run->next, next = at + class * 8;
    if (next <= run->end) {
      run->next = next;
      return at;
    }
  }
  return go_refill(size, plain);
}

/* Pack tiny pointer-free allocations on their natural alignment. Interior
 * pointers retain the whole block, and profiling counts it exactly once.
 * Drop any unused tail at collection, before a span can be reclaimed. */
static inline uint32_t go_take_offset(int64_t size, bool plain) {
  uint32_t offset;
  if (plain && (uint64_t)size - 1 < 7) {
    uint32_t bytes = (uint32_t)size, mask = (bytes & -bytes) - 1;
    offset = (go_tiny.next + mask) & ~mask;
    if (offset + bytes <= go_tiny.end) {
      go_tiny.next = offset + bytes;
      return offset;
    }
    /* A swept run already owns its blocks and accounts for their bytes. */
    GoRun *run = &go_runs[true][GO_TINY];
    offset = run->next;
    if (offset < run->end) {
      run->next = offset + 16;
    } else {
      offset = go_refill(size, true);
    }
    go_tiny = (GoRun){offset + bytes, offset + 16};
  } else {
    offset = go_block(size, plain);
  }
#ifdef GO_HAS_PROFILE
  /* Test the sampling interval here so ordinary allocations need neither
   * a function call nor space for a stack trace. Count a tiny block once. */
  static int64_t previous;
  static double remaining;
  int64_t rate = GO_PROFILE_RATE;
  if (rate != previous) {
    previous = rate;
    remaining = rate > 1 ? go_profile_distance(rate) : 0;
  }
  if (rate > 0 && go_top) {
    uint32_t bytes = go_pages[offset >> GO_PAGE_BITS]->size;
    if (rate == 1 || (remaining -= bytes) <= 0) {
      if (rate > 1) {
        remaining = go_profile_distance(rate);
      }
      go_profile_alloc(offset, bytes);
    }
  }
#endif
  return offset;
}

static inline void *go_take(int64_t size, bool plain) {
  return go_address(go_take_offset(size, plain));
}
