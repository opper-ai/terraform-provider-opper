package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func projectAccessLevelsTestSnapshot() ProjectAccessPolicy {
	snapshot := projectAccessTestSnapshot()
	snapshot.RoleLevels = map[string]string{"admin": "member", "viewer": "admin"}
	snapshot.UserLevels = map[string]string{projectAccessTestUser: "member"}
	return snapshot
}

// Levels are asked for with include=levels and never otherwise, so a caller
// that states none sends the requests it always did.
func TestProjectAccessClientReadsAndReplacesLevelsOnRequest(t *testing.T) {
	current := projectAccessLevelsTestSnapshot()
	var requests, bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		answer := current
		if r.URL.RawQuery == "" {
			answer.RoleLevels, answer.UserLevels = nil, nil
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{}, "data": answer})
	}))
	defer server.Close()
	c, _ := New(server.URL, "test-key", "test")
	ctx := context.Background()
	plain, err := c.GetProjectAccess(ctx, projectAccessTestProject)
	if err != nil || plain.RoleLevels != nil || plain.UserLevels != nil {
		t.Fatalf("read without levels: %+v %v", plain, err)
	}
	leveled, err := c.GetProjectAccessLevels(ctx, projectAccessTestProject)
	if err != nil || !reflect.DeepEqual(leveled, current) {
		t.Fatalf("read with levels: %+v %v", leveled, err)
	}
	input := ProjectAccessInput{Mode: "restricted", RoleKeys: []string{"viewer", "admin", "viewer"}, UserUUIDs: []string{projectAccessTestUser}, ExpectedChangeToken: current.ChangeToken}
	if after, err := c.ReplaceProjectAccess(ctx, projectAccessTestProject, input); err != nil || after.RoleLevels != nil {
		t.Fatalf("replacement without levels: %+v %v", after, err)
	}
	input.RoleLevels = map[string]string{"viewer": "admin", "admin": "member"}
	after, err := c.ReplaceProjectAccess(ctx, projectAccessTestProject, input)
	if err != nil || !reflect.DeepEqual(after, current) {
		t.Fatalf("replacement with levels: %+v %v", after, err)
	}
	// An empty level object is still stated, for a list with no recipients.
	empty := ProjectAccessInput{Mode: "restricted", RoleKeys: []string{}, UserUUIDs: []string{}, ExpectedChangeToken: current.ChangeToken, RoleLevels: map[string]string{}}
	current.RoleKeys, current.UserUUIDs, current.RoleLevels, current.UserLevels = []string{}, []string{}, map[string]string{}, map[string]string{}
	if _, err = c.ReplaceProjectAccess(ctx, projectAccessTestProject, empty); err != nil {
		t.Fatalf("replacement with an empty level object: %v", err)
	}
	base := "/management/v1/projects/" + projectAccessTestProject + "/access"
	if !reflect.DeepEqual(requests, []string{"GET " + base, "GET " + base + "?include=levels", "PUT " + base, "PUT " + base + "?include=levels", "PUT " + base + "?include=levels"}) {
		t.Fatalf("unexpected requests: %v", requests)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(bodies[2]), &fields) != nil || len(fields) != 4 {
		t.Fatalf("replacement without levels did not contain exactly four fields: %s", bodies[2])
	}
	if !strings.Contains(bodies[3], `"role_levels":{"admin":"member","viewer":"admin"}`) || strings.Contains(bodies[3], "user_levels") {
		t.Fatalf("replacement did not carry exactly the stated levels: %s", bodies[3])
	}
	if !strings.Contains(bodies[4], `"role_levels":{}`) {
		t.Fatalf("empty level object was dropped: %s", bodies[4])
	}
}

func TestProjectAccessClientRejectsInvalidLevelsWithoutRequests(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer server.Close()
	c, _ := New(server.URL, "test-key", "test")
	token := projectAccessTestSnapshot().ChangeToken
	for label, levels := range map[string][2]map[string]string{
		"missing role":   {{"viewer": "admin"}, nil},
		"extra role":     {{"viewer": "admin", "admin": "member", "developer": "member"}, nil},
		"unknown level":  {{"viewer": "owner", "admin": "member"}, nil},
		"empty level":    {{"viewer": "", "admin": "member"}, nil},
		"missing member": {nil, {}},
		"other member":   {nil, {projectAccessTestProject: "admin"}},
	} {
		input := ProjectAccessInput{Mode: "restricted", RoleKeys: []string{"viewer", "admin"}, UserUUIDs: []string{projectAccessTestUser}, ExpectedChangeToken: token, RoleLevels: levels[0], UserLevels: levels[1]}
		if _, err := c.ReplaceProjectAccess(context.Background(), projectAccessTestProject, input); !IsLocalValidationError(err) {
			t.Fatalf("%s: invalid replacement levels were not refused locally: %v", label, err)
		}
		initial := InitialProjectAccess{Mode: "restricted", RoleKeys: input.RoleKeys, UserUUIDs: input.UserUUIDs, RoleLevels: levels[0], UserLevels: levels[1]}
		if _, err := c.CreateProjectWithAccess(context.Background(), "private", "", initial); !IsLocalValidationError(err) {
			t.Fatalf("%s: invalid initial levels were not refused locally: %v", label, err)
		}
	}
	if calls != 0 {
		t.Fatalf("invalid levels reached HTTP: %d", calls)
	}
}

func TestProjectAccessClientRejectsInvalidLevelSnapshots(t *testing.T) {
	b, _ := json.Marshal(projectAccessLevelsTestSnapshot())
	valid := string(b)
	roles, users := `"role_levels":{"admin":"member","viewer":"admin"}`, `"user_levels":{"`+projectAccessTestUser+`":"member"}`
	if !strings.Contains(valid, roles) || !strings.Contains(valid, users) {
		t.Fatalf("unexpected fixture encoding: %s", valid)
	}
	cases := map[string]string{
		"valid":               valid,
		"missing role levels": strings.Replace(valid, ","+roles, "", 1),
		"missing user levels": strings.Replace(valid, ","+users, "", 1),
		"null levels":         strings.Replace(valid, roles, `"role_levels":null`, 1),
		"array levels":        strings.Replace(valid, roles, `"role_levels":[]`, 1),
		"missing role":        strings.Replace(valid, roles, `"role_levels":{"viewer":"admin"}`, 1),
		"extra role":          strings.Replace(valid, roles, `"role_levels":{"admin":"member","viewer":"admin","developer":"admin"}`, 1),
		"duplicate role":      strings.Replace(valid, roles, `"role_levels":{"admin":"member","viewer":"admin","viewer":"member"}`, 1),
		"unknown level":       strings.Replace(valid, roles, `"role_levels":{"admin":"member","viewer":"owner"}`, 1),
		"null level":          strings.Replace(valid, roles, `"role_levels":{"admin":"member","viewer":null}`, 1),
		"number level":        strings.Replace(valid, roles, `"role_levels":{"admin":"member","viewer":1}`, 1),
		"other member":        strings.Replace(valid, users, `"user_levels":{"`+projectAccessTestProject+`":"member"}`, 1),
		"duplicate levels":    strings.Replace(valid, roles, roles+","+roles, 1),
	}
	for label, body := range cases {
		t.Run(label, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				_, _ = fmt.Fprintf(w, `{"meta":{},"data":%s}`, body)
			}))
			defer server.Close()
			c, _ := New(server.URL, "test-key", "test")
			_, readErr := c.GetProjectAccessLevels(context.Background(), projectAccessTestProject)
			_, writeErr := c.ReplaceProjectAccess(context.Background(), projectAccessTestProject, ProjectAccessInput{Mode: "restricted", RoleKeys: []string{"admin", "viewer"}, UserUUIDs: []string{projectAccessTestUser}, ExpectedChangeToken: projectAccessTestSnapshot().ChangeToken, RoleLevels: map[string]string{"admin": "member", "viewer": "admin"}})
			for _, err := range []error{readErr, writeErr} {
				if label == "valid" && err != nil {
					t.Fatalf("valid response refused: %v", err)
				}
				if label != "valid" && (err == nil || IsLocalValidationError(err)) {
					t.Fatalf("invalid response must remain an uncertain result: %v", err)
				}
			}
			// A caller that did not ask for levels refuses a response with them.
			if _, err := c.GetProjectAccess(context.Background(), projectAccessTestProject); err == nil {
				t.Fatal("levels accepted on a read that did not ask for them")
			}
			if calls != 3 {
				t.Fatalf("response triggered automatic retry or recovery: %d calls", calls)
			}
		})
	}
}

// An API from before levels answers 400 to the query. That is reported as
// such, once, and stays an API error.
func TestProjectAccessClientReportsAnAPIWithoutLevels(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	c, _ := New(server.URL, "test-key", "test")
	_, err := c.GetProjectAccessLevels(context.Background(), projectAccessTestProject)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest || !strings.Contains(err.Error(), "predate") || calls != 1 {
		t.Fatalf("unsupported levels not reported: %v after %d calls", err, calls)
	}
}

func TestCreateProjectWithAccessSendsStatedLevels(t *testing.T) {
	var payload string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		payload = string(raw)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{}, "data": Project{UUID: projectAccessTestProject, Name: "private", CreatedAt: "2026-11-13T00:00:00Z"}})
	}))
	defer server.Close()
	c, _ := New(server.URL, "test-key", "test")
	access := InitialProjectAccess{Mode: "restricted", RoleKeys: []string{"viewer", "admin"}, UserUUIDs: []string{projectAccessTestUser}, UserLevels: map[string]string{projectAccessTestUser: "admin"}}
	if _, err := c.CreateProjectWithAccess(context.Background(), "private", "", access); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload, `"user_levels":{"`+projectAccessTestUser+`":"admin"}`) || strings.Contains(payload, "role_levels") {
		t.Fatalf("creation did not carry exactly the stated levels: %s", payload)
	}
}
