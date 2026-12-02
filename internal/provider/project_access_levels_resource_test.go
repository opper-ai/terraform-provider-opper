package provider

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func projectAccessLevelsCLIConfig(api *projectAccessTestAPI, roles, users, levels string) string {
	return fmt.Sprintf(`provider "opper" {
 management_api_key = "op-mak-local-test"
 base_url = %q
}
resource "opper_project_access" "test" {
 organization_uuid = %q
 project_uuid = %q
 mode = "restricted"
 role_keys = %s
 user_uuids = %s
 %s
}
`, api.server.URL, projectAccessTestOrg, projectAccessTestProject, roles, users, levels)
}

// forgetLevelAttributes rewrites the saved state as a provider from before
// levels wrote it: without role_levels and user_levels anywhere.
func forgetLevelAttributes(t *testing.T, h *customModelCLI) {
	t.Helper()
	path := filepath.Join(h.dir, "terraform.tfstate")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err = json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	removed := 0
	var strip func(any)
	strip = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			for _, name := range []string{"role_levels", "user_levels"} {
				if _, ok := v[name]; ok {
					delete(v, name)
					removed++
				}
			}
			for _, child := range v {
				strip(child)
			}
		case []any:
			for _, child := range v {
				strip(child)
			}
		}
	}
	strip(state["resources"])
	if removed != 2 {
		t.Fatalf("expected one pair of level attributes in state, removed %d", removed)
	}
	if raw, err = json.Marshal(state); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func assertProjectAccessLevels(t *testing.T, api *projectAccessTestAPI, roles, users map[string]string) {
	t.Helper()
	gotRoles, gotUsers := api.levels(projectAccessTestProject)
	if !reflect.DeepEqual(gotRoles, roles) || !reflect.DeepEqual(gotUsers, users) {
		t.Fatalf("saved levels = %v / %v; want %v / %v", gotRoles, gotUsers, roles, users)
	}
}

// A configuration without levels talks to Opper exactly as before, so it
// works against an API that predates them, and a level set elsewhere is
// neither drift nor overwritten.
func TestProjectAccessResourceWithoutLevelsIsUnchanged(t *testing.T) {
	api := newProjectAccessTestAPI(t)
	api.predatesLevels = true
	h := newCustomModelCLI(t, projectAccessCLIConfig(api, projectAccessTestOrg, projectAccessTestProject, "restricted", `["viewer", "developer"]`, fmt.Sprintf(`[%q]`, projectAccessTestUser)))
	h.run("", "", "apply", "-auto-approve", "-input=false", "-no-color")
	assertProjectAccessWrites(t, api, 1, 1)
	attrs := projectAccessAttributes(t, h)
	if attrs["role_levels"] != nil || attrs["user_levels"] != nil {
		t.Fatalf("unconfigured levels were stored: %#v", attrs)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(api.bodies[0]), &fields) != nil || len(fields) != 4 {
		t.Fatalf("replacement without levels did not contain exactly four fields: %s", api.bodies[0])
	}

	// A project admin is made in the dashboard. The token and revision move;
	// the plan stays empty and a later apply leaves the level alone.
	api.predatesLevels = false
	api.setLevel(projectAccessTestProject, "developer", "admin")
	api.setLevel(projectAccessTestProject, projectAccessTestUser, "admin")
	if out := h.run("", "", "plan", "-detailed-exitcode", "-input=false", "-no-color"); !strings.Contains(out, "No changes") {
		t.Fatal("a level changed elsewhere produced a plan for a configuration without levels")
	}
	h.write(projectAccessCLIConfig(api, projectAccessTestOrg, projectAccessTestProject, "restricted", `["viewer", "developer", "admin"]`, fmt.Sprintf(`[%q]`, projectAccessTestUser)))
	h.run("", "", "apply", "-auto-approve", "-input=false", "-no-color")
	assertProjectAccessWrites(t, api, 2, 2)
	assertProjectAccessLevels(t, api, map[string]string{"admin": "member", "developer": "admin", "viewer": "member"}, map[string]string{projectAccessTestUser: "admin"})

	// State written before the attributes existed plans cleanly.
	forgetLevelAttributes(t, h)
	if out := h.run("", "", "plan", "-detailed-exitcode", "-input=false", "-no-color"); !strings.Contains(out, "No changes") {
		t.Fatal("state from before levels produced a plan")
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.levelRequests != 0 {
		t.Fatalf("a configuration without levels asked for them %d times", api.levelRequests)
	}
}

func TestProjectAccessResourceLevelsLifecycle(t *testing.T) {
	api := newProjectAccessTestAPI(t)
	roles, users := `["viewer", "developer"]`, fmt.Sprintf(`[%q]`, projectAccessTestUser)
	roleLevels := `role_levels = { viewer = "member", developer = "admin" }`
	h := newCustomModelCLI(t, projectAccessLevelsCLIConfig(api, roles, users, roleLevels))
	h.run("", "", "apply", "-auto-approve", "-input=false", "-no-color")
	assertProjectAccessWrites(t, api, 1, 1)
	assertProjectAccessLevels(t, api, map[string]string{"developer": "admin", "viewer": "member"}, map[string]string{projectAccessTestUser: "member"})
	attrs := projectAccessAttributes(t, h)
	if !reflect.DeepEqual(attrs["role_levels"], map[string]any{"developer": "admin", "viewer": "member"}) || attrs["user_levels"] != nil {
		t.Fatalf("unexpected level state: %#v", attrs)
	}
	if !strings.Contains(api.bodies[0], `"role_levels":{"developer":"admin","viewer":"member"}`) || strings.Contains(api.bodies[0], "user_levels") {
		t.Fatalf("replacement did not carry exactly the configured levels: %s", api.bodies[0])
	}
	if out := h.run("", "", "plan", "-detailed-exitcode", "-input=false", "-no-color"); !strings.Contains(out, "No changes") {
		t.Fatal("unchanged levels did not produce an empty plan")
	}

	// A managed level changed elsewhere is drift, and apply restores it. The
	// member's level is not managed here and stays as it was set elsewhere.
	api.setLevel(projectAccessTestProject, "developer", "member")
	api.setLevel(projectAccessTestProject, projectAccessTestUser, "admin")
	if out := h.run("", "", "plan", "-input=false", "-no-color"); !strings.Contains(out, "role_levels") || strings.Contains(out, "user_levels") {
		t.Fatalf("level drift was not planned as a role_levels change:\n%s", out)
	}
	h.run("", "", "apply", "-auto-approve", "-input=false", "-no-color")
	assertProjectAccessWrites(t, api, 2, 2)
	assertProjectAccessLevels(t, api, map[string]string{"developer": "admin", "viewer": "member"}, map[string]string{projectAccessTestUser: "admin"})

	// Managing the member's level too.
	both := roleLevels + "\n user_levels = { \"" + projectAccessTestUser + "\" = \"member\" }"
	h.write(projectAccessLevelsCLIConfig(api, roles, users, both))
	h.run("", "", "apply", "-auto-approve", "-input=false", "-no-color")
	assertProjectAccessWrites(t, api, 3, 3)
	assertProjectAccessLevels(t, api, map[string]string{"developer": "admin", "viewer": "member"}, map[string]string{projectAccessTestUser: "member"})
	if attrs = projectAccessAttributes(t, h); !reflect.DeepEqual(attrs["user_levels"], map[string]any{projectAccessTestUser: "member"}) {
		t.Fatalf("member level not stored: %#v", attrs)
	}

	// A saved plan does not overwrite a level changed after it was reviewed.
	h.write(projectAccessLevelsCLIConfig(api, roles, users, `role_levels = { viewer = "admin", developer = "admin" }`+"\n user_levels = { \""+projectAccessTestUser+"\" = \"member\" }"))
	h.run("", "", "plan", "-out=reviewed.tfplan", "-input=false", "-no-color")
	api.setLevel(projectAccessTestProject, projectAccessTestUser, "admin")
	h.run("", `(?i)changed|conflict|stale|409|review`, "apply", "-input=false", "-no-color", "reviewed.tfplan")
	assertProjectAccessWrites(t, api, 3, 3)
	assertProjectAccessLevels(t, api, map[string]string{"developer": "admin", "viewer": "member"}, map[string]string{projectAccessTestUser: "admin"})

	// Import starts with levels unmanaged; the configuration adopts them in
	// its next plan and writes only what differs.
	h.run("", "", "state", "rm", "opper_project_access.test")
	h.run("", "", "import", "-input=false", "-no-color", "opper_project_access.test", projectAccessTestProject)
	if attrs = projectAccessAttributes(t, h); attrs["role_levels"] != nil || attrs["user_levels"] != nil {
		t.Fatalf("import invented managed levels: %#v", attrs)
	}
	h.write(projectAccessLevelsCLIConfig(api, roles, users, roleLevels))
	h.run("", "", "apply", "-auto-approve", "-input=false", "-no-color")
	assertProjectAccessWrites(t, api, 3, 3)
	if attrs = projectAccessAttributes(t, h); !reflect.DeepEqual(attrs["role_levels"], map[string]any{"developer": "admin", "viewer": "member"}) {
		t.Fatalf("matching levels were not adopted: %#v", attrs)
	}

	// Removing the arguments stops managing levels and keeps the saved ones.
	h.write(projectAccessLevelsCLIConfig(api, roles, users, ""))
	h.run("", "", "apply", "-auto-approve", "-input=false", "-no-color")
	assertProjectAccessWrites(t, api, 3, 3)
	assertProjectAccessLevels(t, api, map[string]string{"developer": "admin", "viewer": "member"}, map[string]string{projectAccessTestUser: "admin"})
	if attrs = projectAccessAttributes(t, h); attrs["role_levels"] != nil || attrs["user_levels"] != nil {
		t.Fatalf("levels still managed after removal: %#v", attrs)
	}
	if out := h.run("", "", "plan", "-detailed-exitcode", "-input=false", "-no-color"); !strings.Contains(out, "No changes") {
		t.Fatal("unmanaged levels produced a plan")
	}
}

func TestProjectAccessResourceRefusesLevelsThatDoNotMatchRecipients(t *testing.T) {
	api := newProjectAccessTestAPI(t)
	users := fmt.Sprintf(`[%q]`, projectAccessTestUser)
	for name, tc := range map[string]struct{ levels, want string }{
		"missing role":   {`role_levels = { viewer = "admin" }`, `Role levels must match role_keys`},
		"role not given": {`role_levels = { viewer = "admin", developer = "member", admin = "member" }`, `Role levels must match role_keys`},
		"missing member": {`user_levels = {}`, `Member levels must match user_uuids`},
		"other member":   {`user_levels = { "33333333-3333-4333-8333-333333333334" = "admin" }`, `Member levels must match user_uuids`},
		"unknown level":  {`role_levels = { viewer = "owner", developer = "member" }`, `(?s)role_levels.*(member|admin)`},
		"unknown role":   {`role_levels = { viewer = "admin", editor = "member" }`, `(?s)role_levels.*role`},
	} {
		t.Run(name, func(t *testing.T) {
			h := newCustomModelCLI(t, projectAccessLevelsCLIConfig(api, `["viewer", "developer"]`, users, tc.levels))
			h.run("", tc.want, "plan", "-input=false", "-no-color")
		})
	}
	assertProjectAccessWrites(t, api, 0, 0)
}

// An API from before levels refuses the request. The provider says so and
// writes nothing; it never treats the refusal as "no levels".
func TestProjectAccessResourceLevelsNeedAnAPIThatHasThem(t *testing.T) {
	api := newProjectAccessTestAPI(t)
	api.predatesLevels = true
	h := newCustomModelCLI(t, projectAccessLevelsCLIConfig(api, `["viewer"]`, `[]`, `role_levels = { viewer = "admin" }`))
	h.run("", `(?s)predate.*role_levels`, "apply", "-auto-approve", "-input=false", "-no-color")
	assertProjectAccessWrites(t, api, 0, 0)
	if projectAccessAttributes(t, h) != nil {
		t.Fatal("refused levels still created state")
	}
}
