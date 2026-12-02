import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


class ConfigureTest(unittest.TestCase):
    def test_generates_a_module_that_tests_through_its_public_api(self):
        with tempfile.TemporaryDirectory() as directory:
            target = Path(directory) / "package"
            shutil.copytree(ROOT, target, ignore=shutil.ignore_patterns(".git", ".amp", "__pycache__"))
            subprocess.run([
                sys.executable, "configure.py", "--repository", "example-go", "--package-name", "example",
                "--env-prefix", "CUSTOM_PACKAGE",
                "--description", 'Read a "quoted" value: safely',
            ], cwd=target, check=True)
            self.assertFalse((target / "configure.py").exists())
            self.assertFalse((target / "SKELETON.md").exists())
            self.assertIn("module github.com/spatie/example-go", (target / "go.mod").read_text())
            self.assertIn("example", (target / "skeleton.go").read_text())
            for path in target.glob("*.go"):
                self.assertNotIn(b"\r\n", path.read_bytes())
            for path in target.rglob("*.md"):
                self.assertNotIn("{{repository}}", path.read_text())
            subprocess.run(["go", "mod", "tidy"], cwd=target, check=True)
            subprocess.run(["go", "test", "./..."], cwd=target, check=True)

    def test_rejects_invalid_package_name_without_modifying_files(self):
        result = subprocess.run([
            sys.executable, "configure.py", "--repository", "example-go", "--package-name", "func",
            "--description", "Example",
        ], cwd=ROOT, capture_output=True, text=True)
        self.assertNotEqual(0, result.returncode)
        self.assertIn("lowercase Go identifier", result.stderr)

    def test_release_cli_allows_only_the_next_patch(self):
        with tempfile.TemporaryDirectory() as directory:
            subprocess.run(["git", "init", "-q"], cwd=directory, check=True)
            subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-qm", "Initial"], cwd=directory, check=True)

            def check(version):
                return subprocess.run([sys.executable, str(ROOT / "scripts/check-release.py"), version], cwd=directory, capture_output=True).returncode

            self.assertEqual(0, check("v0.1.0"))
            self.assertNotEqual(0, check("v0.1.1"))
            for tag in ("v0.1.9", "v0.1.10"):
                subprocess.run(["git", "tag", tag], cwd=directory, check=True)
            self.assertEqual(0, check("v0.1.11"))
            for version in ("v0.1.10", "v0.1.12", "v0.2.0", "v1.0.0", "v0.1.11-beta", "v0.1.011"):
                self.assertNotEqual(0, check(version))
