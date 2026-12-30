"""Run the frontend comparison with the tools built by the SDK suite."""
from pathlib import Path
import subprocess
import sys

check = Path(__file__).resolve().parents[1] / 'check.py'
subprocess.run([sys.executable, '-B', check, '--prebuilt'], check=True)
