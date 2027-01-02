#!/usr/bin/env python3
"""Generate the index from explicitly opted-in repositories."""
import base64
import json
import os
from pathlib import Path
import re
import sys
from urllib.parse import quote
from urllib.request import HTTPRedirectHandler, Request, build_opener

MAX_JSON = 1024 * 1024
REPO = re.compile(r"[A-Za-z0-9-]+/sunappbox-app-[A-Za-z0-9_.-]+")
SLUG = r"[a-z][a-z0-9]*(?:-[a-z0-9]+)*"
VERSION = re.compile(r"(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)")
DIGEST = re.compile(r"sha256:([0-9a-f]{64})")


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def github(path):
    headers = {"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28"}
    if token := os.environ.get("GH_TOKEN"):
        headers["Authorization"] = "Bearer " + token
    request = Request("https://api.github.com/repos/" + path, headers=headers)
    with build_opener(NoRedirect()).open(request, timeout=10) as response:
        raw = response.read(MAX_JSON + 1)
    if len(raw) > MAX_JSON:
        raise ValueError("GitHub API response is too large")
    return json.loads(raw)


def collect(repo, api=github):
    if not REPO.fullmatch(repo):
        raise ValueError("Invalid repository name")
    metadata = api(repo)
    if metadata["private"] or metadata["full_name"].lower() != repo.lower() or "sunappbox-app" not in metadata["topics"]:
        raise ValueError(f"{repo}: public repository and topic required")
    content = api(repo + "/contents/app.json?ref=publish")
    manifest = json.loads(base64.b64decode(content["content"]))
    app_id, version, author = (manifest[field] for field in ("appId", "version", "author"))
    if (not re.fullmatch(r"1\.(?:0|[1-9][0-9]*)", manifest["appJsonVersion"]) or not VERSION.fullmatch(version) or len(version)>64
            or not re.fullmatch(SLUG + r"\." + SLUG, app_id)
            or any(len(part)>32 for part in app_id.split(".")) or app_id.split(".")[0] != author):
        raise ValueError(f"{repo}: invalid manifest identity or stable version")
    tag = "v" + version
    release = api(repo + "/releases/tags/" + quote(tag, safe=""))
    filename = "sunappbox-app.zip"
    expected = f"https://github.com/{metadata['full_name']}/releases/download/{tag}/{filename}"
    assets = [asset for asset in release["assets"] if asset["name"] == filename]
    if release["draft"] or release["prerelease"] or release["tag_name"] != tag or len(assets) != 1:
        raise ValueError(f"{repo}: stable tagged ZIP release required")
    digest = DIGEST.fullmatch(assets[0].get("digest") or "")
    if not digest or assets[0]["browser_download_url"] != expected or not 0 < assets[0]["size"] <= 64*1024*1024:
        raise ValueError(f"{repo}: missing release digest, incorrect URL or unsupported size")
    info = manifest["appInfo"]
    name, description = info["appName"], info.get("description", "")
    if not name.strip() or len(name) > 64 or len(description) > 300:
        raise ValueError(f"{repo}: invalid listing text")
    return dict(appId=app_id, author=author, name=name, description=description,
                version=version, url=expected, sha256=digest.group(1))


def generate(repositories, previous, api=github):
    if not isinstance(repositories, list) or len(repositories) > 500:
        raise ValueError("Expected an opt-in array of up to 500 repositories")
    apps = {}
    for repo in repositories:
        app = collect(repo, api)
        if app["appId"] in apps:
            raise ValueError("Duplicate logical AppID")
        apps[app["appId"]] = app
    for old in previous["apps"]:
        new = apps.get(old["appId"])
        if not new:
            raise ValueError("Removal requires explicit review and editing the previous index")
        if new["url"].split("/releases/")[0] != old["url"].split("/releases/")[0]:
            raise ValueError("Package source changed")
        if tuple(map(int, new["version"].split("."))) < tuple(map(int, old["version"].split("."))):
            raise ValueError("Version downgrade")
        if new["version"] == old["version"] and (new["sha256"], new["url"]) != (old["sha256"], old["url"]):
            raise ValueError("An existing release was replaced")
    return {"schemaVersion": 1, "apps": sorted(apps.values(), key=lambda app: app["appId"])}


def main():
    folder = Path(__file__).resolve().parent
    index = folder / "catalog.json"
    result = generate(json.loads((folder / "repositories.json").read_text()), json.loads(index.read_text()))
    raw = json.dumps(result, indent=2, ensure_ascii=False) + "\n"
    if len(raw.encode()) > 512 * 1024:
        raise ValueError("Catalog payload exceeds the store limit")
    staging = index.with_suffix(".tmp")
    staging.write_text(raw, encoding="utf-8")
    staging.replace(index)


if __name__ == "__main__":
    try:
        main()
    except Exception as problem:
        print(f"Index unchanged: {problem}", file=sys.stderr)
        sys.exit(1)
