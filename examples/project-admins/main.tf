# role_levels and user_levels need provider v0.4.0 or later and an Opper API
# with project access levels (https://github.com/opper-ai/opper/pull/6728),
# which the hosted Opper API has had since 2026-12-02.
terraform {
  required_version = ">= 1.11"
  required_providers {
    opper = { source = "opper-ai/opper" }
  }
}

# Supply OPPER_MANAGEMENT_API_KEY privately with projects:read/write/delete,
# project_access:read and project_access:write.
provider "opper" {}

variable "organization_uuid" {
  type        = string
  description = "UUID of the organization the management key belongs to."
}

variable "production_lead_uuid" {
  type        = string
  description = "UUID of the member who administers the production project."
}

# A new project that is Restricted, with its project admin, from creation.
# A project admin also manages the project's access, API keys and rules.
resource "opper_project" "production" {
  name        = "production"
  description = "Restricted from creation"

  initial_access = {
    mode       = "restricted"
    role_keys  = ["developer"]
    user_uuids = [var.production_lead_uuid]

    # Each map names every entry of its set.
    role_levels = { developer = "member" }
    user_levels = { (var.production_lead_uuid) = "admin" }
  }
}

# An existing project: every Developer may open it and administers it.
# Replace the UUID, and import the policy first if it is already Restricted.
resource "opper_project_access" "non_production" {
  organization_uuid = var.organization_uuid
  project_uuid      = "12345678-9abc-4def-8123-456789abcdef"
  mode              = "restricted"
  role_keys         = ["developer", "viewer"]
  user_uuids        = []

  role_levels = {
    developer = "admin"
    viewer    = "member"
  }
  # user_levels is omitted: member levels are not managed here.
}
