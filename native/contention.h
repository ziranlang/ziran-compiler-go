/* A blocking profile charges the waiter. A mutex profile charges the
 * goroutine releasing it. Stop the clock at wakeup, before run queue time. */
static uint64_t go_random(void);
static int64_t go_block_rate, go_mutex_fraction;

static void gort_runtime_SetBlockProfileRate(int64_t rate) {
  go_block_rate = rate > 0 ? rate : 0;
}

static int64_t gort_runtime_SetMutexProfileFraction(int64_t rate) {
  int64_t previous = go_mutex_fraction;
  if (rate >= 0) {
    go_mutex_fraction = rate;
  }
  return previous;
}

typedef struct {
  int64_t count, cycles;
  uint64_t pcs[32];
} GoContentionRecord;

typedef struct GoContention {
  struct GoContention *next;
  GoContentionRecord record;
  double samples;
} GoContention;

static GoContention *go_contention[2][256];
static int64_t go_contention_count[2];

static void go_contention_add(bool mutex, GoTrace *trace, double count,
                              int64_t cycles) {
  if (!trace) {
    return;
  }
  uint64_t pcs[32] = {0};
  uint64_t hash = 0;
  for (size_t i = 0; trace && i < 32; i++, trace = trace->outer) {
    pcs[i] = trace->pc + 1;
    hash = go_mix(hash ^ pcs[i]);
  }
  GoContention **head = &go_contention[mutex][hash & 255];
  GoContention *s = *head;
  while (s && memcmp(s->record.pcs, pcs, sizeof pcs)) {
    s = s->next;
  }
  if (!s) {
    s = go_table(1, sizeof *s);
    memcpy(s->record.pcs, pcs, sizeof pcs);
    s->next = *head;
    *head = s;
    go_contention_count[mutex]++;
  }
  s->samples += count;
  s->record.count = s->samples >= (double)INT64_MAX ? INT64_MAX : (int64_t)s->samples;
  s->record.cycles =
      cycles > INT64_MAX - s->record.cycles ? INT64_MAX : s->record.cycles + cycles;
}

static void go_block_start(bool mutex) {
  if (go_block_rate || (mutex && go_mutex_fraction)) {
    go_current->blocked_at = go_clock(CLOCK_MONOTONIC);
    go_current->waiting_mutex = mutex;
  }
}

static void go_block_end(GoRoutine *g) {
  if (!g->blocked_at) {
    return;
  }
  int64_t ns = go_clock(CLOCK_MONOTONIC) - g->blocked_at;
  g->blocked_at = 0;
  if (ns <= 0) {
    ns = 1;
  }
  /* Weight short waits by the reciprocal of their inclusion probability. */
  if (go_block_rate > 0) {
    if (ns >= go_block_rate) {
      go_contention_add(false, g->trace, 1, ns);
    } else if (go_random() % (uint64_t)go_block_rate < (uint64_t)ns) {
      go_contention_add(false, g->trace, (double)go_block_rate / ns, go_block_rate);
    }
  }
  int64_t fraction = go_mutex_fraction;
  if (g->waiting_mutex && fraction &&
      (fraction == 1 || go_random() % (uint64_t)fraction == 0)) {
    go_contention_add(true, go_top, (double)fraction,
                      ns > INT64_MAX / fraction ? INT64_MAX : ns * fraction);
  }
}

static int64_t gort_runtime_readContention(void *out, int64_t room, bool mutex) {
  int64_t count = go_contention_count[mutex];
  if (room >= count && count) {
    size_t n = 0;
    for (size_t i = 0; i < 256; i++) {
      for (GoContention *s = go_contention[mutex][i]; s; s = s->next) {
        memcpy((uint8_t *)out + n * sizeof s->record, &s->record, sizeof s->record);
        n++;
      }
    }
  }
  return count;
}
