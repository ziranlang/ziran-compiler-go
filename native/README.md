# Typed Go compiler

`gonative` compiles a Go program to one C99 file for Ziran's C99 path. Go's own
parser and type checker decide what the program means, so integer widths,
value copies, constants, generics and method sets follow the Go specification.
The [dynamic frontend](../parser.c) still handles `.go` sources in the SDK until
this one covers the same library checks.

```sh
go build -o gonative .
./gonative -root . -o app.c main.go      # or a package directory
/path/to/ziran run app.c
```

- `main.go` loads packages with `go list` and type-checks them. Go's standard
  library compiles from the source in the installed toolchain.
- `embed.go` uses the files selected by `go list` for `//go:embed`. Strings,
  writable byte slices and the sorted `embed.FS` directory tree are stored
  in the image before package initialization.
- `types.go`, `gen.go`, `stmt.go`, `expr.go` and `call.go` lower functions on
  demand from `main`. A construct without a lowering is an error only when the
  program can reach it.
- `json.go` emits typed `encoding/json` calls for plain records with string,
  integer, boolean and simple slice fields. Encoding reserves space for the
  minimum output size. Go's `internal/strconv` formats decimal digits directly
  into the output. The compiler derives ASCII escapes from Go's encoder.
  Within one call, consecutive uses of the same immutable string storage and
  length reuse the quoted bytes across buffer growth. Go's `jsonwire` quotes
  non-ASCII strings.
  For a nil slice of records, `json.h` checks compact JSON with the exact
  field order before allocating the result.
  It validates UTF-8 and decodes short escapes and ASCII `\u` sequences
  while scanning. Go's `jsonwire` handles other Unicode escapes, surrogate
  pairs and replacement of invalid UTF-8.
  A destination passed through `any` can reuse a generated decoder when its
  Go type matches exactly. Go's decoder handles other layouts, reused slices
  and error reporting.
- `runtime.h` has maps, strings, interfaces, panics, goroutines, channels and
  timers. Goroutines share one thread: ZX fibers in an image, `ucontext` in a
  host build. `netpoll.h` schedules descriptor waits alongside timers, wakes
  goroutines on close and tracks independent read and write deadlines.
- The Ed25519 verification code in `std/crypto/internal/fips140/edwards25519`
  uses the toolchain's point operations and scalar recoding. A new public
  point uses Go's single-use calculation. A second consecutive verification
  with the same point prepares a 40 KiB table of public multiples for reuse.
  Changing points discards the table. Signing and all key and signature
  validation still use the installed Go implementation.
- `std/` replaces the packages that depend on Go's own runtime, such as
  `runtime`, `sync`, `reflect`, `os` and `syscall`.

ZX and the 64-bit host C comparison builds use a nonmoving mark-and-sweep
heap. ZX requires a host that supplies live roots. Host C scans saved registers
and goroutine stacks conservatively within a 4 GiB virtual heap reservation.
`os` covers standard streams, arguments, user and group IDs, the environment,
file I/O, metadata and directory-relative operations. The Go toolchain's
`internal/poll.FD` connects file deadlines, descriptor callbacks, locking
and close notifications to the C99 poller. Go images start with a
`/tmp` directory. A custom `TMPDIR` must already exist. Programs that reach
time zone lookup embed the Go toolchain's IANA data through `time/tzdata`.
`os.Root` uses the installed Go toolchain's path walker and the C99 descriptor
API. The ZX file space is memory-backed and local to the image. The `net` package
uses `getifaddrs` and `SIOCGIFMTU` to read addresses and look up interfaces by
name or index. The `syscall` package supports
Unix socket pairs, abstract listeners and datagrams, including nonblocking accept,
address queries, reads, writes, options and half-close. The `net` tests exercise
Unix streams, listener deadlines, `ReadMsgUnix`, `WriteMsgUnix` and numeric
address resolution. `net.FileConn`, `net.FileListener` and `net.FilePacketConn`
duplicate Unix socket descriptors. Closing the original file leaves the new
connection or listener usable. The HTTP client and server tests use a Unix
listener with a custom dialer and exercise redirects, forms, connection
reservations, cancellation, proxy requests and shutdown. The TLS test checks
an ephemeral Ed25519 certificate with an isolated root pool and rejects a
mismatched IP address. ZX has no validated FIPS mode.
Requests to change enforcement through Go's runtime hooks fail explicitly.
Direct `syscall.Syscall6` calls
with constant `SYS_RECVMMSG` and `SYS_SENDMMSG` support scatter/gather batches.
On ZX, single messages can carry `SCM_RIGHTS` for files and pipes. Socket and
epoll descriptors cannot be passed. Go can encode and parse `Ucred` values,
but ZX does not deliver credentials. Batched calls reject ancillary buffers
and non-null receive timeouts with `ENOTSUP`.
The `golang.org/x/sys/unix` adapter routes constant `Syscall` traps for
`sendmsg`, `recvmsg` and `munmap` and `Syscall6` traps for `getsockopt`,
`mmap` and `mremap` through those same C99 providers. The standalone module
in `tests/portable-unix` exercises these wrappers with a Unix datagram pair
and an anonymous mapping. Pass that directory to `gonative` as the package.
Other raw traps and dynamic syscall numbers fail at compile time.
On Linux, `os.StartProcess`
uses `posix_spawn` with arguments, environment, working directory and descriptor
actions. `Process.Wait` returns the exit status and resource usage from `wait4`.
`os/signal` relays notifications through the goroutine scheduler. ZX observes
signals raised within the image. The embedding host owns external signals.
Non-nil `SysProcAttr` values are rejected with `ENOTSUP`. Reflection supports method expressions, bound methods, `Value.Call` and
`Value.CallSlice` using the same typed dispatch as ordinary Go closures.
`reflect.MakeFunc` creates callable closures for compiled signatures and
copies arguments into storage the callback can retain.
Programs that inspect callers or stacks get a source map and one frame chain
per goroutine. `runtime.Callers` returns portable return PCs. `CallersFrames`
resolves them to function names and source positions, including `//line`
directives. Stack dumps omit argument values and native machine addresses.
`runtime.MemProfile` groups sampled heap blocks by size and allocation stack.
`runtime.MemProfileRate` defaults to 512 KiB. Set it to one to sample every
block or zero to stop sampling. The collector counts frees after retaining
objects queued for finalization. Pointer-free allocations smaller than eight
bytes can share a 16-byte block. Programs that never read a heap profile omit
the sampling hooks and tables.
`runtime.GoroutineProfile` and `runtime/pprof` capture goroutine stacks and
inherited labels. The `goroutine`, `threadcreate`, `heap`, `allocs`, `block`,
`mutex` and custom profiles support text and compressed protobuf output. Blocking time
ends when the waiter becomes runnable. Mutex profiles attribute that wait to
the unlocking goroutine. The single initial scheduler thread has no Go creator
stack. Goroutine leak profiles remain open.

CPU profiling samples the scheduler thread's CPU clock every 256 instrumented
Go statement boundaries. Each elapsed interval is charged to the observed Go
stack with its current labels. Long runtime or provider calls can shift samples
to the next Go statement. The comparison suite checks the resulting samples
and labels with `go tool pprof`.

`runtime/trace` emits Go 1.26 execution traces with scheduling transitions,
heap metrics, tasks, regions and log entries. The comparison suite reads them
with `go tool trace`. `debug.SetTraceback` selects stack output for unhandled
panics. `debug.SetPanicOnFault` enables recovery from synchronous memory
faults in the calling goroutine, including access to protected mapped pages.

On collecting hosts, `runtime.SetFinalizer` queues unreachable objects for
serial processing on a separate goroutine. `runtime.AddCleanup` callbacks can
be stopped before they are queued. Conservative scanning may keep an object
alive beyond its last use, delaying callbacks. Internet sockets are missing.

```sh
../../../../../ziran run tests/poll_runtime.c  # descriptor and semaphore checks
python3 tests/check.py               # this folder's programs against Go
python3 tests/check.py --zx          # the same programs as ZX images
python3 tests/check.py --zx --collect # force early collections
python3 tests/check.py --go --part 0/8   # Go's own language tests
```

`--go` checks single-file `// run` cases from the toolchain's `test` directory
and its `ken`, `interface`, `typeparam`, `chan` and `fixedbugs` subdirectories
using an unoptimized host C build. `tests/failing.txt` tracks known failures
in this selection. The check fails on any additional failure. This selection
excludes package suites and other directives such as `// errorcheck`.

## Library benchmarks

Run `python3 tests/benchmark.py` on Linux to compile `tests/library_speed.go`
with Go and with the typed frontend through a ZX image and a native build.
The driver alternates execution order, checks the printed results on every
run and reports the median of 11 runs. Each program times its best of five
iterations per workload. `--rounds N` changes the number of runs. A ZX/Go
ratio below one means less time in the ZX build. These measurements exclude
build and startup time. They cover individual operations, not server throughput.

`python3 tests/benchmark.py --json` compares 1,000 compact records containing
plain text, UTF-8 or JSON escapes. It covers repeated and distinct escaped
strings. It times encoding and decoding, including a
separate call through an `any` destination. It checks every decoded field.

`python3 tests/benchmark.py --ed25519` measures 64 signatures, 64 verifications
with one public key and 64 verifications with rotating keys separately. These
are steady-state times. Initial table setup is outside the best iteration.

### SQLite

The `github.com/mattn/go-sqlite3` overlay implements the `database/sql` driver
boundary using the shared SQLite C99 statement provider. SQLite 3.50.4 (public
domain) owns parsing, binding, execution, transactions and locking. The reference
is mattn/go-sqlite3 v1.14.42 (MIT). The adapter uses the SDK's `<sqlite3.h>` and
copies column bytes into Go storage before stepping again. Only SDK overlays can
supply `native.h` alongside their bodyless Go declarations.

The driver accepts `:memory:` and checked absolute paths, including `file:`
URIs with `mode=ro`, `rw` or `rwc`. Use a private directory and keep its
entries stable while opening. File creation and locking follow the SQLite
provider's `openAt` rules. Mesh uses `_busy_timeout`, `_foreign_keys`,
`_recursive_triggers`, `_query_only` and `_stmt_cache_size`. Idle statements
are reset, cleared and cached per connection up to the requested limit.
`ExecContext` processes SQL batches using SQLite’s statement boundaries.
Extensions, multiple statements in `Prepare`, declared date conversions and
interrupting an in-progress step remain
outside this coverage. `database/sql` handles cancellation before execution.
Use the SDK launcher so it loads the SQLite provider for the saved image.

Run the comparison from this directory with the SQLite module built locally.
The Go reference uses cgo. The ZX image uses the SDK provider.

```sh
sdk=$(cd ../../../../.. && pwd)
export ZIRAN_ROOT="$sdk" SQLITE_HOME="$sdk/modules/sqlite/build/linux"
export LD_LIBRARY_PATH="$SQLITE_HOME/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
work=$(mktemp -d)
(cd tests/sqlite && CGO_ENABLED=1 go run -mod=readonly .) > "$work/reference"
go run . -root "$PWD" -o "$work/driver.c" tests/sqlite
"$sdk/build/ziran-compile-c99" build "$work/driver.c" -o "$work/driver.zx"
"$sdk/ziran" run "$work/driver.zx" > "$work/result"
diff -u "$work/reference" "$work/result"
```

Run `bash tests/sqlite/files/check.sh` from this directory to check file
interoperability. The script exchanges databases between independent Go
and ZX processes and compares their output, including failed opens, foreign
key violations, lock contention and attempted writes on a read-only connection.

### SQLite tests in a process temporary directory

For a private, caller-owned tree with stable parents, set `ZIRAN_GO_HOST_TMPDIR`
and `TMPDIR` to the same clean absolute directory before launching the image.
This selects process stat, lstat, mkdir, unlink, rmdir and recursive removal
for that tree. The caller creates and removes the root. Other paths and
ordinary Go file descriptors still use the image filesystem. This setting
does not mount a directory or enable arbitrary host `os.Open` calls.
`bash tests/sqlite/files/check.sh` verifies this path with real SQLite files.
