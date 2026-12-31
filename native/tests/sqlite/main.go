// Compare database/sql behavior with the cgo-backed upstream driver.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/mattn/go-sqlite3"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	db, err := sql.Open("sqlite3", ":memory:")
	check(err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec("CREATE TABLE items(id INTEGER PRIMARY KEY, label TEXT UNIQUE, data BLOB, n INTEGER, f REAL)")
	check(err)
	s, err := db.Prepare("INSERT INTO items(label,data,n,f) VALUES(?,?,?,?)")
	check(err)
	defer s.Close()
	result, err := s.Exec("a\x00b", []byte{0, 255, 0}, int64(-9223372036854775808), 1.25)
	check(err)
	id, err := result.LastInsertId()
	check(err)
	count, err := result.RowsAffected()
	check(err)
	fmt.Println(id, count)
	_, err = s.Exec("a\x00b", nil, nil, nil)
	var failure sqlite3.Error
	fmt.Println(errors.As(err, &failure), failure.Code == sqlite3.ErrConstraint, int(failure.ExtendedCode))
	_, err = s.Exec("", []byte{}, int64(9223372036854775807), nil)
	check(err)
	_, err = s.Exec(nil, []byte(nil), true, nil)
	check(err)
	tx, err := db.Begin()
	check(err)
	_, err = tx.Exec("DELETE FROM items")
	check(err)
	check(tx.Rollback())
	rows, err := db.Query("SELECT label,data,n,f FROM items ORDER BY id")
	check(err)
	names, err := rows.Columns()
	check(err)
	fmt.Println(names)
	var kept []byte
	for rows.Next() {
		var label sql.NullString
		var data []byte
		var n int64
		var f sql.NullFloat64
		check(rows.Scan(&label, &data, &n, &f))
		fmt.Printf("%q %t %v %t %d %v\n", label.String, label.Valid, data, data == nil, n, f)
		if kept == nil {
			kept = data
		}
	}
	check(rows.Err())
	check(rows.Close())
	fmt.Println(kept)
	_, err = db.Exec(`CREATE TABLE audit(msg TEXT);
 CREATE TRIGGER audit_insert AFTER INSERT ON items BEGIN
 INSERT INTO audit VALUES('a;b'); INSERT INTO audit VALUES(new.label); END;
 INSERT INTO items(label) VALUES(?); INSERT INTO audit VALUES(?);`, "triggered", "last")
	check(err)
	_, err = db.Exec(`INSERT INTO items(label) VALUES('triggered'); DELETE FROM audit;`)
	fmt.Println(err != nil)
	var messages string
	check(db.QueryRow("SELECT group_concat(msg, ',') FROM audit").Scan(&messages))
	fmt.Println(messages)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = db.ExecContext(ctx, "DELETE FROM items")
	fmt.Println(errors.Is(err, context.Canceled))
	check(db.QueryRow("SELECT count(*) FROM items").Scan(&count))
	fmt.Println(count)
}
