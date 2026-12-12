"""Verify the desktop pipe, bootstrap link and shutdown without opening a GUI."""
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import urllib.request

with tempfile.TemporaryDirectory() as tmp:
    controller = subprocess.Popen(
        [str(Path(sys.argv[1]).resolve()), "-desktop", "-data", tmp],
        stdout=subprocess.PIPE, stdin=subprocess.PIPE, text=True)
    try:
        link = controller.stdout.readline().strip()
        assert re.fullmatch(r"http://127\.0\.0\.1:\d+/\?session=[a-f0-9]{64}", link)
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                                             urllib.request.HTTPCookieProcessor())
        with opener.open(link, timeout=5) as response:
            assert b"SoYes" in response.read()
        controller.stdin.close()
        assert controller.wait(timeout=6) == 0
        print("PASS native bootstrap and shutdown on parent pipe closure")
    finally:
        if controller.poll() is None:
            controller.kill()
            controller.wait()
