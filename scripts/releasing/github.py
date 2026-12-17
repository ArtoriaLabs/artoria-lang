# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Publish only a complete, checksum-verified GitHub draft."""

import hashlib
import http.client
import json
from urllib.parse import urlencode


class Releases:
    def __init__(self, repository, token_file):
        self.path = f"/repos/{repository}/releases"
        token = token_file.read_text(encoding="utf-8-sig").strip()
        if not token or not token.isascii() or any(char.isspace() for char in token):
            raise RuntimeError(f"Expected one GitHub release token in {token_file}.")
        self.headers = {
            "User-Agent": "ATL-release",
            "Accept": "application/vnd.github+json",
            "X-GitHub-Api-Version": "2026-03-10",
            "Authorization": f"Bearer {token}",
        }

    def request(self, method, suffix, body=None, content_type=None):
        host = "uploads.github.com" if content_type else "api.github.com"
        headers = self.headers.copy()
        if content_type:
            headers["Content-Type"] = content_type
        elif body is not None:
            body = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        connection = http.client.HTTPSConnection(host, timeout=120)
        try:
            connection.request(method, self.path + suffix, body, headers)
            response = connection.getresponse()
            data = response.read()
            if response.status >= 300:
                detail = response.reason
                if response.getheader("Content-Type", "").startswith("application/json"):
                    detail = json.loads(data).get("message", detail)
                raise RuntimeError(f"GitHub {method} {suffix} returned {response.status} ({detail})")
            return json.loads(data) if data else None
        finally:
            connection.close()

    def find(self, version):
        # Listing also sees drafts. A retry can pick up a request whose
        # response was lost after GitHub already created the draft.
        page = 1
        while True:
            releases = self.request("GET", f"?per_page=100&page={page}")
            for release in releases:
                if release["tag_name"] == version:
                    return release
            if len(releases) < 100:
                return None
            page += 1

    def upload(self, release, name, data):
        content_type = "application/gzip"
        if name.endswith(".zip"):
            content_type = "application/zip"
        elif name == "SHA256SUMS":
            content_type = "text/plain"
        query = urlencode({"name": name})
        print(f"Uploading {name}")
        return self.request("POST", f"/{release['id']}/assets?{query}", data, content_type)

    def publish(self, version, commit_id, files, body, *, include_notes):
        release = self.find(version)
        if release is None:
            release = self.request(
                "POST",
                "",
                {
                    "name": version,
                    "tag_name": version,
                    "target_commitish": commit_id,
                    "body": body if include_notes else "",
                    "draft": True,
                },
            )
        existing = {entry["name"]: entry for entry in release["assets"]}
        if existing.keys() - files.keys():
            raise RuntimeError(f"{version} contains unexpected assets. Review the release before publishing.")
        for name, data in files.items():
            asset = existing.get(name)
            if release["draft"] and asset and asset["state"] == "starter" and not asset["size"]:
                # GitHub can leave an empty placeholder after a failed upload.
                self.request("DELETE", f"/assets/{asset['id']}")
                asset = None
            if release["draft"] and not asset:
                asset = self.upload(release, name, data)
            digest = "sha256:" + hashlib.sha256(data).hexdigest()
            if (
                not asset
                or asset["state"] != "uploaded"
                or asset["size"] != len(data)
                or asset["digest"] != digest
            ):
                raise RuntimeError(f"Could not verify {name} on {version}. Review the asset on GitHub.")
        if release["draft"]:
            changes = {"draft": False}
            if include_notes and body and not release.get("body"):
                changes["body"] = body
            elif not include_notes and body and release.get("body") == body:
                # A previous attempt uploaded these notes. Preserve any manual edits.
                changes["body"] = ""
            release = self.request("PATCH", f"/{release['id']}", changes)
        if release["draft"] or release["tag_name"] != version:
            raise RuntimeError(f"GitHub did not publish {version}.")
        print(release["html_url"])
