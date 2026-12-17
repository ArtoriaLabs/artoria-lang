# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Git operations used by the ATL release command."""

import os
import re
import subprocess
from pathlib import Path

from .version import SOURCE, TAG

ROOT = Path(__file__).resolve().parents[2]
MASTER = "refs/heads/master"
PINS = "scripts/bootstrap.sha256"


def git(*args):
    result = subprocess.run(
        ["git", *args],
        cwd=ROOT,
        capture_output=True,
        check=False,
        env=dict(os.environ, GIT_OPTIONAL_LOCKS="0", GIT_TERMINAL_PROMPT="0", GCM_INTERACTIVE="Never"),
    )
    if result.returncode:
        message = result.stderr.decode(errors="replace").strip()
        message = re.sub(r"https?://[^\s/]+@", "https://", message)
        raise RuntimeError(f"git {args[0]} failed\n{message}")
    return result.stdout.decode(errors="surrogateescape").rstrip("\n")


def repository():
    if git("branch", "--show-current") != "master":
        raise RuntimeError("Run the release from master.")
    # Origin can include a local username. Never send the release token to
    # a URL taken from the remote, and don't print the configured URL.
    names = set()
    for options in ((), ("--push",)):
        urls = git("remote", "get-url", *options, "--all", "origin").splitlines()
        if len(urls) != 1:
            raise RuntimeError("Expected one GitHub origin.")
        match = re.fullmatch(
            r"(?:https://(?:[^/@]+@)?github\.com/|git@github\.com:|ssh://git@github\.com/)"
            r"([A-Za-z0-9-]+/[\w.-]+?)(?:\.git)?/?",
            urls[0],
            re.ASCII | re.IGNORECASE,
        )
        if not match:
            raise RuntimeError("Expected a github.com origin.")
        names.add(match[1])
    if len(names) != 1:
        raise RuntimeError("The fetch and push repositories for origin differ.")
    return names.pop()


def remote_refs():
    lines = git("ls-remote", "--refs", "origin", MASTER, "refs/tags/*")
    return {ref: oid for oid, ref in (line.split() for line in lines.splitlines())}


def latest_version(refs):
    versions = []
    for ref in refs:
        match = TAG.fullmatch(ref.removeprefix("refs/tags/"))
        if match:
            versions.append(tuple(map(int, match.groups())))
    return max(versions, default=None)


def next_version(refs, bump):
    major, minor, patch = latest_version(refs) or (0, 0, 0)
    if bump == "major":
        return f"v{major + 1}.0.0"
    if bump == "minor":
        return f"v{major}.{minor + 1}.0"
    return f"v{major}.{minor}.{patch + 1}"


def plan(refs, bump):
    if MASTER not in refs:
        raise RuntimeError("origin has no master branch.")
    ancestor = subprocess.run(
        ["git", "merge-base", "--is-ancestor", refs[MASTER], "HEAD"],
        cwd=ROOT,
        capture_output=True,
        check=False,
    )
    if ancestor.returncode:
        raise RuntimeError(
            "Integrate origin/master before releasing. The remote tip is missing from local master."
        )
    version = next_version(refs, bump)
    if git("tag", "--list", version):
        raise RuntimeError(f"Local tag {version} already exists. It will not be moved.")

    changed = git("diff", "--name-only", "-z", "HEAD", "--")
    new = git("ls-files", "-z", "--others", "--exclude-standard")
    paths = sorted(set((changed + new).split("\0")) - {""})
    for name in paths:
        file = ROOT / name
        if not file.is_file():
            continue
        if name.startswith((".local-", ".env")) or file.suffix.lower() in {
            ".zip",
            ".gz",
            ".exe",
            ".dll",
            ".so",
            ".dylib",
            ".o",
            ".obj",
            ".lib",
            ".pdb",
            ".a",
        }:
            raise RuntimeError(f"Private or generated file in the release changes: {name}")
        with file.open("rb") as source:
            if b"\0" in source.read(8192):
                raise RuntimeError(f"Binary file in the release changes: {name}")
    ahead = git("rev-list", "--count", f"{refs[MASTER]}..HEAD")
    print(f"{ahead} local commits and {len(paths)} changed paths -> {version}")
    for name in paths:
        print(f"  {name}")
    return version


def snapshot(destination):
    git("add", "--all", "--", ".")
    tree = git("write-tree")
    git("-c", "core.autocrlf=false", "checkout-index", "--all", f"--prefix={destination.as_posix()}/")
    return tree


def commit(version, tree, checksums, version_source):
    if git("write-tree") != tree:
        raise RuntimeError("The staging area changed during the build. Review it before retrying.")
    if git("diff", "--name-only", "--", SOURCE, PINS):
        raise RuntimeError("The version or checksums changed during the build. Review them before retrying.")
    (ROOT / SOURCE).write_bytes(version_source)
    (ROOT / PINS).write_bytes(checksums)
    git("add", "--", SOURCE, PINS)
    staged = git("write-tree")
    print(git("commit", "--allow-empty", "-m", f"update to {version}"))
    if git("rev-parse", "HEAD^{tree}") != staged:
        raise RuntimeError("A commit hook changed the release tree. Review the new commit before retrying.")
    return git("rev-parse", "HEAD")


def push(version, commit_id, refs):
    tag = f"refs/tags/{version}"
    if tag in refs:
        if refs[tag] != commit_id:
            raise RuntimeError(f"origin already has a different {version}.")
        return
    if git("tag", "--list", version):
        if git("rev-parse", tag) != commit_id:
            raise RuntimeError(f"Local tag {version} points to another commit.")
    else:
        git("tag", version, commit_id)
    print(f"Pushing master and {version} to origin", flush=True)
    # Both references advance or neither does. Never force an update.
    git("push", "--atomic", "origin", f"{commit_id}:{MASTER}", f"{tag}:{tag}")
