// Package sqlite3 adapts database/sql to the SDK's SQLite statement provider.
package sqlite3

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"syscall"
	"time"
)

func init() { sql.Register("sqlite3", &SQLiteDriver{}) }

type SQLiteDriver struct {
	Extensions  []string
	ConnectHook func(*SQLiteConn) error
}

type SQLiteConn struct {
	db               uintptr
	idle             map[string][]uintptr
	cached, capacity int
}

type SQLiteStmt struct {
	conn   *SQLiteConn
	handle uintptr
	query  string
}

type SQLiteRows struct{ stmt *SQLiteStmt }

type SQLiteTx struct{ conn *SQLiteConn }

type SQLiteResult struct{ id, changes int64 }

type ErrNo int
type ErrNoExtended int

const ErrBusy ErrNo = 5
const ErrReadonly ErrNo = 8
const ErrIoErr ErrNo = 10
const ErrCantOpen ErrNo = 14
const ErrConstraint ErrNo = 19

type Error struct {
	Code         ErrNo
	ExtendedCode ErrNoExtended
	SystemErrno  syscall.Errno
	text         string
}

func (e Error) Error() string {
	if e.SystemErrno != 0 {
		return e.text + ": " + e.SystemErrno.Error()
	}
	return e.text
}

func (c *SQLiteConn) failure(rc int) error {
	if rc == 0 {
		return nil
	}
	if c.db == 0 {
		return errors.New("sqlite3: no database handle")
	}
	code := extended(c.db)
	if code&255 != rc&255 {
		code = rc
	}
	e := Error{Code: ErrNo(code & 255), ExtendedCode: ErrNoExtended(code), text: message(c.db)}
	// SQLite only defines system errno for CANTOPEN and I/O errors other than IOERR_NOMEM.
	if e.Code == ErrCantOpen || (e.Code == ErrIoErr && code != 10|(12<<8)) {
		e.SystemErrno = syscall.Errno(systemErrno(c.db))
	}
	return e
}

func (d *SQLiteDriver) Open(name string) (driver.Conn, error) {
	o, err := parseOptions(name)
	if err != nil {
		return nil, err
	}
	if len(d.Extensions) != 0 {
		return nil, errors.New("sqlite3: extensions are unsupported")
	}
	c := &SQLiteConn{}
	rc := openDB(o.path, o.readOnly, o.create, o.timeout, &c.db)
	if err := c.failure(rc); err != nil {
		c.Close()
		return nil, err
	}
	for _, pragma := range o.pragmas {
		if err := c.command(pragma); err != nil {
			c.Close()
			return nil, err
		}
	}
	if o.cacheSize > 0 {
		c.capacity = o.cacheSize
		c.idle = make(map[string][]uintptr)
	}
	if d.ConnectHook != nil {
		if err := d.ConnectHook(c); err != nil {
			c.Close()
			return nil, err
		}
	}
	return c, nil
}

func (c *SQLiteConn) Close() error {
	if c.db == 0 {
		return nil
	}
	for _, handles := range c.idle {
		for _, h := range handles {
			finalize(h)
		}
	}
	c.idle = nil
	c.cached = 0
	if err := c.failure(closeDB(c.db)); err != nil {
		return err
	}
	c.db = 0
	return nil
}

func (c *SQLiteConn) nextStatement(query string) (*SQLiteStmt, string, error) {
	if c.db == 0 {
		return nil, "", driver.ErrBadConn
	}
	if strings.IndexByte(query, 0) >= 0 {
		return nil, "", errors.New("sqlite3: NUL in statement")
	}
	s := &SQLiteStmt{conn: c}
	if handles := c.idle[query]; len(handles) > 0 {
		last := len(handles) - 1
		s.handle = handles[last]
		s.query = query
		if last == 0 {
			delete(c.idle, query)
		} else {
			c.idle[query] = handles[:last]
		}
		c.cached--
		return s, "", nil
	}
	var used int
	if err := c.failure(prepare(c.db, query, &s.handle, &used)); err != nil {
		return nil, "", err
	}
	tail := strings.TrimSpace(query[used:])
	if s.handle == 0 {
		return nil, tail, nil
	}
	if tail == "" {
		s.query = query
	}
	return s, tail, nil
}

func (c *SQLiteConn) Prepare(query string) (driver.Stmt, error) {
	s, tail, err := c.nextStatement(query)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, errors.New("sqlite3: empty statement")
	}
	if tail != "" {
		s.Close()
		return nil, errors.New("sqlite3: multiple statements in Prepare are unsupported")
	}
	return s, nil
}

// Let SQLite parse each statement after the preceding one has executed.
// Trigger bodies and quoted strings can contain semicolons, and a later
// statement can refer to a table created earlier in the batch.
func (c *SQLiteConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	values := make([]driver.Value, len(args))
	for i, arg := range args {
		if arg.Name != "" {
			return nil, errors.New("sqlite3: named parameters are unsupported")
		}
		values[i] = arg.Value
	}
	var result driver.Result = SQLiteResult{}
	for query != "" {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s, tail, err := c.nextStatement(query)
		if err != nil {
			return nil, err
		}
		if len(tail) >= len(query) {
			if s != nil {
				s.Close()
			}
			return nil, errors.New("sqlite3: parser made no progress")
		}
		query = tail
		if s == nil {
			continue
		}
		n := s.NumInput()
		if n > len(values) {
			s.Close()
			return nil, fmt.Errorf("not enough args to execute query: want %d got %d", n, len(args))
		}
		result, err = s.Exec(values[:n])
		closeErr := s.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		values = values[n:]
	}
	return result, nil
}

func (c *SQLiteConn) command(query string) error {
	s, err := c.Prepare(query)
	if err != nil {
		return err
	}
	defer s.Close()
	_, err = s.Exec(nil)
	return err
}

func (c *SQLiteConn) Begin() (driver.Tx, error) {
	if err := c.command("BEGIN"); err != nil {
		return nil, err
	}
	return &SQLiteTx{c}, nil
}

func (t *SQLiteTx) Commit() error {
	err := t.conn.command("COMMIT")
	if err != nil {
		t.Rollback()
	}
	return err
}

func (t *SQLiteTx) Rollback() error { return t.conn.command("ROLLBACK") }

func (s *SQLiteStmt) Close() error {
	if s.handle == 0 {
		return nil
	}
	h := s.handle
	s.handle = 0
	c := s.conn
	// Never cache partially prepared SQL or retain bindings across borrowers.
	if c.db != 0 && s.query != "" && c.cached < c.capacity && reset(h) == 0 && clearBindings(h) == 0 {
		c.idle[s.query] = append(c.idle[s.query], h)
		c.cached++
		return nil
	}
	return c.failure(finalize(h))
}

func (s *SQLiteStmt) NumInput() int { return paramCount(s.handle) }

func (s *SQLiteStmt) bind(args []driver.Value) error {
	h := s.handle
	if h == 0 {
		return errors.New("sqlite3: closed statement")
	}
	// Reset reports the prior step error, already returned to the caller.
	reset(h)
	if err := s.conn.failure(clearBindings(h)); err != nil {
		return err
	}
	for index, arg := range args {
		i := index + 1
		var rc int
		switch v := arg.(type) {
		case nil:
			rc = bindNull(h, i)
		case int64:
			rc = bindInt(h, i, v)
		case bool:
			var n int64
			if v {
				n = 1
			}
			rc = bindInt(h, i, n)
		case float64:
			rc = bindFloat(h, i, v)
		case string:
			rc = bindData(h, i, v, false)
		case []byte:
			if v == nil {
				rc = bindNull(h, i)
			} else {
				rc = bindData(h, i, string(v), true)
			}
		case time.Time:
			rc = bindData(h, i, v.Format("2006-01-02 15:04:05.999999999-07:00"), false)
		default:
			return errors.New("sqlite3: unsupported bind type")
		}
		if err := s.conn.failure(rc); err != nil {
			return err
		}
	}
	return nil
}

const (
	sqliteRow  = 100
	sqliteDone = 101
)

func (s *SQLiteStmt) Exec(args []driver.Value) (driver.Result, error) {
	if err := s.bind(args); err != nil {
		return nil, err
	}
	defer reset(s.handle)
	for {
		rc := step(s.handle)
		if rc == sqliteDone {
			return SQLiteResult{inserted(s.conn.db), changed(s.conn.db)}, nil
		}
		if rc != sqliteRow {
			return nil, s.conn.failure(rc)
		}
	}
}

func (r SQLiteResult) LastInsertId() (int64, error) { return r.id, nil }

func (r SQLiteResult) RowsAffected() (int64, error) { return r.changes, nil }

func (s *SQLiteStmt) Query(args []driver.Value) (driver.Rows, error) {
	if err := s.bind(args); err != nil {
		return nil, err
	}
	return &SQLiteRows{s}, nil
}

func (r *SQLiteRows) Columns() []string {
	h := r.stmt.handle
	names := make([]string, columnCount(h))
	for i := range names {
		names[i] = columnName(h, i)
	}
	return names
}

func (r *SQLiteRows) Close() error {
	if r.stmt == nil {
		return nil
	}
	s := r.stmt
	r.stmt = nil
	return s.conn.failure(reset(s.handle))
}

func (r *SQLiteRows) Next(dest []driver.Value) error {
	if r.stmt == nil {
		return io.EOF
	}
	h := r.stmt.handle
	rc := step(h)
	if rc == sqliteDone {
		return io.EOF
	}
	if rc != sqliteRow {
		return r.stmt.conn.failure(rc)
	}
	for i := range dest {
		switch columnType(h, i) {
		case 1:
			dest[i] = columnInt(h, i)
		case 2:
			dest[i] = columnFloat(h, i)
		case 3:
			dest[i] = columnData(h, i, false)
		case 4:
			dest[i] = []byte(columnData(h, i, true))
		case 5:
			dest[i] = nil
		default:
			return errors.New("sqlite3: unknown storage class")
		}
	}
	return nil
}
