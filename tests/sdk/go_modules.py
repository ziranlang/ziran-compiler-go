"""Check which shared C99 modules the Go standard library actually links."""
import json
import os
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[6]
PROGRAMS = ROOT / 'tests/coverage/go-stdlib/programs'
PROBES = {
    'hex': 'bytes/bytes.c',
    'json': 'json/reader.c',
    'time': 'time/instants.c',
    'timers': 'time/clock.c',
    'math_special': 'math/special.c',
    'process': 'process/system.c',
    'runtime': 'process/inspection.c',
    'fmt_stdio': 'process/streams.c',
}


def compiler(*args):
    return subprocess.check_output([ROOT / 'build/ziran-compile', *args], cwd=ROOT,
                                   env=dict(os.environ, ZIRAN_ROOT=str(ROOT)), timeout=120)


with tempfile.TemporaryDirectory(prefix='go-stdlib-') as temp:
    for program, module in PROBES.items():
        image = Path(temp) / f'{program}.zx'
        compiler('build', PROGRAMS / f'{program}.go', '--target', 'zx', '-o', image)
        details = json.loads(compiler('inspect', image, '--details'))
        linked = [row['id'] for row in details['modules']]
        count = linked.count('package://ziran/' + module)
        if count != 1:
            raise AssertionError(f'{program}.go links {module} {count} times')
        print('pass', program, module)
