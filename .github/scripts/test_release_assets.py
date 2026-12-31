import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import release_assets as assets


class ReleaseTest(unittest.TestCase):
    def setUp(self):
        root = tempfile.TemporaryDirectory()
        self.addCleanup(root.cleanup)
        self.folder = Path(root.name)
        (self.folder / "LICENSE").write_text("License")
        for name in sorted(assets.binaries("v3.2.3")):
            path = self.folder / name
            path.write_bytes(b"test")
            (self.folder / (name + ".sha256")).write_text(f"{assets.digest(path)}  {name}\n")
        self.files = assets.validate(self.folder, "v3.2.3")

    def test_stable_tags(self):
        self.assertTrue(assets.stable("v3.9.10"))
        for tag in ["v3.9.10-rc.1", "v3.9.10+local", "v2.0.0"]:
            self.assertFalse(assets.stable(tag))

    @patch("release_assets.existing", side_effect=[None, {"assets": []}])
    @patch("release_assets.subprocess.run")
    def test_creation_requires_readback(self, run, existing):
        with self.assertRaisesRegex(SystemExit, "Incomplete upload"):
            assets.publish(self.files, "owner/repo", "v3.2.3", ["--verify-tag"])
        self.assertEqual(run.call_args.args[0][:3], ["gh", "release", "create"])

    def test_reject_extra_missing_and_changed(self):
        extra = self.folder / "unexpected"
        extra.write_text("extra")
        with self.assertRaises(SystemExit):
            assets.validate(self.folder, "v3.2.3")
        extra.unlink()
        path = self.folder / next(iter(assets.binaries("v3.2.3")))
        path.write_bytes(b"changed")
        with self.assertRaises(SystemExit):
            assets.validate(self.folder, "v3.2.3")
        path.unlink()
        with self.assertRaises(SystemExit):
            assets.validate(self.folder, "v3.2.3")

    @patch("release_assets.existing")
    @patch("release_assets.subprocess.run")
    def test_resume_and_verify(self, run, existing):
        remote = {path.name: path.read_bytes() for path in self.files[:-1]}
        def view(*args):
            return {"assets": [{"name": name} for name in remote]}
        def command(argv, **kwargs):
            if argv[2] == "download":
                for name, data in remote.items():
                    (Path(argv[-1]) / name).write_bytes(data)
            else:
                self.assertEqual(argv[2], "upload")
                self.assertEqual(argv[6:], [self.files[-1]])
                remote[self.files[-1].name] = self.files[-1].read_bytes()
        existing.side_effect = view
        run.side_effect = command
        assets.publish(self.files, "owner/repo", "v3.2.3", [])
        self.assertEqual(run.call_count, 3)
        assets.publish(self.files, "owner/repo", "v3.2.3", [])
        self.assertEqual(run.call_count, 4)
        remote[self.files[0].name] = b"conflict"
        with self.assertRaisesRegex(SystemExit, "Refusing"):
            assets.publish(self.files, "owner/repo", "v3.2.3", [])
        self.assertEqual(run.call_count, 5)
