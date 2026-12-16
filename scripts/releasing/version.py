# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""The release tag and std.version.VERSION must describe the same build."""

import re

SOURCE = "src/stdlib/version/export.atl"
TAG = re.compile(r"v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)", re.ASCII)
DECLARATION = re.compile(r'^const VERSION = "(' + TAG.pattern + r')"$', re.ASCII | re.MULTILINE)


def read(root):
    text = (root / SOURCE).read_text(encoding="utf-8")
    matches = list(DECLARATION.finditer(text))
    if len(matches) != 1:
        raise RuntimeError(f'Expected one const VERSION = "vX.Y.Z" declaration in {SOURCE}.')
    return matches[0][1]


def stamp(root, tag):
    path = root / SOURCE
    text = path.read_text(encoding="utf-8")
    updated, count = DECLARATION.subn(f'const VERSION = "{tag}"', text)
    if count != 1:
        raise RuntimeError(f"Cannot stamp {SOURCE}. Expected one VERSION declaration.")
    data = updated.encode("utf-8")
    path.write_bytes(data)
    return data
