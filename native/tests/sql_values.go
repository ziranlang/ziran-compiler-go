// Exercise database/sql conversions without opening a database connection.
package main

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"time"
)

func value(v driver.Value, err error) { fmt.Printf("%T %v %v\n", v, v, err) }

func main() {
	var text sql.NullString
	var boolean sql.NullBool
	var octet sql.NullByte
	var small sql.NullInt16
	var medium sql.NullInt32
	var large sql.NullInt64
	var real sql.NullFloat64
	var stamp sql.NullTime
	var generic sql.Null[int32]
	for _, empty := range []bool{false, true} {
		input := func(v any) any {
			if empty {
				return nil
			}
			return v
		}
		fmt.Println(text.Scan(input([]byte("text"))), boolean.Scan(input("true")), octet.Scan(input(int64(255))))
		fmt.Println(small.Scan(input("-32768")), medium.Scan(input([]byte("2147483647"))), large.Scan(input("9223372036854775807")))
		fmt.Println(real.Scan(input("1.25")), stamp.Scan(input(time.Unix(1234, 5678).UTC())), generic.Scan(input("37")))
		value(text.Value())
		value(boolean.Value())
		value(octet.Value())
		value(small.Value())
		value(medium.Value())
		value(large.Value())
		value(real.Value())
		value(stamp.Value())
		value(generic.Value())
	}
	fmt.Println(octet.Scan("256") != nil, small.Scan("-32769") != nil, boolean.Scan("unknown") != nil)
	var number *int
	var ctx driver.ScanContext
	fmt.Println(sql.ConvertAssign(ctx, &number, "42"), *number)
	fmt.Println(sql.ConvertAssign(ctx, &number, nil), number == nil)
	source := []byte("original")
	var result []byte
	err := sql.ConvertAssign(ctx, &result, source)
	source[0] = '!'
	fmt.Println(string(result), err, sql.ConvertAssign(ctx, nil, nil) != nil)
	for _, level := range []sql.IsolationLevel{sql.LevelDefault, sql.LevelReadCommitted, sql.LevelSerializable, 99} {
		fmt.Println(level.String())
	}
	arg := sql.Named("row", int64(5))
	fmt.Println(arg.Name, arg.Value, sql.Drivers())
	db, err := sql.Open("missing-driver", "")
	fmt.Println(db == nil, err != nil)
}
