/* Allocation samples are weak references. The tables live outside the Go heap
 * and never allocate Go memory, including while reading the profile. */
static int64_t go_profile_rate(void);

enum { GO_PROFILE_BUCKETS = 1024 };

/* Matches runtime.MemProfileRecord, including the 64-bit portable return PCs. */
typedef struct {
  int64_t allocated, freed, objects, released;
  uint64_t pcs[32];
} GoMemRecord;

typedef struct GoProfileSite {
  struct GoProfileSite *next;
  uint32_t size;
  int64_t pending;
  GoMemRecord record;
} GoProfileSite;

typedef struct {
  uint32_t offset;
  GoMemRecord *record;
} GoSample;

static GoProfileSite *go_profiles[GO_PROFILE_BUCKETS];
static GoSample *go_samples;
static size_t go_sample_count, go_sample_capacity;

/* A Poisson process over allocated bytes samples a block of size s with
 * probability 1 - exp(-s/rate). Count a block at most once, even if it
 * contains several events. The next distance is independent of the past. */
static double go_profile_distance(int64_t rate) {
  double u = ((double)(go_random() >> 12) + 0.5) / 4503599627370496.0;
  return -log(u) * (double)rate;
}

static void go_profile_alloc(uint32_t offset) {
  static int64_t previous;
  static double remaining;
  int64_t rate = go_profile_rate();
  if (rate != previous) {
    previous = rate;
    remaining = rate > 1 ? go_profile_distance(rate) : 0;
  }
  if (rate <= 0 || !go_top) {
    return;
  }
  uint32_t size = go_pages[offset >> GO_PAGE_BITS]->size;
  if (rate > 1) {
    remaining -= size;
    if (remaining > 0) {
      return;
    }
    remaining = go_profile_distance(rate);
  }
  uint64_t pcs[32] = {0};
  int64_t n = gort_runtime_tracePCs(0, pcs, 32);
  uint64_t hash = size;
  for (int64_t i = 0; i < n; i++) {
    hash = go_mix(hash ^ pcs[i]);
  }
  GoProfileSite **head = &go_profiles[hash & (GO_PROFILE_BUCKETS - 1)];
  GoProfileSite *site = *head;
  while (site && (site->size != size || memcmp(site->record.pcs, pcs, sizeof pcs))) {
    site = site->next;
  }
  if (!site) {
    site = go_table(1, sizeof *site);
    site->size = size;
    memcpy(site->record.pcs, pcs, sizeof pcs);
    site->next = *head;
    *head = site;
  }
  if (go_sample_count == go_sample_capacity) {
    if (go_sample_capacity > SIZE_MAX / sizeof *go_samples / 2) {
      go_no_memory();
    }
    go_sample_capacity = go_sample_capacity ? 2 * go_sample_capacity : 256;
    go_samples = realloc(go_samples, go_sample_capacity * sizeof *go_samples);
    if (!go_samples) {
      go_no_memory();
    }
  }
  /* After the first GC expose only blocks that have had a chance to be
   * collected. In particular, reading a profile must not profile its own
   * output buffer as live data for the preceding cycle. */
  if (go_collections) {
    site->pending++;
  } else {
    site->record.allocated += size;
    site->record.objects++;
  }
  go_samples[go_sample_count++] = (GoSample){offset, &site->record};
}

/* The finalizer queue has been marked. No span has been recycled yet. */
static void go_profile_sweep(void) {
  size_t kept = 0;
  for (size_t i = 0; i < go_sample_count; i++) {
    GoSample sample = go_samples[i];
    GoSpan *span = go_pages[sample.offset >> GO_PAGE_BITS];
    if (go_marked(span, (sample.offset - span->start) / span->size)) {
      go_samples[kept++] = sample;
    } else {
      sample.record->freed += span->size;
      sample.record->released++;
    }
  }
  go_sample_count = kept;
  for (int i = 0; i < GO_PROFILE_BUCKETS; i++) {
    for (GoProfileSite *s = go_profiles[i]; s; s = s->next) {
      s->record.allocated += s->pending * s->size;
      s->record.objects += s->pending;
      s->pending = 0;
    }
  }
}

/* Count first so an undersized destination is left untouched. The cooperative
 * scheduler cannot switch or trigger a collection during either pass. */
static int64_t gort_runtime_readProfile(void *out, int64_t room, bool all) {
  for (int pass = 0; pass < 2; pass++) {
    int64_t n = 0;
    for (int i = 0; i < GO_PROFILE_BUCKETS; i++) {
      for (GoProfileSite *s = go_profiles[i]; s; s = s->next) {
        GoMemRecord *r = &s->record;
        if (r->objects && (all || r->objects != r->released)) {
          if (pass) {
            memcpy((uint8_t *)out + n * sizeof *r, r, sizeof *r);
          }
          n++;
        }
      }
    }
    if (pass || n > room) {
      return n;
    }
  }
  return 0;
}
