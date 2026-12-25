# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Build, commit, tag and publish ATL. The default bump is one patch."""

import argparse
import http.client
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

from releasing import archives, notes, repository
from releasing.github import Releases
from releasing.repository import ROOT
from releasing.version import read, stamp

BUILD = ROOT / ".local-build"
OUTPUT = BUILD / "release"
PENDING = BUILD / "release-pending"
TOKEN = ROOT / ".local-private" / "gh-tokens" / "release-token.txt"


def compiler_path(compiler):
    if compiler:
        return compiler.resolve(strict=True)
    local = BUILD / "toolchain" / ("atl.exe" if sys.platform == "win32" else "atl")
    if local.is_file():
        return local
    installed = shutil.which("atl")
    if installed:
        return Path(installed).resolve()
    raise RuntimeError("Run bootstrap.ps1 first or pass --compiler with a recent ATL executable.")


def stage_sources(root):
    # Published sources come from the LF checkout in repository.snapshot.
    # Compile the same text in local previews without changing the worktree.
    def copy_source(source, destination):
        path = Path(source)
        if path.suffix in {".atl", ".mod", ".txt", ".md"} or path.name == "LICENSE":
            Path(destination).write_bytes(path.read_bytes().replace(b"\r\n", b"\n"))
        else:
            shutil.copyfile(source, destination)

    for folder in ("src", "licenses"):
        shutil.copytree(ROOT / folder, root / folder, copy_function=copy_source)
    copy_source(ROOT / "LICENSE", root / "LICENSE")


def release(args):
    name = repository.repository()
    refs = repository.remote_refs()
    if PENDING.is_file():
        state, _, body = PENDING.read_text(encoding="utf-8").partition("\n")
        version, commit_id = state.split()
        if repository.git("rev-parse", "HEAD") != commit_id:
            raise RuntimeError(f"Return to release commit {commit_id} to finish {version}.")
        checksums = repository.git("show", f"HEAD:{repository.PINS}").encode("ascii") + b"\n"
        print(f"Resuming {version} at {commit_id}")
        if args.dry_run:
            archives.assets(OUTPUT, checksums)
            return
        github = Releases(name, TOKEN)
    else:
        version = repository.plan(refs, args.bump)
        compiler = compiler_path(args.compiler)
        action = "Dry run would commit" if args.dry_run else "Commit"
        print(f'{action} "update to {version}", push master + {version} and publish to {name}.', flush=True)
        if not args.dry_run:
            github = Releases(name, TOKEN)
            if github.find(version):
                raise RuntimeError(f"GitHub already has a release for {version}.")

        with tempfile.TemporaryDirectory(dir=BUILD) as directory:
            root = Path(directory)
            if args.dry_run:
                stage_sources(root)
                output = root / "packages"
            else:
                head = repository.git("rev-parse", "HEAD")
                tree = repository.snapshot(root)
                output = OUTPUT
            version_source = stamp(root, version)
            checksums = archives.build(compiler, root, output, version)
            if args.dry_run:
                archives.assets(output, checksums)
                print(checksums.decode("ascii"), end="")
                print("Dry run complete. No Git changes or GitHub release requests.")
                return
        body = ""
        if not args.no_llm:
            body = notes.compose(name, refs, version, head, tree, model=args.model, reasoning=args.reasoning)
        if repository.git("rev-parse", "HEAD") != head:
            raise RuntimeError("HEAD changed while preparing the release. Review it before retrying.")
        commit_id = repository.commit(version, tree, checksums, version_source)
        PENDING.write_text(f"{version} {commit_id}\n{body}", encoding="utf-8")

    files = archives.assets(OUTPUT, checksums)
    repository.push(version, commit_id, refs)
    github.publish(version, commit_id, files, body, include_notes=not args.no_llm)
    archives.install_native(OUTPUT, BUILD / "toolchain", version)
    PENDING.unlink()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    bump = parser.add_mutually_exclusive_group()
    bump.add_argument("--major", dest="bump", action="store_const", const="major")
    bump.add_argument("--minor", dest="bump", action="store_const", const="minor")
    parser.set_defaults(bump="patch")
    parser.add_argument("--compiler", type=Path, help="path to a recent ATL compiler")
    parser.add_argument("--no-llm", action="store_true", help="skip generated release notes, including on resume")
    parser.add_argument("--model", default="gpt-6-luna", help="release notes model (default %(default)s)")
    parser.add_argument("--reasoning", default="low", help="reasoning effort (default %(default)s)")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument(
        "--dry-run", action="store_true", help="read remote tags and verify the builds without publishing"
    )
    mode.add_argument("--package-only", action="store_true", help="only build the archives and SHA256SUMS")
    args = parser.parse_args()
    BUILD.mkdir(exist_ok=True)
    if args.package_only:
        # Keep the pinned host archive and interrupted uploads intact.
        with tempfile.TemporaryDirectory(dir=BUILD) as directory:
            root = Path(directory)
            stage_sources(root)
            archives.build(compiler_path(args.compiler), root, BUILD / "packages", read(root))
    else:
        release(args)


if __name__ == "__main__":
    try:
        main()
    except (
        OSError,
        RuntimeError,
        ValueError,
        subprocess.CalledProcessError,
        http.client.HTTPException,
    ) as error:
        if PENDING.exists():
            print("Release pending. Rerun the same command to resume.", file=sys.stderr)
        sys.exit(str(error))
