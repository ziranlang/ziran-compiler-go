# JSON and Ed25519 in the typed Go frontend

On 2026-12-30 the three `library_speed.go` workloads took less time on native
ZX than on Go 1.27.4. These are steady-state measurements on Linux, pinned
to logical CPU 19 of a Ryzen 9 9950X. Other work was running on the machine.

| Work per iteration | Go (ms) | ZX `448323b` (ms) | ZX `610e046` (ms) |
|---|---:|---:|---:|
| Encode 1,000 plain records | 0.175 | 0.280 | 0.120 |
| Decode 1,000 plain records | 0.385 | 0.640 | 0.120 |
| Sign and verify 20 messages with one key | 0.800 | 1.025 | 0.710 |

The three binaries ran in all six possible orders, six times each. Each
cell is the median of 36 runs, each taking the best of five timed iterations.
The harness checked program output against Go every time. The JSON test
checks every decoded value outside the timed section. It uses compact JSON
in declaration order with ASCII strings and a fresh destination slice.

A separate Ed25519 comparison at `d617720` used the same CPU and 31 runs
with alternating execution order. The subsequent change in `610e046` only
adds bounds checks in generated JSON decoders.

| Work per iteration | Go (ms) | ZX (ms) |
|---|---:|---:|
| Sign 64 messages | 0.75 | 1.01 |
| Verify 64 messages with one key | 1.79 | 1.23 |
| Verify 64 messages with 64 different keys | 1.80 | 2.26 |

Reusing the public point table helps consecutive verifications with the same
key. The best iteration excludes the cost of preparing that table. Signing
and verification with rotating keys still take longer than Go.

To compare the current checkout with Go, run these commands from
`frontends/go/native` on a Linux host with CPU 19 available. Choose a different
CPU if needed. All three commands build the Go executable and the native ZX image.

```sh
taskset -c 19 python3 tests/benchmark.py --rounds 36
taskset -c 19 python3 tests/benchmark.py --ed25519 --rounds 31
taskset -c 19 python3 tests/benchmark.py --json --rounds 15
```

## Compact records with two fields

On 2026-12-30, frontend `20b2635` ran the `--json` comparison on the same CPU
with Go 1.27.4. Each cell is the median of 15 runs in milliseconds per 1,000
records, each using the best of five iterations. The programs alternated order.
Each record contains an integer and a string. Both decoders start with a nil
slice. The dynamic call passes its destination through `any`. Each decode is
checked field by field outside the timed region. Other work was running.

| Input | Go encode | ZX encode | Go decode | ZX decode | Go dynamic | ZX dynamic |
|---|---:|---:|---:|---:|---:|---:|
| Plain text | 0.068 | 0.069 | 0.127 | 0.039 | 0.126 | 0.309 |
| UTF-8 | 0.075 | 0.081 | 0.161 | 0.055 | 0.159 | 0.414 |
| Escapes | 0.088 | 0.102 | 0.252 | 0.254 | 0.259 | 0.621 |

With `a84f837`, a matching dynamic destination can reuse a decoder generated
for a direct call. This comparison includes both calls in the same binary.
The encoder also reserves the minimum output size for an array of records.
The same 15-run procedure gave these results.

| Input | Go encode | ZX encode | Go decode | ZX decode | Go dynamic | ZX dynamic |
|---|---:|---:|---:|---:|---:|---:|
| Plain text | 0.067 | 0.057 | 0.129 | 0.041 | 0.127 | 0.040 |
| UTF-8 | 0.076 | 0.069 | 0.161 | 0.054 | 0.161 | 0.054 |
| Escapes | 0.092 | 0.125 | 0.251 | 0.249 | 0.258 | 0.251 |

Escaped encoding took longer in that run. Direct ASCII escaping in `f426923`
measured 0.116 ms on ZX and 0.099 ms on Go. The Go timings also varied between
runs, so compare ZX with Go within each run.

Frontend `587d659` reuses quoted bytes across consecutive strings with the
same storage and length within one call. The first three cases repeat a single
text value. The fourth appends a different row number to each escaped string.
Here are the 15-run medians with that additional case.

| Input | Go encode | ZX encode | Go decode | ZX decode | Go dynamic | ZX dynamic |
|---|---:|---:|---:|---:|---:|---:|
| Plain text | 0.079 | 0.069 | 0.139 | 0.068 | 0.167 | 0.064 |
| UTF-8 | 0.083 | 0.082 | 0.173 | 0.087 | 0.177 | 0.088 |
| Escapes | 0.109 | 0.147 | 0.286 | 0.398 | 0.306 | 0.455 |
| Distinct escapes | 0.111 | 0.106 | 0.357 | 0.367 | 0.269 | 0.316 |

A longer run with `--json --rounds 41` used the same revision and CPU.

| Input | Go encode | ZX encode | Go decode | ZX decode | Go dynamic | ZX dynamic |
|---|---:|---:|---:|---:|---:|---:|
| Plain text | 0.129 | 0.070 | 0.259 | 0.071 | 0.259 | 0.071 |
| UTF-8 | 0.144 | 0.076 | 0.307 | 0.094 | 0.304 | 0.095 |
| Escapes | 0.171 | 0.129 | 0.487 | 0.478 | 0.490 | 0.473 |
| Distinct escapes | 0.162 | 0.100 | 0.489 | 0.495 | 0.479 | 0.477 |

Both runs matched Go's output. Plain and UTF-8 decoding took less time on ZX
in both runs. The relative timings for escaped text varied. In particular,
Go's plain decode time nearly doubled between runs. These shared-host samples
do not establish speed parity on every workload.

## Decoding escapes during the record scan

On 2026-12-30 Go 1.27.4 and native ZX builds of `json.go` ran on logical
CPU 19. Each binary ran 36 times, cycling through all six execution orders
six times. The table shows median milliseconds per 1,000 records, taking
the best of five iterations in each run. The program checked each decoded
record and the harness compared standard output across all three binaries.
Other tasks shared the machine during the builds and measurements.

| Operation | Input | Go | ZX `2b6687b` | ZX `7cefdf2` |
|---|---|---:|---:|---:|
| Encode | Plain | 0.1445 | 0.1400 | 0.1480 |
| Decode | Plain | 0.2740 | 0.0855 | 0.0955 |
| Dynamic decode | Plain | 0.2725 | 0.0845 | 0.0925 |
| Encode | UTF-8 | 0.1605 | 0.1515 | 0.1500 |
| Decode | UTF-8 | 0.3080 | 0.1030 | 0.1155 |
| Dynamic decode | UTF-8 | 0.3015 | 0.1075 | 0.1100 |
| Encode | Repeated escapes | 0.1825 | 0.2905 | 0.2800 |
| Decode | Repeated escapes | 0.4880 | 1.6055 | 0.1790 |
| Dynamic decode | Repeated escapes | 0.4950 | 1.5815 | 0.1675 |
| Encode | Distinct escapes | 0.1760 | 0.2230 | 0.2110 |
| Decode | Distinct escapes | 0.4750 | 1.6140 | 0.1775 |
| Dynamic decode | Distinct escapes | 0.4785 | 1.6430 | 0.1735 |

Escaped strings decoded about nine times faster in this comparison. Direct
plain and UTF-8 decoding took about 12% longer than before and stayed faster
than Go. Encoding repeated and distinct escapes took 53% and 20% longer
than Go respectively. This change only touched decoding. Timings across
runs on this shared machine vary substantially.

## Encoding numbers and strings into the record buffer

On 2026-12-30 the same `json.go` comparison on CPU 19 used Go 1.27.4 and
native ZX before and after direct decimal formatting and string reuse across
buffer growth. Each executable ran 36 times in all six orders repeated six
times. These are median milliseconds per 1,000 records, best of five per
run. The harness compared standard output for all 108 executions. The
program also checked each decoded field outside the timed section.

| Operation | Input | Go | ZX `e579eb6` | ZX `f1d354f` |
|---|---|---:|---:|---:|
| Encode | Plain | 0.0710 | 0.0720 | 0.0630 |
| Decode | Plain | 0.1300 | 0.0465 | 0.0460 |
| Dynamic decode | Plain | 0.1275 | 0.0455 | 0.0445 |
| Encode | UTF-8 | 0.0765 | 0.0770 | 0.0665 |
| Decode | UTF-8 | 0.1620 | 0.0600 | 0.0595 |
| Dynamic decode | UTF-8 | 0.1610 | 0.0600 | 0.0600 |
| Encode | Repeated escapes | 0.0915 | 0.1250 | 0.0685 |
| Decode | Repeated escapes | 0.2570 | 0.1040 | 0.1040 |
| Dynamic decode | Repeated escapes | 0.2615 | 0.0970 | 0.1030 |
| Encode | Distinct escapes | 0.0870 | 0.0920 | 0.0655 |
| Decode | Distinct escapes | 0.2545 | 0.1000 | 0.1000 |
| Dynamic decode | Distinct escapes | 0.2550 | 0.1010 | 0.1020 |

Encoding took 12–45% less time than the earlier ZX build. Dynamic decoding
of repeated escapes took 6% longer. All twelve medians were below Go's in
this run. The host was shared and the records use a fixed schema, so these
results apply only to the measured workloads.
