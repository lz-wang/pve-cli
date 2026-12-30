"""Check the local skill without connecting to a Proxmox server."""
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile


ROOT = Path(__file__).resolve().parents[1]
SKILL = ROOT / "skills/pve-cli"
CLI = ["npx", "--yes", "skills@1.13.1", "add", str(ROOT)]


def check(directory, release_tag):
    env = dict(PATH=os.environ["PATH"], HOME=str(directory), CI="true",
               XDG_CONFIG_HOME=str(directory / ".config"), CODEX_HOME=str(directory / ".codex"),
               NO_COLOR="1", DISABLE_TELEMETRY="1", DO_NOT_TRACK="1")

    def run(*args):
        return subprocess.run(args, cwd=directory, env=env, check=True, timeout=120,
                              stdout=subprocess.PIPE, text=True).stdout

    text = (SKILL / "SKILL.md").read_text()
    version = re.search(r'^  version: "(3\.\d+\.\d+(?:[-+][0-9A-Za-z.+-]+)?)"$', text, re.M)
    if not version:
        raise SystemExit("Missing or invalid skill version")
    tag = "v" + version[1]
    if release_tag and release_tag != tag:
        raise SystemExit(f"Skill {tag} does not match release {release_tag}")
    if not re.search(r"^## " + re.escape(tag) + r" ", (ROOT / "CHANGELOG.md").read_text(), re.M):
        raise SystemExit(f"No changelog entry for {tag}")

    binary = ROOT / "bin/pve"
    actual = json.loads(run(binary, "version", "-o", "json"))
    if actual["version"] != tag:
        raise SystemExit(f"CLI {actual['version']} does not match skill {tag}")
    run(binary, "guest", "ls", "--help")

    links = re.findall(r"\]\((references/[^)]+)\)", text)
    for link in links:
        if not (SKILL / link).is_file():
            raise SystemExit(f"Missing reference {link}")

    listing = run(*CLI, "--list")
    if not re.search(r"^\s*│\s+pve-cli\s*$", listing, re.M):
        raise SystemExit(f"Discovery failed:\n{listing}")
    run(*CLI, "--skill", "pve-cli", "-a", "codex", "-y")
    installed = directory / ".agents/skills/pve-cli"
    for path in SKILL.rglob("*"):
        if path.is_file():
            copy = installed / path.relative_to(SKILL)
            if not copy.resolve().is_relative_to(installed) or copy.read_bytes() != path.read_bytes():
                raise SystemExit(f"Installation mismatch for {path.name}")
    print(f"Verified pve-cli {tag}: CLI, changelog, discovery, installation and references")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as temp:
        check(Path(temp).resolve(), sys.argv[1] if len(sys.argv) > 1 else "")
