# Terraform Provider for Nucleus Security

This repo is a proof of concept for managing any Terraform-shaped parts of
the Nucleus Security API.

A design choice has been to split this project in two:

- **Terraform provider** for durable, declarative asset-management configuration.
- **Python CLI** for operational workflows and high-volume data actions that do
  not fit Terraform state well.

The reason for the split is that Nucleus assets are often discovered and updated
by scanner imports, CMDB integrations, cloud feeds, FlexConnect uploads, and
other systems of record. Terraform is not a good fit for owning the entire
inventory.

## What Terraform Manages

The provider currently includes:

- `nucleussec_asset_group`
  - Manages asset groups.
  - Good Terraform fit because groups are durable project configuration used for
    ownership, access control, automation, and reporting.

- `nucleussec_asset_metadata`
  - Manages a Terraform-owned metadata overlay on an existing asset.
  - Does not own the asset lifecycle.
  - On destroy, it clears the metadata keys it managed by sending empty values.

Data sources:

- `nucleussec_project`
- `nucleussec_asset`
- `nucleussec_asset_group`

## What Python Manages

The Python CLI, `tools/nucleusctl.py`, handles workflows that are awkward or
unsafe to model as Terraform resources:

- Listing projects and assets.
- Running NQL queries.
- Bulk asset metadata updates.
- Uploading scan files.
- Listing and downloading data exports.

These are usually event-driven, bulk, or reporting workflows. They should be
repeatable and automatable, but not necessarily stored in Terraform state.

## Requirements

- Go 1.23 or newer.
- Terraform 1.0 or newer.
- Python 3.9 or newer.
- A Nucleus API key with access to the relevant project.

Set credentials with environment variables:

```sh
export NUCLEUS_BASE_URL="https://nucleus-us1.nucleussec.com/nucleus/api"
export NUCLEUS_API_KEY="..."
```

Your tenant URL may differ. Nucleus instance URLs commonly include a region and
instance number.

## Build the Provider

```sh
go mod download
go build -o terraform-provider-nucleussec
```

For local Terraform testing, place the provider binary in Terraform's local
plugin mirror path:

```sh
mkdir -p ~/.terraform.d/plugins/registry.terraform.io/example/nucleussec/0.0.1/darwin_arm64
cp terraform-provider-nucleussec ~/.terraform.d/plugins/registry.terraform.io/example/nucleussec/0.0.1/darwin_arm64/
```

Adjust the OS/architecture directory for your machine.

## Terraform Example

See [`examples/asset-management.tf`](examples/asset-management.tf).

Minimal shape:

```hcl
provider "nucleussec" {}

data "nucleussec_project" "production" {
  name = "Production"
}

resource "nucleussec_asset_group" "engineering" {
  project_id = data.nucleussec_project.production.id
  name       = "Engineering"
}

resource "nucleussec_asset_metadata" "app_context" {
  project_id = data.nucleussec_project.production.id
  asset_id   = "123456"

  metadata = {
    "cmdb.owner"        = "payments"
    "cmdb.service_tier" = "critical"
    "nucleus.url"       = "https://catalog.example.com/services/payments-api"
  }
}
```

## Python CLI Examples

List projects:

```sh
python3 tools/nucleusctl.py list-projects
```

List assets:

```sh
python3 tools/nucleusctl.py list-assets 123456 --limit 100
```

Run an NQL query:

```sh
python3 tools/nucleusctl.py nql "finding.severity = 'Critical'"
```

Bulk update asset metadata from CSV:

```sh
python3 tools/nucleusctl.py bulk-asset-metadata 123456 asset-metadata.csv
```

CSV shape:

```csv
asset_id,cmdb.owner,cmdb.service_tier,nucleus.url
1001,payments,critical,https://catalog.example.com/services/payments-api
1002,platform,high,https://catalog.example.com/services/platform-api
```

Upload a scan file:

```sh
python3 tools/nucleusctl.py upload-scan 123456 FLEXCONNECT ./scan.json
```

List data exports:

```sh
python3 tools/nucleusctl.py data-exports 123456
```

Download a data export:

```sh
python3 tools/nucleusctl.py download-export 123456 987654 ./asset-export.zip
```

## How to Use This Project to Manage Nucleus

Use this project as three layers:

1. **Nucleus remains the system of record for discovered security data.**
   Scanner results, findings, jobs, reports, connector activity, and live asset
   discovery continue to flow through Nucleus.

2. **Terraform owns stable governance structure.**
   Use Terraform for asset groups and carefully selected metadata keys that your
   platform/security team wants to declare in code.

3. **Python automates operational workflows.**
   Use `nucleusctl.py` for recurring or high-volume tasks, such as importing
   files, reconciling external metadata, querying NQL, and downloading exports.

This avoids the common failure mode of forcing Terraform to manage objects whose
state is supposed to change outside Terraform.

## Current API Assumptions

The public Nucleus API documentation lists endpoints for:

- `GET /projects`
- `POST /projects`
- `GET /projects/{project_id}`
- `GET /projects/{project_id}/assets`
- `POST /projects/{project_id}/assets`
- `GET /projects/{project_id}/assets/{asset_id}`
- `PUT /projects/{project_id}/assets/{asset_id}`
- `PUT /projects/{project_id}/assets/bulk`
- `GET /projects/{project_id}/assets/groups`
- `POST /projects/{project_id}/assets/groups`
- `DELETE /projects/{project_id}/assets/groups`
- `POST /nql/query`
- scan upload and data export endpoints

The public docs do not advertise an asset delete endpoint. For that reason, this
provider does not include a full asset lifecycle resource. It provides
`nucleussec_asset_metadata` instead.

Asset group update is also tenant-sensitive. The provider attempts
`PUT /projects/{project_id}/assets/groups` for updates, but if your tenant does
not support that endpoint, treat asset group renames or parent changes as
replace operations.

## Development

Format the project:

```sh
gofmt -w .
terraform fmt -recursive .
```

Run Go tests once tests are added:

```sh
go test ./...
```

Run the Python CLI help:

```sh
python3 tools/nucleusctl.py --help
```

## Next PoC Steps

- Validate request and response field names against your tenant-specific Swagger.
- Add acceptance tests against a sandbox Nucleus project.
- Add an import helper for existing asset groups.
- Consider resources for asset processing rules and team-to-asset-group access
  after confirming their API schemas.
- Keep findings, scans, jobs, exports, and connector activity in Python or a
  workflow runner rather than Terraform.

## License

MIT.
