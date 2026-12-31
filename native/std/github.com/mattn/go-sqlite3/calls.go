package sqlite3

func openDB(name string, readOnly, create bool, timeout int, out *uintptr) int
func systemErrno(h uintptr) int
func prepare(db uintptr, query string, out *uintptr, used *int) int
func bindData(stmt uintptr, i int, value string, blob bool) int
func columnData(stmt uintptr, i int, blob bool) string
func closeDB(h uintptr) int
func message(h uintptr) string
func extended(h uintptr) int
func changed(h uintptr) int64
func inserted(h uintptr) int64
func finalize(h uintptr) int
func reset(h uintptr) int
func clearBindings(h uintptr) int
func paramCount(h uintptr) int
func step(h uintptr) int
func columnCount(h uintptr) int
func columnName(h uintptr, i int) string
func columnType(h uintptr, i int) int
func columnInt(h uintptr, i int) int64
func columnFloat(h uintptr, i int) float64
func bindNull(h uintptr, i int) int
func bindInt(h uintptr, i int, value int64) int
func bindFloat(h uintptr, i int, value float64) int
