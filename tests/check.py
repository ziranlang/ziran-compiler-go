"""Compare Go source packages and saved ZX images with the installed Go compiler."""
import argparse
import os
from pathlib import Path
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[4]
COMPILER = ROOT / 'build/ziran-compile'
RUNNER = ROOT / 'build/ziran-run'


def run(*args, success=True):
    result = subprocess.run(args, cwd=ROOT, capture_output=True, timeout=120,
                            env=dict(os.environ, ZIRAN_ROOT=str(ROOT)))
    if success != (result.returncode == 0) or result.returncode < 0:
        raise RuntimeError(f'{args}: {result.returncode} {result.stderr.decode()[:800]}')
    return result.stdout if success else result.stderr


def compare(directory, *files):
    image = directory / 'test.zx'
    image.unlink(missing_ok=True)
    expected = run('go', 'run', *files)
    run(COMPILER, 'check', *files)
    run(COMPILER, 'build', *files, '-o', image)
    actual = run(RUNNER, image)
    if actual != expected:
        raise AssertionError(f'{files}: expected {expected!r}, got {actual!r}')
    print('pass', *(file.relative_to(HERE) for file in files), flush=True)


def reject(message, *files):
    failure = run(COMPILER, 'check', *files, success=False)
    if message not in failure:
        raise AssertionError(f'{files}: {failure[:500]!r}')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--prebuilt', action='store_true',
                        help='reuse the compiler and runner already built by the SDK')
    if not parser.parse_args().prebuilt:
        subprocess.run(['make', '-s', 'build/ziran-compile', 'build/ziran-run'],
                       cwd=ROOT, check=True)

    with tempfile.TemporaryDirectory(prefix='go-zx-') as tmp:
        scratch = Path(tmp)
        entry = HERE / 'package/main.go'
        helpers = HERE / 'package/helpers.go'
        compare(scratch, entry, helpers)
        compare(scratch, helpers, entry)
        compare(scratch, HERE / "logging/main.go", HERE / "logging/report.go")
        reject(b'duplicate Go source', entry, entry)
        invalid = scratch / 'invalid.go'
        invalid.write_text('package another\n')
        reject(b"expected 'main'", entry, invalid)
        invalid.write_text('package main\nimport "strings"\n')
        reject(b'not used', entry, invalid)
        for file in sorted(HERE.glob('*.go')):
            compare(scratch, file)


if __name__ == '__main__':
    main()
