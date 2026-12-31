import os
import subprocess
import tempfile
import unittest
from pathlib import Path


class FormulaTest(unittest.TestCase):
    def test_download_and_version_guards(self):
        script = Path(__file__).resolve().parents[2] / "scripts/update-homebrew-formula.sh"
        with tempfile.TemporaryDirectory() as tmp:
            curl = Path(tmp) / "curl"
            curl.write_text("""#!/bin/bash
set -eu
file=${2##*/}
if [[ "$file" == *.sha256 ]]; then
  printf '%s  %s\\n' "$(printf fake | shasum -a 256 | cut -d ' ' -f1)" "${file%.sha256}"
else
  printf '%s' "$BINARY"
fi
""")
            curl.chmod(0o700)

            def generate(tag, payload):
                return subprocess.run(
                    ["bash", script, tag, tmp], capture_output=True,
                    env=dict(os.environ, PATH=tmp + os.pathsep + os.environ["PATH"], BINARY=payload),
                ).returncode

            self.assertEqual(generate("v3.10.0", "fake"), 0)
            formula = Path(tmp) / "Formula/pve.rb"
            before = formula.read_bytes()
            for tag, payload in [("v3.9.0", "fake"), ("v3.11.0-rc.1", "fake"), ("v3.11.0", "bad")]:
                self.assertNotEqual(generate(tag, payload), 0)
                self.assertEqual(formula.read_bytes(), before)
