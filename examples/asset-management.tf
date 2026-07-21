terraform {
  required_providers {
    nucleussec = {
      source = "example/nucleussec"
    }
  }
}

provider "nucleussec" {
  # Prefer environment variables for secrets:
  # export NUCLEUS_BASE_URL="https://nucleus-us1.nucleussec.com/nucleus/api"
  # export NUCLEUS_API_KEY="..."
}

data "nucleussec_project" "production" {
  name = "Production"
}

resource "nucleussec_asset_group" "engineering" {
  project_id = data.nucleussec_project.production.id
  name       = "Engineering"
}

resource "nucleussec_asset_group" "payments" {
  project_id = data.nucleussec_project.production.id
  name       = "Payments"
  parent_id  = nucleussec_asset_group.engineering.id
}

data "nucleussec_asset" "payments_api" {
  project_id = data.nucleussec_project.production.id
  id         = "123456"
}

resource "nucleussec_asset_metadata" "payments_api_context" {
  project_id = data.nucleussec_project.production.id
  asset_id   = data.nucleussec_asset.payments_api.id

  metadata = {
    "cmdb.owner"        = "payments"
    "cmdb.service_tier" = "critical"
    "nucleus.url"       = "https://catalog.example.com/services/payments-api"
  }
}
