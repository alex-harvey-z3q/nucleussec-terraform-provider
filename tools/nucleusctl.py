#!/usr/bin/env python3
"""Operational helper for Nucleus workflows that do not fit Terraform state."""

from __future__ import annotations

import argparse
import csv
import json
import mimetypes
import os
import sys
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any, Dict, Iterable, List


class NucleusClient:
    def __init__(self, base_url: str, api_key: str) -> None:
        if not base_url:
            raise SystemExit("Set --base-url or NUCLEUS_BASE_URL.")
        if not api_key:
            raise SystemExit("Set --api-key or NUCLEUS_API_KEY.")
        self.base_url = base_url.rstrip("/")
        self.api_key = api_key

    def request(
        self,
        method: str,
        path: str,
        body: Any = None,
        headers: Dict[str, str] | None = None,
        output: Path | None = None,
    ) -> Any:
        data = None
        request_headers = {
            "accept": "application/json",
            "x-apikey": self.api_key,
        }
        if headers:
            request_headers.update(headers)
        if body is not None:
            data = json.dumps(body).encode("utf-8")
            request_headers["content-type"] = "application/json"

        request = urllib.request.Request(
            self.base_url + path,
            data=data,
            headers=request_headers,
            method=method,
        )
        try:
            with urllib.request.urlopen(request, timeout=120) as response:
                payload = response.read()
                if output:
                    output.write_bytes(payload)
                    return {"downloaded": str(output), "bytes": len(payload)}
                if not payload:
                    return None
                content_type = response.headers.get("content-type", "")
                if "json" in content_type:
                    return json.loads(payload.decode("utf-8"))
                return payload.decode("utf-8", errors="replace")
        except urllib.error.HTTPError as err:
            detail = err.read().decode("utf-8", errors="replace")
            raise SystemExit(f"{method} {path} failed with HTTP {err.code}: {detail}") from err

    def get(self, path: str) -> Any:
        return self.request("GET", path)

    def post(self, path: str, body: Any = None) -> Any:
        return self.request("POST", path, body)

    def put(self, path: str, body: Any) -> Any:
        return self.request("PUT", path, body)


def print_json(value: Any) -> None:
    print(json.dumps(value, indent=2, sort_keys=True))


def read_records(path: Path) -> List[Dict[str, str]]:
    if path.suffix.lower() == ".json":
        data = json.loads(path.read_text())
        if not isinstance(data, list):
            raise SystemExit("JSON input must be a list of objects.")
        return data
    with path.open(newline="") as handle:
        return list(csv.DictReader(handle))


def chunks(records: List[Dict[str, Any]], size: int) -> Iterable[List[Dict[str, Any]]]:
    for index in range(0, len(records), size):
        yield records[index : index + size]


def cmd_list_projects(client: NucleusClient, _args: argparse.Namespace) -> None:
    print_json(client.get("/projects"))


def cmd_list_assets(client: NucleusClient, args: argparse.Namespace) -> None:
    query = ""
    params = {}
    if args.limit:
        params["limit"] = str(args.limit)
    if args.offset:
        params["offset"] = str(args.offset)
    if params:
        query = "?" + urllib.parse.urlencode(params)
    print_json(client.get(f"/projects/{args.project_id}/assets{query}"))


def cmd_nql(client: NucleusClient, args: argparse.Namespace) -> None:
    body = {"query": args.query}
    if args.dataset:
        body["dataset"] = args.dataset
    print_json(client.post("/nql/query", body))


def cmd_bulk_asset_metadata(client: NucleusClient, args: argparse.Namespace) -> None:
    records = read_records(args.file)
    updates: List[Dict[str, Any]] = []
    for row in records:
        asset_id = row.pop(args.asset_id_column, None)
        if not asset_id:
            raise SystemExit(f"Missing asset ID column {args.asset_id_column!r} in row: {row}")
        metadata = {key: value for key, value in row.items() if value is not None}
        updates.append({"asset_id": asset_id, "asset_info": metadata})

    results = []
    for batch in chunks(updates, args.batch_size):
        results.append(client.put(f"/projects/{args.project_id}/assets/bulk", {"assets": batch}))
    print_json({"batches": len(results), "assets": len(updates), "responses": results})


def cmd_upload_scan(client: NucleusClient, args: argparse.Namespace) -> None:
    # Nucleus commonly supports file-in-body scan uploads for integrations and custom imports.
    # This command streams the file body without multipart encoding.
    content_type = mimetypes.guess_type(args.file.name)[0] or "application/octet-stream"
    path = f"/projects/{args.project_id}/scans?{urllib.parse.urlencode({'file_in_body': 'true', 'scan_type': args.scan_type})}"
    data = args.file.read_bytes()
    request = urllib.request.Request(
        client.base_url + path,
        data=data,
        headers={
            "accept": "application/json",
            "content-type": content_type,
            "x-apikey": client.api_key,
        },
        method="POST",
    )
    try:
        with urllib.request.urlopen(request, timeout=300) as response:
            payload = response.read()
            print(payload.decode("utf-8", errors="replace"))
    except urllib.error.HTTPError as err:
        detail = err.read().decode("utf-8", errors="replace")
        raise SystemExit(f"scan upload failed with HTTP {err.code}: {detail}") from err


def cmd_data_exports(client: NucleusClient, args: argparse.Namespace) -> None:
    print_json(client.get(f"/projects/{args.project_id}/dataexport"))


def cmd_download_export(client: NucleusClient, args: argparse.Namespace) -> None:
    result = client.request(
        "POST",
        f"/projects/{args.project_id}/dataexport/{args.file_id}",
        body={},
        headers={"accept": "application/zip"},
        output=args.output,
    )
    print_json(result)


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description="Manage Nucleus workflows that are intentionally outside Terraform.")
    parser.add_argument("--base-url", default=os.getenv("NUCLEUS_BASE_URL"))
    parser.add_argument("--api-key", default=os.getenv("NUCLEUS_API_KEY"))
    subparsers = parser.add_subparsers(dest="command", required=True)

    list_projects = subparsers.add_parser("list-projects")
    list_projects.set_defaults(func=cmd_list_projects)

    list_assets = subparsers.add_parser("list-assets")
    list_assets.add_argument("project_id")
    list_assets.add_argument("--limit", type=int)
    list_assets.add_argument("--offset", type=int)
    list_assets.set_defaults(func=cmd_list_assets)

    nql = subparsers.add_parser("nql")
    nql.add_argument("query")
    nql.add_argument("--dataset")
    nql.set_defaults(func=cmd_nql)

    bulk_metadata = subparsers.add_parser("bulk-asset-metadata")
    bulk_metadata.add_argument("project_id")
    bulk_metadata.add_argument("file", type=Path)
    bulk_metadata.add_argument("--asset-id-column", default="asset_id")
    bulk_metadata.add_argument("--batch-size", type=int, default=100)
    bulk_metadata.set_defaults(func=cmd_bulk_asset_metadata)

    upload_scan = subparsers.add_parser("upload-scan")
    upload_scan.add_argument("project_id")
    upload_scan.add_argument("scan_type")
    upload_scan.add_argument("file", type=Path)
    upload_scan.set_defaults(func=cmd_upload_scan)

    data_exports = subparsers.add_parser("data-exports")
    data_exports.add_argument("project_id")
    data_exports.set_defaults(func=cmd_data_exports)

    download_export = subparsers.add_parser("download-export")
    download_export.add_argument("project_id")
    download_export.add_argument("file_id")
    download_export.add_argument("output", type=Path)
    download_export.set_defaults(func=cmd_download_export)

    return parser


def main() -> None:
    parser = build_parser()
    args = parser.parse_args()
    client = NucleusClient(args.base_url, args.api_key)
    args.func(client, args)


if __name__ == "__main__":
    main()
