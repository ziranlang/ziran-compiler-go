/* Go owns driver values. SQLite owns connections and prepared statements. */
#include <sqlite3.h>

static GoString go_sqlite_copy(const void *data, int64_t n) {
  uint8_t *p = go_new_plain(n);
  go_copy(p, data, n);
  return (GoString){p, n};
}

static GoString go_sqlite_string(const char *s) {
  return go_sqlite_copy(s, s ? strlen(s) : 0);
}

static int64_t gort_github_com_mattn_go_sqlite3_openDB(GoString name, bool readOnly,
                                                       bool create, int64_t timeout,
                                                       uint64_t *out) {
  sqlite3 *db = NULL;
  int flags = readOnly ? SQLITE_OPEN_READONLY : SQLITE_OPEN_READWRITE;
  if (create) {
    flags |= SQLITE_OPEN_CREATE;
  }
  int rc = sqlite3_open_v2(go_c_path(name), &db,
                           flags | SQLITE_OPEN_FULLMUTEX | SQLITE_OPEN_NOFOLLOW, NULL);
  *out = (uintptr_t)db;
  return rc ? rc : sqlite3_busy_timeout(db, timeout);
}

static int64_t gort_github_com_mattn_go_sqlite3_systemErrno(uint64_t h) {
  return sqlite3_system_errno((sqlite3 *)(uintptr_t)h);
}

static int64_t gort_github_com_mattn_go_sqlite3_prepare(uint64_t h, GoString query,
                                                        uint64_t *out, int64_t *used) {
  sqlite3_stmt *stmt = NULL;
  const char *sql = go_c_path(query), *tail = NULL;
  int rc = sqlite3_prepare_v2((sqlite3 *)(uintptr_t)h, sql, -1, &stmt, &tail);
  *out = (uintptr_t)stmt;
  *used = tail ? tail - sql : 0;
  return rc;
}

static int64_t gort_github_com_mattn_go_sqlite3_bindData(uint64_t h, int64_t i,
                                                         GoString value, bool blob) {
  sqlite3_stmt *s = (sqlite3_stmt *)(uintptr_t)h;
  const char *p = value.n ? (const char *)value.p : "";
  if (value.n > 2147483647) {
    return SQLITE_TOOBIG;
  }
  return blob ? sqlite3_bind_blob(s, i, p, value.n, SQLITE_TRANSIENT)
              : sqlite3_bind_text(s, i, p, value.n, SQLITE_TRANSIENT);
}

static GoString gort_github_com_mattn_go_sqlite3_columnData(uint64_t h, int64_t i,
                                                            bool blob) {
  sqlite3_stmt *s = (sqlite3_stmt *)(uintptr_t)h;
  const void *p = blob ? sqlite3_column_blob(s, i) : sqlite3_column_text(s, i);
  return go_sqlite_copy(p, sqlite3_column_bytes(s, i));
}

static int64_t gort_github_com_mattn_go_sqlite3_closeDB(uint64_t h) {
  return sqlite3_close_v2((sqlite3 *)(uintptr_t)h);
}

static GoString gort_github_com_mattn_go_sqlite3_message(uint64_t h) {
  return go_sqlite_string(sqlite3_errmsg((sqlite3 *)(uintptr_t)h));
}

static int64_t gort_github_com_mattn_go_sqlite3_extended(uint64_t h) {
  return sqlite3_extended_errcode((sqlite3 *)(uintptr_t)h);
}

static int64_t gort_github_com_mattn_go_sqlite3_changed(uint64_t h) {
  return sqlite3_changes64((sqlite3 *)(uintptr_t)h);
}

static int64_t gort_github_com_mattn_go_sqlite3_inserted(uint64_t h) {
  return sqlite3_last_insert_rowid((sqlite3 *)(uintptr_t)h);
}

static int64_t gort_github_com_mattn_go_sqlite3_finalize(uint64_t h) {
  return sqlite3_finalize((sqlite3_stmt *)(uintptr_t)h);
}

static int64_t gort_github_com_mattn_go_sqlite3_reset(uint64_t h) {
  return sqlite3_reset((sqlite3_stmt *)(uintptr_t)h);
}

static int64_t gort_github_com_mattn_go_sqlite3_clearBindings(uint64_t h) {
  return sqlite3_clear_bindings((sqlite3_stmt *)(uintptr_t)h);
}

static int64_t gort_github_com_mattn_go_sqlite3_paramCount(uint64_t h) {
  return sqlite3_bind_parameter_count((sqlite3_stmt *)(uintptr_t)h);
}

static int64_t gort_github_com_mattn_go_sqlite3_step(uint64_t h) {
  return sqlite3_step((sqlite3_stmt *)(uintptr_t)h);
}

static int64_t gort_github_com_mattn_go_sqlite3_columnCount(uint64_t h) {
  return sqlite3_column_count((sqlite3_stmt *)(uintptr_t)h);
}

static GoString gort_github_com_mattn_go_sqlite3_columnName(uint64_t h, int64_t i) {
  return go_sqlite_string(sqlite3_column_name((sqlite3_stmt *)(uintptr_t)h, i));
}

static int64_t gort_github_com_mattn_go_sqlite3_columnType(uint64_t h, int64_t i) {
  return sqlite3_column_type((sqlite3_stmt *)(uintptr_t)h, i);
}

static int64_t gort_github_com_mattn_go_sqlite3_columnInt(uint64_t h, int64_t i) {
  return sqlite3_column_int64((sqlite3_stmt *)(uintptr_t)h, i);
}

static double gort_github_com_mattn_go_sqlite3_columnFloat(uint64_t h, int64_t i) {
  return sqlite3_column_double((sqlite3_stmt *)(uintptr_t)h, i);
}

static int64_t gort_github_com_mattn_go_sqlite3_bindNull(uint64_t h, int64_t i) {
  return sqlite3_bind_null((sqlite3_stmt *)(uintptr_t)h, i);
}

static int64_t gort_github_com_mattn_go_sqlite3_bindInt(uint64_t h, int64_t i,
                                                        int64_t value) {
  return sqlite3_bind_int64((sqlite3_stmt *)(uintptr_t)h, i, value);
}

static int64_t gort_github_com_mattn_go_sqlite3_bindFloat(uint64_t h, int64_t i,
                                                          double value) {
  return sqlite3_bind_double((sqlite3_stmt *)(uintptr_t)h, i, value);
}
