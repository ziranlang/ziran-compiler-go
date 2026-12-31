package sqlite3

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Resolve driver options before opening anything. File access goes through the
// provider's checked absolute-path API, never an unchecked host URI.
type options struct {
	path               string
	readOnly, create   bool
	timeout, cacheSize int
	pragmas            []string
}

func parseOptions(dsn string) (options, error) {
	var o options
	path, query, _ := strings.Cut(dsn, "?")
	params, err := url.ParseQuery(query)
	if err != nil {
		return o, err
	}
	uri := strings.HasPrefix(path, "file:")
	if uri {
		path, err = url.PathUnescape(strings.TrimPrefix(path, "file:"))
		if err != nil {
			return o, err
		}
		if strings.HasPrefix(path, "//") && !strings.HasPrefix(path, "///") {
			return o, errors.New("sqlite3: unsupported file authority")
		}
		if strings.HasPrefix(path, "///") {
			path = path[2:]
		}
	}
	if strings.IndexByte(path, 0) >= 0 || (path != ":memory:" && !strings.HasPrefix(path, "/")) {
		return o, errors.New("sqlite3: expected :memory: or an absolute database path")
	}
	o.path = path
	o.create = true
	if uri {
		switch params.Get("mode") {
		case "", "rwc":
		case "ro":
			o.readOnly = true
			o.create = false
		case "rw":
			o.create = false
		default:
			return o, errors.New("sqlite3: unsupported file mode")
		}
	}
	for key := range params {
		switch key {
		case "mode", "_busy_timeout", "_timeout", "_stmt_cache_size", "_foreign_keys", "_fk", "_recursive_triggers", "_rt", "_query_only":
		default:
			return o, fmt.Errorf("sqlite3: unsupported option %q", key)
		}
	}
	value := func(key, alias string) string {
		if alias != "" && params.Has(alias) {
			return params.Get(alias)
		}
		return params.Get(key)
	}
	o.timeout = 5000
	if v := value("_busy_timeout", "_timeout"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return o, fmt.Errorf("Invalid _busy_timeout: %v: %v", v, err)
		}
		if n < 0 || n > 2147483647 {
			n = 0
		}
		o.timeout = int(n)
	}
	if v := params.Get("_stmt_cache_size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return o, fmt.Errorf("Invalid _stmt_cache_size: %v: %v", v, err)
		}
		if n < 0 {
			return o, fmt.Errorf("Invalid _stmt_cache_size: %v, expecting non-negative integer", v)
		}
		o.cacheSize = n
	}
	for _, option := range []struct{ key, alias string }{{"_foreign_keys", "_fk"}, {"_query_only", ""}, {"_recursive_triggers", "_rt"}} {
		v := value(option.key, option.alias)
		if v == "" {
			continue
		}
		var setting string
		switch strings.ToLower(v) {
		case "1", "true", "yes", "on":
			setting = "1"
		case "0", "false", "no", "off":
			setting = "0"
		default:
			return o, fmt.Errorf("Invalid %s: %v, expecting boolean value of '0 1 false true no yes off on'", option.key, v)
		}
		o.pragmas = append(o.pragmas, "PRAGMA "+option.key[1:]+"="+setting)
	}
	return o, nil
}
