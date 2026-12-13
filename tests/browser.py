"""Run the presentation and control tests against a throwaway server."""
import subprocess
import sys
import tempfile
from pathlib import Path

root = Path(__file__).resolve().parents[1]
with tempfile.TemporaryDirectory() as d:
    with subprocess.Popen([str(root/'out'/'soyes-dev'), '-serve', '-data', d],
                          stdout=subprocess.PIPE, text=True) as server:
        try:
            url = server.stdout.readline()
            assert url.startswith('http://127.0.0.1:')
            for script in (sys.argv[1:] or ('screens.py', 'controls.py', 'listen.py')):
                subprocess.run([sys.executable, str(root/'tests'/script)], input=url, text=True, check=True)
        finally:
            server.terminate()
