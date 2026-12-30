#!/usr/bin/env python3
"""Compare programs compiled by gonative with the Go toolchain.

Without options, each program beside this file must print what `go run` prints.
--zx runs them as ZX images through the SDK instead of a host C compiler, and
--collect also makes their collector run after every 64 KB.
--go runs Go's own language tests and fails when a program outside failing.txt
fails; --part N/M splits them."""
import argparse
import concurrent.futures
import os
import pathlib
import signal
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent
SDK = ROOT.parents[4]
COLLECT = False
HOST = ['clang', '-std=gnu99', '-w', '-fno-strict-aliasing', '-fwrapv']


def run(command, limit=60, cwd=None, env=None):
    # A compiler driver can leave its worker running after the driver times out.
    with subprocess.Popen(command, cwd=cwd, env=env, stdin=subprocess.DEVNULL,
                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                          start_new_session=True) as process:
        try:
            output, _ = process.communicate(timeout=limit)
        except subprocess.TimeoutExpired:
            if os.name == 'posix':
                os.killpg(process.pid, signal.SIGKILL)
            else:
                process.kill()
            return -1, b'timed out'
        return process.returncode, output


def compiled(tool, source, folder, level):
    c, program = folder / (source.stem + '.c'), folder / source.stem
    code, text = run([tool, '-root', ROOT, '-o', c, source])
    if code:
        return None, text
    if level is None:
        if COLLECT:
            c.write_text('#define GO_HEAP_MINIMUM 65536\n' + c.read_text())
        return [SDK / 'ziran', 'run', c], b''
    extra = ['-include', SDK / 'zx-runtime/src/zx/sha256.h'] if 'sha256_block' in c.read_text() else []
    # Go's nilptr fixture checks large offsets by requiring its 256 MiB
    # global below 256 MiB. Linux PIE randomization puts it far above that.
    if sys.platform.startswith('linux') and source.name == 'nilptr.go' and source.parent.name == 'test':
        extra.append('-no-pie')
    # The HTTP client and server pull in both TLS and certificate validation.
    compile_seconds = 600 if source.name == 'http_unix.go' else 120
    code, text = run([*HOST, *extra, level, c, '-lm', '-o', program], compile_seconds)
    return (None, text) if code else ([program], b'')


def compare(tool, source, folder, zx):
    command, text = compiled(tool, source, folder, None if zx else '-O1')
    if command:
        # Keep file tests in separate empty directories for each executable.
        def execute(args, name):
            cwd = None
            if source.stem == 'files':
                cwd = folder / name
                cwd.mkdir()
            code, data = run(args, 100, cwd=cwd)
            if source.stem == 'traceback':
                # The native Go runtime can include additional system goroutines.
                required = (b'panic: traceback test', b'main.main(', b'main.blocked(')
                if code > 0 and all(part in data for part in required):
                    return 0, b''
                return 1, data[:1000]
            if source.stem == 'cpu' and not code:
                # Time and the number of samples vary. Check that Go resolves
                # the sampled function and its label in the CPU profile.
                profile = folder / (name + '.pprof')
                profile.write_bytes(data)
                code, parsed = run(['go', 'tool', 'pprof', '-raw', profile])
                if code or not all(field in parsed for field in
                                   (b'cpu/nanoseconds', b'main.measuredWork', b'phase:[compute]')):
                    return 1, parsed[:1000]
                return 0, b''
            if source.stem != 'execution' or code:
                return code, data
            # Verify the wire format and transitions with Go's own reader.
            # IDs, timestamps and the runtime's own goroutines vary per run.
            trace = folder / (name + '.trace')
            trace.write_bytes(data)
            code, parsed = run(['go', 'tool', 'trace', '-d=parsed', trace])
            if code:
                return code, parsed[:1000]
            markers = [b' TaskBegin ', b' RegionBegin ', b' Category="name" Message="canvas"',
                       b' RegionEnd ', b' TaskEnd ']
            counts = [parsed.count(marker) for marker in markers]
            if counts != [1, 1, 3000, 1, 1]:
                return 1, f'incomplete execution trace: {counts}'.encode()
            return 0, b''
        got = execute(command, 'files-ziran')
        code, text = run(['go', 'build', '-o', folder / (source.stem + '.go.bin'), source])
        want = execute([folder / (source.stem + '.go.bin')], 'files-go')
        # Timings go to standard error in the speed program.
        if source.stem == 'library_speed':
            got, want = [(code, [l for l in out.splitlines() if b' ms' not in l]) for code, out in (got, want)]
        if source.stem in ('traceback', 'execution', 'cpu') and (got[0] or want[0]):
            return f'{source.name}: invalid runtime output: {got!r}, Go: {want!r}'[:2000]
        if got == want:
            return None
        text = f'got {got}\nwant {want}'.encode()
    return f'{source.name}: {text.decode(errors="replace")[:2000]}'


def language_environment(tests, folder):
    # Match cmd/internal/testdir's // run environment. The linker and
    # compiler driver tests read companion files and the standard library's
    # export data. Keep their import configuration in the private build dir.
    env = dict(os.environ, GOENV='off', GOFLAGS='', GOROOT=str(tests.parent), PWD=str(tests))
    # The driver programs invoke the host Go assembler and linker. Tell
    # them the target of those tools, independently of runtime.GOARCH (zx).
    env['GOOS'], env['GOARCH'] = subprocess.check_output(
        ['go', 'env', 'GOHOSTOS', 'GOHOSTARCH'], cwd=tests, env=env, text=True).split()
    config = folder / 'importcfg'
    template = '{{if .Export}}packagefile {{.ImportPath}}={{.Export}}{{end}}'
    with config.open('wb') as output:
        subprocess.run(['go', 'list', '-p', '2', '-export', '-f', template, 'std'],
                       cwd=tests, env=env, stdout=output, check=True)
    env['STDLIB_IMPORTCFG'] = str(config)
    return env


def language(tool, source, folder, tests, env):
    name = source.relative_to(tests).as_posix()
    folder = folder / name.replace('/', '_')
    folder.mkdir()
    command, text = compiled(tool, source, folder, '-O0')
    if command:
        expected = source.with_suffix('.out')
        code, text = run(command, 20, cwd=tests, env=env)
        passed = code == 0 and text == (expected.read_bytes() if expected.exists() else b'')
    else:
        passed = False
    for file in folder.iterdir():
        file.unlink()
    return name, passed


def main():
    options = argparse.ArgumentParser(description=__doc__)
    options.add_argument('--zx', action='store_true')
    options.add_argument('--collect', action='store_true')
    options.add_argument('--go', action='store_true')
    options.add_argument('--part', default='0/1')
    options.add_argument('--jobs', type=int, default=4)
    options = options.parse_args()
    global COLLECT
    COLLECT = options.collect
    with tempfile.TemporaryDirectory() as folder, concurrent.futures.ThreadPoolExecutor(options.jobs) as pool:
        folder = pathlib.Path(folder)
        # Compare against the expectations from the same checkout as the compiler.
        if options.go:
            known = set((HERE / 'failing.txt').read_text().split())
        tool = folder / 'gonative'
        subprocess.run(['go', 'build', '-o', tool, '.'], cwd=ROOT, check=True)
        if not options.go:
            sources = sorted(HERE.glob('*.go'))
            problems = [p for p in pool.map(lambda s: compare(tool, s, folder, options.zx), sources) if p]
            print('\n'.join(problems + [f'{len(sources) - len(problems)} of {len(sources)} programs match Go']))
            raise SystemExit(bool(problems))
        tests = pathlib.Path(subprocess.check_output(['go', 'env', 'GOROOT'], text=True).strip()) / 'test'
        part, parts = map(int, options.part.split('/'))
        sources = [s for d in ('.', 'ken', 'interface', 'typeparam', 'chan', 'fixedbugs') for s in sorted((tests / d).glob('*.go'))
                   if '\n// run\n' in '\n' + s.read_text(errors='replace')][part::parts]
        env = language_environment(tests, folder)
        results = dict(pool.map(lambda s: language(tool, s, folder, tests, env), sources))
        lost = [name for name, passed in results.items() if not passed and name not in known]
        gained = [name for name, passed in results.items() if passed and name in known]
        print(f'{sum(results.values())} of {len(results)} Go language tests pass')
        for title, names in (('newly failing', lost), ('remove from failing.txt', gained)):
            if names:
                print(title + ':', *names)
        raise SystemExit(bool(lost))


if __name__ == '__main__':
    main()
