// Run the writer and reader in separate processes, exchanging files with Go.
package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"

	"github.com/mattn/go-sqlite3"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func report(err error) {
	if err == nil {
		panic("expected error")
	}
	var e sqlite3.Error
	if errors.As(err, &e) {
		fmt.Println(int(e.Code), int(e.ExtendedCode), int(e.SystemErrno), e.Error())
	} else {
		fmt.Println(err)
	}
}

func open(name string) *sql.DB {
	db, err := sql.Open("sqlite3", name)
	check(err)
	db.SetMaxOpenConns(1)
	return db
}

func exec(db *sql.DB, query string, args ...any) { _, err := db.Exec(query, args...); check(err) }

func main() {
	root := os.Getenv("SQLITE_TEST_DIR")
	if root == "" {
		panic("missing private test directory")
	}
	path := root + "/store.db"
	if os.Getenv("SQLITE_TEST_WRITE") == "1" {
		db := open(path + "?_busy_timeout=5000&_foreign_keys=on&_recursive_triggers=on&_stmt_cache_size=512")
		for _, key := range []string{"busy_timeout", "foreign_keys", "recursive_triggers"} {
			var n int
			check(db.QueryRow("PRAGMA " + key).Scan(&n))
			fmt.Println(key, n)
		}
		exec(db, "CREATE TABLE parent(id INTEGER PRIMARY KEY)")
		exec(db, "CREATE TABLE item(ref INTEGER REFERENCES parent, label TEXT UNIQUE)")
		exec(db, "INSERT INTO parent VALUES(1)")
		const insert = "INSERT INTO item VALUES(?,?)"
		_, err := db.Exec(insert, 2, "orphan")
		report(err)
		for _, label := range []string{"first", "second", "third"} {
			exec(db, insert, 1, label)
		}
		tx, err := db.Begin()
		check(err)
		_, err = tx.Exec(insert, 1, "rolled back")
		check(err)
		check(tx.Rollback())
		other := open("file:" + path + "?mode=rw&_timeout=0")
		exec(db, "BEGIN IMMEDIATE")
		_, err = other.Exec(insert, 1, "locked")
		report(err)
		exec(db, "ROLLBACK")
		check(other.Close())
		check(db.Close())
		return
	}
	db := open("file:" + path + "?mode=ro&_query_only=1")
	var labels string
	check(db.QueryRow("SELECT group_concat(label, ',') FROM (SELECT label FROM item ORDER BY rowid)").Scan(&labels))
	fmt.Println(labels)
	_, err := db.Exec("DELETE FROM item")
	report(err)
	check(db.Close())
	for _, dsn := range []string{"file:" + root + "/missing.db?mode=ro", "file:" + root + "/missing.db?mode=rw", root + "/missing/child.db", path + "?_foreign_keys=invalid", path + "?_stmt_cache_size=-1", path + "?_busy_timeout=bad"} {
		db := open(dsn)
		report(db.Ping())
		check(db.Close())
	}
}
