#!/usr/bin/env python3
"""Configure this template without pushing, tagging or releasing it."""

import argparse
import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repository", required=True, help="Repository name, such as period-go")
    parser.add_argument("--package-name", required=True, help="Go identifier, such as period")
    parser.add_argument("--description", required=True)
    parser.add_argument("--owner", default="spatie")
    parser.add_argument("--env-prefix", default=None)
    parser.add_argument("--github", action="store_true", help="Configure repository features using scripts/setup-github.py")
    args = parser.parse_args()
    keywords = set("break default func interface select case defer go map struct chan else goto package switch const fallthrough if range type continue for import return var".split())
    if not re.fullmatch(r"[a-z][a-z0-9]*", args.package_name) or args.package_name in keywords | {"main", "init", "test"}:
        parser.error("package-name must be a lowercase Go identifier, not a keyword or main, init or test")
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,99}", args.repository):
        parser.error("repository must be a GitHub repository name")
    if not re.fullmatch(r"[A-Za-z0-9]+(?:-[A-Za-z0-9]+)*", args.owner) or len(args.owner) > 39:
        parser.error("owner must be a GitHub owner")
    if not args.description.strip() or any(ord(c) < 32 for c in args.description) or "{{" in args.description or "}}" in args.description:
        parser.error("description must be nonempty single-line text without template markers")
    prefix = args.env_prefix or args.package_name.upper()
    if not re.fullmatch(r"[A-Z][A-Z0-9_]*", prefix):
        parser.error("env-prefix must contain uppercase letters, digits or underscores")

    old_module = (ROOT / "go.mod").read_text(encoding="utf-8").splitlines()[0].removeprefix("module ")
    values = {
        "owner": args.owner,
        "repository": args.repository,
        "package_name": args.package_name,
        "description": args.description,
        "description_quoted": json.dumps(args.description, ensure_ascii=False),
        "env_prefix": prefix,
    }
    for path in ROOT.rglob("*"):
        if not path.is_file() or any(part in {".git", ".amp", "__pycache__"} for part in path.relative_to(ROOT).parts):
            continue
        # Keep upstream skills byte-identical to the recorded source.
        if ".agents/skills/" in path.relative_to(ROOT).as_posix():
            continue
        text = path.read_text(encoding="utf-8")
        text = text.replace(old_module, f"github.com/{args.owner}/{args.repository}")
        text = re.sub(r"\{\{([a-z_]+)\}\}", lambda match: values.get(match[1], match[0]), text)
        if path.suffix == ".go":
            text = text.replace("package skeleton_test", f"package {args.package_name}_test")
            text = text.replace("package skeleton", f"package {args.package_name}")
            text = text.replace("Package skeleton ", f"Package {args.package_name} ")
            text = text.replace("SKELETON_", prefix + "_")
        path.write_text(text, encoding="utf-8", newline="\n")
    for name in ("SKELETON.md", "tests/test_configure.py", "configure.py"):
        (ROOT / name).unlink()
    if args.github:
        subprocess.run([sys.executable, "scripts/setup-github.py"], cwd=ROOT, check=True)
    print("Configured. Run go mod tidy, gofmt -w ., go vet ./... and go test -race ./...")


if __name__ == "__main__":
    main()
