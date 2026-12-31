/* The portable scheduler runs on one thread. Sample its CPU clock at Go
 * function entries, loops and labels. Sleeping and waiting for
 * I/O do not advance that clock. Never allocate in the sampling path. */
static void go_park(const void *key);
static void go_wake(const void *key, bool all);

static struct {
  uint64_t period, next, lost;
  unsigned ticks;
  size_t n, count;
  uint64_t data[16384];
  void *tags[1024];
} go_cpu;

static uint64_t go_cpu_time(void) {
  struct timespec t;
  if (clock_gettime(CLOCK_THREAD_CPUTIME_ID, &t) != 0) {
    go_fatal("runtime: thread CPU clock unavailable");
  }
  return (uint64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}

static void gort_runtime_SetCPUProfileRate(int64_t hz) {
  if (hz <= 0) {
    if (go_cpu.period) {
      go_cpu.period = 0;
      go_wake(&go_cpu, false);
    }
    return;
  }
  if (go_cpu.period || go_cpu.n) {
    fputs("runtime: cannot set cpu profile rate until previous profile has finished.\n",
          stderr);
    return;
  }
  if (hz > 1000000) {
    hz = 1000000;
  }
  go_cpu.period = 1000000000 / (uint64_t)hz;
  go_cpu.next = go_cpu_time() + go_cpu.period;
  go_cpu.ticks = 0;
  go_cpu.data[0] = 3;
  go_cpu.data[1] = 0;
  go_cpu.data[2] = hz;
  go_cpu.tags[0] = NULL;
  go_cpu.n = 3;
  go_cpu.count = 1;
}

/* Most programs that link the profiler never start it. Keep the disabled
 * path at the trace site so the interpreter can skip the call entirely. */
#define go_cpu_poll()                                                                  \
  do {                                                                                 \
    if (go_cpu.period) {                                                               \
      go_cpu_sample();                                                                 \
    }                                                                                  \
  } while (0)

static void go_cpu_sample(void) {
  /* Each check now covers multiple statements between control transfers. */
  if (++go_cpu.ticks & 63) {
    return;
  }
  uint64_t now = go_cpu_time();
  if (now < go_cpu.next) {
    return;
  }
  uint64_t count = 1 + (now - go_cpu.next) / go_cpu.period;
  go_cpu.next += count * go_cpu.period;
  /* Reserve space for one lost-samples record after the last complete stack. */
  if (go_cpu.n + 3 + 64 + 4 > sizeof go_cpu.data / sizeof *go_cpu.data ||
      go_cpu.count + 2 > sizeof go_cpu.tags / sizeof *go_cpu.tags) {
    go_cpu.lost += count;
    return;
  }
  uint64_t *entry = go_cpu.data + go_cpu.n;
  entry[0] = 3 + gort_runtime_tracePCs(0, entry + 3, 64);
  entry[1] = now;
  entry[2] = count;
  go_cpu.tags[go_cpu.count++] = go_current->labels;
  if (!go_cpu.n) {
    go_wake(&go_cpu, false);
  }
  go_cpu.n += entry[0];
}

/* Transfer complete records and their labels to the Go profile writer. The
 * writer may yield or trigger GC before it finishes encoding this batch. */
static bool gort_runtime_pprof_readCPU(uint64_t **words, int64_t *n, void ***labels,
                                       int64_t *count) {
  while (!go_cpu.n && go_cpu.period) {
    go_park(&go_cpu);
  }
  if (go_cpu.lost) {
    uint64_t lost[] = {4, 0, 0, go_cpu.lost};
    memcpy(go_cpu.data + go_cpu.n, lost, sizeof lost);
    go_cpu.n += 4;
    go_cpu.tags[go_cpu.count++] = NULL;
    go_cpu.lost = 0;
  }
  *n = go_cpu.n;
  *count = go_cpu.count;
  if (go_cpu.n) {
    size_t bytes = go_cpu.n * sizeof *go_cpu.data;
    size_t tagbytes = go_cpu.count * sizeof *go_cpu.tags;
    *words = go_new_plain(bytes);
    memcpy(*words, go_cpu.data, bytes);
    *labels = go_new(tagbytes);
    memcpy(*labels, go_cpu.tags, tagbytes);
    go_cpu.n = go_cpu.count = 0;
  }
  return !go_cpu.period;
}
