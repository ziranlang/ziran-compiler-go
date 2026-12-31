// Package sqlite3 adapts database/sql to the SDK's SQLite statement provider.
package sqlite3

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"time"
)

func init() { sql.Register("sqlite3", &SQLiteDriver{}) }

type SQLiteDriver struct {
	Extensions  []string
	ConnectHook func(*SQLiteConn) error
}

type SQLiteConn struct{ db uintptr }

type SQLiteStmt struct {
	conn   *SQLiteConn
	handle uintptr
}

type SQLiteRows struct{ stmt *SQLiteStmt }

type SQLiteTx struct{ conn *SQLiteConn }

type SQLiteResult struct{ id, changes int64 }

type ErrNo int
type ErrNoExtended int

const ErrBusy ErrNo = 5
const ErrConstraint ErrNo = 19

type Error struct {
	Code         ErrNo
	ExtendedCode ErrNoExtended
	text         string
}

func (e Error) Error() string { return e.text }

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
	return Error{ErrNo(code & 255), ErrNoExtended(code), message(c.db)}
}

func (d *SQLiteDriver) Open(name string) (driver.Conn, error) {
	if name != ":memory:" {
		return nil, errors.New("sqlite3: only :memory: connections are supported")
	}
	if len(d.Extensions) != 0 {
		return nil, errors.New("sqlite3: extensions are unsupported")
	}
	c := &SQLiteConn{}
	rc := openDB(name, &c.db)
	if err := c.failure(rc); err != nil {
		c.Close()
		return nil, err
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
	if err := c.failure(closeDB(c.db)); err != nil {
		return err
	}
	c.db = 0
	return nil
}

func (c *SQLiteConn) Prepare(query string) (driver.Stmt, error) {
	if c.db == 0 {
		return nil, driver.ErrBadConn
	}
	if strings.IndexByte(query, 0) >= 0 {
		return nil, errors.New("sqlite3: NUL in statement")
	}
	s := &SQLiteStmt{conn: c}
	var used int
	if err := c.failure(prepare(c.db, query, &s.handle, &used)); err != nil {
		return nil, err
	}
	if s.handle == 0 {
		return nil, errors.New("sqlite3: empty statement")
	}
	if strings.TrimSpace(query[used:]) != "" {
		s.Close()
		return nil, errors.New("sqlite3: multiple statements are unsupported")
	}
	return s, nil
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
	return s.conn.failure(finalize(h))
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
