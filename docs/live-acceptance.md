# Live acceptance

## Runtime-key IP allowlist: 2026-11-13

Terraform 1.15.3 passed live `opper_api_key.allowed_ips` acceptance against
`api.opper.ai` in JC-ControlPlane, formerly Jctest. An isolated filesystem mirror
installed provider revision `eed67e5` (client increment `cde0cac`), binary SHA-256
`f8bcf9171f5f887b5095998a0a91869676cb2fb031c4d95518601f6075438f1d`.
The attribute is unreleased and is not included in v0.1.0.

The workflow created one project and runtime key with a `/32` entry canonicalized
to its host address. An in-place allowlist update, explicit `[]` clearing and
re-enabling restrictions preserved the key ID and one-time secret. Actual state
removal and metadata-only import produced an unchanged plan with the policy
omitted and without recovering the secret. A rotation plan with the list omitted
was refused. Supplying the explicit policy allowed create-before-destroy rotation:
the replacement had a new ID and secret, and the original key was absent.

Unbilled `GET /v3/models?include=route` requests verified runtime enforcement,
with one attempt per stage:

| Stage | Result |
|---|---|
| Initial restriction | HTTP 403, `ip_not_allowed` |
| Explicitly cleared list | HTTP 200 |
| Restriction re-enabled | HTTP 403, `ip_not_allowed` |

No paid model calls or inference were performed. The existing approved management
key was reused without changes; no management key was created. After destroy, both
runtime keys and the fixture project were absent, Terraform state was empty and
the exact original project inventory was restored. Local state, backups, saved
plans and the temporary installation/mirror were removed. Redacted logs and safe
proof were retained privately. The soft-deleted fixture project and normal audit
history remain; the workflow did not use idempotency receipts.

Provider HTTP writes and audit-event counts were not instrumented. The run was
not repeated on Evroc and did not measure worst-case cache propagation or inject
transport/concurrency failures. Runtime authentication caches can still delay
allowlist changes by up to one minute. Local CLI and HTTP tests separately cover
malformed responses, failed operations, drift, recovery and replacement refusal.
The allowlist lifecycle suite also passed on the minimum supported Terraform
1.11.4. Full provider race tests, packaging and example validation passed. This
acceptance did not publish a release.

## Atomic initial project access: 2026-11-13

Terraform 1.15.3 passed live `opper_project.initial_access` acceptance against
`api.opper.ai` in the disposable JC-Enterprise organization. The run used a
locally packaged build of provider revision `7d14e07`, with binary SHA-256
`231678633c05239173c2a9ad763ef5cf413b2080c67d77828da83237513a89d8`.
This feature is not included in the published v0.1.0 provider.

The prerequisite [backend PR #6181](https://github.com/opper-ai/opper/pull/6181)
merged as `1f2fe212b8fefbd15e4f3a5a194da989d8c1b5ff`. API and worker
rollouts completed in EKS and Evroc in the
[production workflow](https://github.com/opper-ai/opper/actions/runs/43432725525).
Both public hosts returned healthy responses, published the dedicated creation
path in OpenAPI and refused unauthenticated access. The authenticated Terraform
workflow ran on `api.opper.ai`; it was not repeated on Evroc.

One apply created an unassigned custom role granting only `projects:read` and a
project with initial Restricted access through that role. The role key became
known during the apply. Independent reads confirmed the complete Restricted policy.
Subsequent no-op plans, a metadata edit and removal of the creation-history
attribute all preserved that policy. Exact-UUID project import recovered only
metadata and produced an unchanged plan without inventing creation history.
Destroy removed the project before the custom role and left empty Terraform
state. Original project and role inventories matched their starting values.
No inference, runtime-key creation or member-role assignment was performed.

The temporary, one-day management key used eight scoped permissions. Cleanup
disabled it in the platform, verified HTTP 401 with its former credential and
removed the local credential. Retained records are one custom-role creation
receipt, the soft-deleted Restricted project row, normal audit history and the
disabled management-key record. Credentials, private identifiers and raw
artifacts remain outside Git.

Live provider HTTP requests were not instrumented, and no public audit API was
queried. This record does not claim live request or audit-event counts, or live
concurrency/transport-fault injection. The counted request/audit and atomic
visibility checks below are separate local integration evidence. No new provider
version was published by this acceptance run.

## Atomic initial project access: local verification, 2026-11-13

The unreleased `opper_project.initial_access` increment passed against the actual
Management Surface, stored management-key authentication and a task-owned,
migrated PostgreSQL database. This was a local cross-repository workflow, not
production acceptance. Terraform 1.15.3 installed the task-built provider through
an isolated filesystem mirror, without development overrides.

One apply created an Enterprise custom role and a project with initial Restricted
role and member grants; the role key became known during that apply. Exactly one
`POST /management/v1/projects/with-access` created the project, with no legacy
project-create fallback. No-op plans and an in-place metadata update preserved
the policy. A separate real API policy edit remained unchanged by refresh and
planning, confirming that the stored creation intent is not live policy ownership.

Project UUID import recovered metadata without inventing creation history. An
explicit `opper_project_access` import then adopted the current policy for a
conditional update. Final destroy retained the policy resource's normal behavior,
deleted the project before its custom role, retired the deleted-project role
reference and left empty Terraform state. The backend recorded one transactional
project-creation audit. Synthetic fixtures were cleaned up; no inference or
production calls were made.

Separate tests cover malformed and ambiguous REST/MCP intent, unsupported-server
refusal, permission revocation and expiry after lock waits, atomic visibility,
recipient/audit rollback, seed-change refusal and state-only history removal.
The prerequisite Management API/MCP endpoint subsequently deployed in both
regions, and live acceptance passed as recorded above. No additional provider
version was published by these local checks.

## Organization model list: 2026-11-04

`TestAccOrganizationModelListResource` passed against Jctest's public Management API in 2.30 seconds after [backend PR #5834](https://github.com/opper-ai/opper/pull/5834) merged as `904ddb691539711355446f19b802a9e2bb827dbc`. The deployed descendant image `1876ea4a8b725bd7699cef3af9519b079f00d9f8` contains that merge; its only additional change is the evroc CNPG infrastructure manifest. API and worker rollout jobs completed successfully in both EKS and evroc in [the production workflow](https://github.com/opper-ai/opper/actions/runs/41816442686).

The live Terraform workflow adopted the existing setting, checked an unchanged plan, updated to `simplified`, imported by organization UUID, and destroyed the resource while confirming the remote preference remained `simplified`. Acceptance cleanup then explicitly restored the original `all` preference. The data source read the same organization setting. Local real-backend/CLI tests separately cover drift correction, scope refusal/recovery and transactional audit.

Public health and OpenAPI checks passed. The Management MCP catalog contained both new tools; actual read and set calls returned the verified test organization and requested preference. A temporary project-owned runtime key read the compat catalog in all three modes, and each default listing matched its corresponding explicit `view` response:

| Preference | Advertised entries |
|---|---:|
| `all` | 1,260 |
| `simplified` | 326 |
| `recommended` | 22 |

The temporary project and key were removed. Original project/key/rule/route inventory and webhook overviews were unchanged, and the organization preference was restored to `all`. No inference or webhook deliveries were requested. This live check verifies model discovery behavior; execution eligibility remains covered separately by backend tests. Credentials and raw logs stayed private and outside Git.

## Baseline: 2026-11-03

The provider's five opt-in acceptance suites passed against the public Opper Management API in a confirmed test organization on Control Plane. Each suite used uniquely named, task-owned resources and ran separately with a freshly executed Terraform workflow (`-count=1`). Credentials were supplied privately through the environment, outside source control.

| Suite | Result | Live workflow exercised |
|---|---|---|
| `TestAccProjectResource` | Pass | Create, unchanged plan, rename, description update/clear, UUID import, API-driven drift correction, external deletion/recreation and destroy. |
| `TestAccAPIKeyResource` | Pass | Project-owned key creation, metadata-only import, unchanged plans, rotation with `create_before_destroy`, API verification that the new key exists and the old key is revoked, and cleanup of key and parent project. |
| `TestAccRuleResource` | Pass | Task-project scope, retention rule creation, disabled/enabled/disabled transitions, retention configuration PATCH, API verification, unchanged plan, semantic JSON import and cleanup of rule and parent project. |
| `TestAccDynamicRouteResource` | Pass | Draft creation, description/graph PUTs, independent label PATCHes, field clearing, precise draft-revision changes, stable identity, unchanged plans, semantic import and deletion. No active version was created. |
| `TestAccDynamicRouteDeploymentResource` | Pass | Create and activate v1, unchanged plan, draft revision update to v2, disable with no active version, re-enable as v3, exact active-version import and destroy. Original inventory restored. |

Before and after each suite, project, key, rule and route inventories were checked. The original project and runtime key remained; all task-created projects, keys, rules and routes were removed. Management API access was verified against a known project in the selected organization before each run.

No model inference was performed. The baseline four suites created no active route versions; the conditional deployment suite activated only its uniquely named temporary route and removed that route afterward. The rule test changed only its own temporary project's policy. The dedicated management credential remains outside the repository for subsequent authorized acceptance runs.

## Project webhooks: 2026-11-04

`TestAccProjectWebhookResource` passed against the public Management API in Jctest in 4.88 seconds. It created a fresh project, verified its initial webhook overview had no URL or signing secret, set the first URL, checked an unchanged plan, updated the URL, imported by project UUID, corrected an API-driven external edit, and removed only the webhook resource before deleting the parent project.

The first URL write initialized the signing secret, as the API specifies. Subsequent reads, URL updates, import and URL clearing retained that same secret creation timestamp and created no rotation overlap. The test never retrieved a secret value or invoked the secret-rotation or test-delivery endpoints. No inference or webhook delivery was requested.

Before and after inventory remained one original project, one original runtime key, zero rules and zero routes. Original runtime-key metadata and the original project's complete webhook overview were unchanged. All task-created resources were removed. Credentials, Terraform state and raw logs stayed outside the repository.

Local Terraform CLI tests additionally cover refusing pre-existing URLs (including an exact match), invalid imports, project replacement/deletion, API refusals, interrupted initial writes with explicit import recovery, and refusing destroy after both ordinary external URL drift and an edit between refresh and deletion. The live run does not inject transport or concurrency faults. URL writes have no atomic conditional-update API.

## Member data sources: 2026-11-04

`TestAccMemberDataSources` passed against Jctest's public Management API in 1.31 seconds using a dedicated management key with only `members:read`. The Terraform configuration contained only data sources: organization member listing, lookup of an existing member by UUID, case-insensitive exact email lookup, and an unchanged plan. The live organization had one existing member; its UUID and personal details were kept out of this record.

Complete member metadata before and after the test matched. Existing projects, runtime keys, rules, routes and webhook overviews also matched. No invitations, member removals, role changes, inference or webhook deliveries were requested. The newly authorized read-only test credential was saved privately and retained for future acceptance runs; the original acceptance key's permissions were unchanged.

Local Terraform CLI tests additionally cover missing/ambiguous members, empty collections, metadata changes, deterministic ordering, selectors deferred until apply, API failures and membership disappearance. These transitions were not induced in the live organization. Client tests reject malformed or incomplete member lists before a lookup can select anyone.

## Deployment rollout verification

The conditional deployment suite ran after [backend PR #5814](https://github.com/opper-ai/opper/pull/5814) was merged as `bfdfd7a358d0f756c85f40805fd60d8de1769dc9` and that exact image completed rollout for the API and workers in both EKS and evroc.

Authenticated checks against the public API verified healthy service, all three new OpenAPI paths, required deployment preconditions, and the pure receipt endpoint's typed `deployment_receipt_not_found` response. The live management MCP catalog advertised `create_dynamic_route_deployment`, `undeploy_dynamic_route` and `get_dynamic_route_deployment`, including the mandatory deployment arguments.

The deployment acceptance suite passed in 4.38 seconds using the current catalog model `cerebras/gpt-oss-120b`. It made no inference calls. Before and after inventory was one project, one original runtime key, zero rules and zero routes; the original key metadata remained unchanged. Credentials, raw logs and Terraform state remain private and outside Git.

## Test correction found by the live run

The first rule import check failed because the API serialized the same JSON object in a different field order from Terraform's `jsonencode`. Provider semantic behavior was unchanged. The import assertion now compares JSON meaning, with unit cases proving that actual policy changes, additional fields, invalid JSON and null are rejected. The corrected live suite passed.

## Limits and remaining work

These results validate the listed workflows, not every rule configuration, account plan or failure scenario. Local tests separately cover failures, drift, normalization, concurrent edits and one-time-secret recovery. Rule writes still require the appropriate plan and all tests require the documented management scopes.

The complete example validates against the provider binary; it has not been applied as a single combined live configuration. The new conditional deployment resource has local HTTP-fixture and real PostgreSQL/backend/Terraform CLI verification. Its live acceptance passed after the conditional backend API rollout, as recorded above. The live run does not exercise transport-loss or concurrency fault injection; those paths are verified locally against HTTP fixtures and real PostgreSQL. Membership management and the other API gaps remain in the [coverage plan](coverage.md).

The tested baseline and this validation record are published in the private [GitHub repository](https://github.com/opper-ai/terraform-provider-opper). Terraform Registry releases have not been published.
## Custom-model lifecycle: 2026-11-05

`TestAccCustomModelResource` passed against Jctest's public Management API at `api.opper.ai` in 5.38 seconds, with race detection enabled, on provider revision `ce6fa9c`. The separately approved key has only `custom_models:read`, `custom_models:write`, `custom_models:update`, and `custom_models:delete`. Its organization and exact grants were independently verified in the platform UI; the credential remains private and outside the repository.

The subsequent input-validation fixes are verified locally with real Terraform applies: oversized ASCII/multibyte credentials and Unicode-only blank names send no mutation, retain no pending operation, and accept corrected inputs without import or state repair. Credential checks also cover saved-plan applies and valid boundary-sized inputs. The client explicitly identifies validation failures before an HTTP request, keeping them separate from uncertain writes. The production lifecycle run was not repeated for these validation-before-HTTP changes.

The real Terraform workflow created one dummy default-endpoint OpenAI definition, checked an unchanged plan, renamed it, rotated a dummy credential by increasing the explicit version, imported by UUID, checked another unchanged plan, and destroyed the model. Both custom-model data sources ran in the same configuration. Saved states omitted the write-only credential, and the separate import state started at credential version zero.

Complete model metadata and the existing project, runtime-key, rule, route and webhook inventories matched before and after. Custom-model inventory remained empty, and an explicit post-destroy state read returned 404 for the test UUID. Pure recovery retained one creation receipt with the original initial token and two update receipts; all reported `resource_exists:false`, and both update receipts reported `result_matches_current_state:false`. The approved test key, receipts and normal audit history remain. Audit-event counts were not independently queried.

The prerequisite [backend PR #5902](https://github.com/opper-ai/opper/pull/5902) merged as `ed2590333291657b1683f2bf5094d226902fb8e9`. That exact API/worker image completed rollout in EKS and evroc in [the production workflow](https://github.com/opper-ai/opper/actions/runs/42030949580). Public health and the published creation-state contract passed on both endpoints. Authenticated pure recovery and MCP tool/scope checks passed on the primary endpoint; the existing Jctest key returned 401 on evroc, so authenticated evroc behavior and Terraform acceptance were not verified there.

No provider probe or inference was requested. Live acceptance did not inject transport loss, concurrent edits or signing-key rotation. Failure handling has separate local fixture and backend coverage, including a real Management API/PostgreSQL end-to-end workflow for stale-plan refusal and hidden edits. API/MCP acceptance of earlier surfaces is separate evidence from this Terraform lifecycle run. To repeat the suite, obtain authorization and supply the disposable organization's key privately:

```sh
TF_ACC=1 OPPER_TEST_DISPOSABLE_ORG=1 OPPER_TEST_CUSTOM_MODEL_ACCEPTANCE=1 \
  go test ./internal/provider -run '^TestAccCustomModelResource$' -count=1 -v
```

`OPPER_TEST_ORGANIZATION_UUID` records the independently verified organization identity. A broad legacy `TestAcc` run does not enable this suite without its custom-model opt-in. Existing API/MCP creation/update/deletion acceptance does not replace this Terraform workflow.

## Custom-role lifecycle: 2026-11-06

Terraform on provider revision `d334e0d` passed the custom-role lifecycle against the public Management API in a disposable Enterprise organization. The backend migration and rollout completed in EKS and Evroc after [backend PR #5919](https://github.com/opper-ai/opper/pull/5919) merged as `bacd30714`. [Production workflow](https://github.com/opper-ai/opper/actions/runs/42194679596)

The run created one unassigned custom role, verified an unchanged plan, and updated its grants. A conditional API edit to that same fixture made an earlier saved plan stale. Terraform received HTTP `409`, and a read confirmed the edit was preserved. Import restored the reviewed definition to Terraform state, the next plan was unchanged, and destroy removed the role. The original catalog matched before and after. Three operation receipts retained their original proofs and reported the resource absent after deletion.

The temporary key had only `roles:read`, `roles:write`, and `roles:delete`. After cleanup, self-disable returned `204` and the catalog rejected the disabled token with `401`.

## Member-role assignment: 2026-11-06

Terraform on `d334e0d` created one custom role with the built-in Viewer grants and assigned it to a disposable Viewer in the same apply. The member-role data source observed the new assignment and the next plan showed no changes. Destroy restored the pinned Viewer role before deleting the custom role. Reads confirmed the stored and effective assignments were back to Viewer and the full role catalog matched its starting state.

The role creation, member assignment, and Viewer restoration receipts retained their proofs. The temporary key had `roles:read`, `roles:write`, `roles:delete`, `member_roles:read`, and `member_roles:write`. Self-disable returned `204`, the catalog then returned `401`, and the local key file was removed. Effective permission changes and project eligibility were exercised separately in the local Management API and PostgreSQL run.

## Complete example: 2026-11-06

Terraform 1.15.3 with provider revision `f8bf44b` applied the [complete example](../examples/complete) in Jctest using unique fixture names. With the budget and deployment enabled, one apply created the project, project-owned key, budget rule, route draft and exact-revision deployment. The next plan showed no changes. Destroy removed all five resources and left Terraform state empty. The project, key, rule and route inventories matched their starting state. The run did not invoke the model.

The first attempt exposed a draft that the live API could save but could not deploy. A pool requires at least two models, and the example supplied one. Cleanup restored the starting inventory before the example was rerun with a single model node.

## Project access: local verification, 2026-11-11

This is local integration evidence, not production write acceptance. The real
Terraform CLI and provider called the mounted Management API with a stored,
scoped test key against disposable PostgreSQL. Seventeen CLI steps produced
47 authenticated Management requests and six atomic policy audit records.
Native session reads verified allowed and denied member access after role
grants, direct grants, revocation and explicit restoration of Organization mode.

The workflow covered unchanged plans, import, stale saved plans after another
writer's edit, and membership removal that cascaded a grant without increasing
the project revision. Saved plans did not overwrite those changes. Disabling
policy writes, removing the key's write scope and disabling its credential
refused the relevant operations. Destroy retained the Restricted policy and
sent no network request. Audit attribution distinguished five management-key
changes from the external human edit. Synthetic fixtures and local credentials
were cleaned up.

Provider tests separately exercise uncertain and malformed mutation responses,
organization mismatches, invalid inputs, fixed adopted identities, and an
Organization-to-Restricted-to-Organization edit after a saved adoption plan.
They use the real Terraform CLI with HTTP fixtures and do not claim production
behavior. Production policy writes, grant/revoke acceptance and controlled
activation remain pending in the project-permissions rollout.

## Project access levels: local verification, 2026-12-02

This is local integration evidence, not live acceptance. The real Terraform
CLI and a local build of the provider called the Management API handlers of
[Opper PR #6728](https://github.com/opper-ai/opper/pull/6728) (unmerged at the
time) with a stored, scoped test key against disposable PostgreSQL.

The run created a project with `initial_access` levels and read them back from
the API. On an existing project it adopted a policy without levels, then set
`role_levels`, got an empty plan, planned and restored a managed level that was
changed directly in the database, left an unmanaged member level changed the
same way untouched, and stopped managing levels without a write. It imported
the first project's policy, adopted its matching levels without a write, and a
map that did not match its set failed at plan time. The database and
credentials were disposable and removed afterwards.

Provider tests separately use HTTP fixtures for an API that predates levels,
stale saved plans after a level change, and state written before the
attributes existed. No request was sent to `api.opper.ai` or Evroc. The
attributes were released in v0.4.0, after Opper PR #6728 was deployed in both
regions on 2026-12-02; no live acceptance run has followed.

## Project-access lifecycle: 2026-11-12

Terraform 1.15.3 with a fresh local development build of merged provider
revision `83adbef` passed bounded acceptance against `api.opper.ai`. A temporary
management key had only `project_access:read` and `project_access:write`. Policy
writes were enabled only for the designated personal test organization, and
all policy changes targeted one new empty fixture. No Registry release was used.

Import adopted its existing Restricted policy, the next plan was unchanged,
and a reviewed roles-only update succeeded. An Owner then added one controlled
Viewer grant through the native UI after an Organization-mode plan was saved.
Applying that exact old plan once failed with the provider's policy-precondition
diagnostic, before a save. This was not Terraform's state-serial refusal: the
local serial stayed unchanged, and independent reads preserved the Owner's
complete revision-5 policy.

Destroy with refresh disabled relinquished Terraform ownership while retaining
that Restricted policy, including both role and individual grants. Import then
adopted it again, and an explicitly reviewed Organization-mode update cleared
both grant lists at revision 6. A final retaining destroy left Terraform state
empty and the remote Organization policy unchanged.

Cleanup confirmed the temporary key disabled, its former credential returning
401, the local credential removed, and the write gate absent from the deployment
and all three Ready API pods. The 16 pre-existing projects were unchanged. The
empty fixture was retained in Organization mode, and native Viewer access was
restored. No inference was requested.

The existing local and native grant-matrix coverage was reused rather than
repeated. Evroc Terraform acceptance was deliberately omitted from this bounded
run; its native regional smoke check is separate evidence. Broader activation
and Registry publication remain separate decisions.
