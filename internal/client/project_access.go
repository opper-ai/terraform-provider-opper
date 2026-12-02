package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
)

// ProjectAccessPolicy is the complete organization-bound snapshot returned by
// both project-access operations. Its token describes an observation, not a
// credential or a promise that a particular writer produced the snapshot.
type ProjectAccessPolicy struct {
	OrganizationUUID string   `json:"organization_uuid"`
	ProjectUUID      string   `json:"project_uuid"`
	Mode             string   `json:"mode"`
	RoleKeys         []string `json:"role_keys"`
	UserUUIDs        []string `json:"user_uuids"`
	Revision         int64    `json:"revision"`
	ChangeToken      string   `json:"change_token"`
	// RoleLevels and UserLevels give each grant's level, member or admin, by
	// role key and member UUID. Both are nil unless the read or replacement
	// asked for levels, and then each names every entry of its list.
	RoleLevels map[string]string `json:"role_levels,omitzero"`
	UserLevels map[string]string `json:"user_levels,omitzero"`
}

// ProjectAccessInput replaces the whole policy using the token pinned by the
// reviewed plan. Empty grant slices are encoded as explicit arrays.
type ProjectAccessInput struct {
	Mode                string   `json:"mode"`
	RoleKeys            []string `json:"role_keys"`
	UserUUIDs           []string `json:"user_uuids"`
	ExpectedChangeToken string   `json:"expected_change_token"`
	// RoleLevels and UserLevels are optional, each on its own. A nil map is
	// not sent and Opper keeps the saved level of each recipient that stays;
	// a map must name every entry of its list.
	RoleLevels map[string]string `json:"role_levels,omitzero"`
	UserLevels map[string]string `json:"user_levels,omitzero"`
}

var projectAccessTokenRE = regexp.MustCompile(`^pav1_[A-Za-z0-9_-]{43}$`)
var errProjectAccessResponse = errors.New("Opper Management API returned an invalid or incomplete project access policy response")

var errProjectAccessLevelsUnsupported = errors.New("the Opper Management API refused the request for project access levels; it may predate role_levels and user_levels")

const maxProjectAccessInputBytes = 32768

// projectAccessLevelsQuery asks for role_levels and user_levels in the
// response. Without it the API returns the snapshot without them.
const projectAccessLevelsQuery = "?include=levels"

// projectAccessLevelsValid reports whether levels gives member or admin for
// every entry of the canonical list and for nothing else. Nil states no levels.
func projectAccessLevelsValid(recipients []string, levels map[string]string) bool {
	if levels == nil {
		return true
	}
	if len(levels) != len(recipients) {
		return false
	}
	for _, recipient := range recipients {
		if level := levels[recipient]; level != "member" && level != "admin" {
			return false
		}
	}
	return true
}

func projectAccessPath(projectUUID string) (string, error) {
	if !validCustomModelID(projectUUID) {
		return "", &localValidationError{message: "invalid project access project UUID"}
	}
	return "/management/v1/projects/" + projectUUID + "/access", nil
}

func projectAccessRecipientsValid(mode string, roles, users []string) bool {
	if mode != "organization" && mode != "restricted" || len(roles) > 500 || len(users) > 500 {
		return false
	}
	if mode == "organization" && (len(roles) != 0 || len(users) != 0) {
		return false
	}
	for _, role := range roles {
		if !assignableRole(role) {
			return false
		}
	}
	for _, user := range users {
		if !validCustomModelID(user) {
			return false
		}
	}
	return true
}

func canonicalProjectAccessRecipients(values []string) []string {
	result := append([]string{}, values...)
	slices.Sort(result)
	return slices.Compact(result)
}

func projectAccessInput(input ProjectAccessInput) (ProjectAccessInput, error) {
	if !projectAccessRecipientsValid(input.Mode, input.RoleKeys, input.UserUUIDs) || !projectAccessTokenRE.MatchString(input.ExpectedChangeToken) {
		return ProjectAccessInput{}, &localValidationError{message: "invalid project access replacement intent"}
	}
	input.RoleKeys = canonicalProjectAccessRecipients(input.RoleKeys)
	input.UserUUIDs = canonicalProjectAccessRecipients(input.UserUUIDs)
	if !projectAccessLevelsValid(input.RoleKeys, input.RoleLevels) || !projectAccessLevelsValid(input.UserUUIDs, input.UserLevels) {
		return ProjectAccessInput{}, &localValidationError{message: "project access levels must give member or admin for every role key and member UUID, and for nothing else"}
	}
	encoded, err := json.Marshal(input)
	if err != nil || len(encoded) > maxProjectAccessInputBytes {
		return ProjectAccessInput{}, &localValidationError{message: "project access replacement exceeds the request size limit"}
	}
	return input, nil
}

// decodeProjectAccessLevels reads one level object, which must name every
// recipient exactly once.
func decodeProjectAccessLevels(raw json.RawMessage, recipients []string) (map[string]string, error) {
	fields, err := customModelObject(raw, recipients...)
	if err != nil {
		return nil, errProjectAccessResponse
	}
	levels := make(map[string]string, len(fields))
	for recipient, value := range fields {
		level, err := customModelString(value)
		if err != nil {
			return nil, errProjectAccessResponse
		}
		levels[recipient] = level
	}
	if !projectAccessLevelsValid(recipients, levels) {
		return nil, errProjectAccessResponse
	}
	return levels, nil
}

// decodeProjectAccess accepts exactly the fields the request asked for: the
// two level objects with levels, and neither without.
func decodeProjectAccess(raw []byte, projectUUID string, levels bool) (ProjectAccessPolicy, error) {
	var result ProjectAccessPolicy
	envelope, err := customModelObject(raw, "meta", "data")
	if err != nil {
		return result, errProjectAccessResponse
	}
	names := []string{"organization_uuid", "project_uuid", "mode", "role_keys", "user_uuids", "revision", "change_token"}
	if levels {
		names = append(names, "role_levels", "user_levels")
	}
	fields, err := customModelObject(envelope["data"], names...)
	if err != nil {
		return ProjectAccessPolicy{}, errProjectAccessResponse
	}
	// The level objects are decoded strictly below, never into a map that
	// would keep one of two repeated keys.
	plain := struct {
		*ProjectAccessPolicy
		RoleLevels json.RawMessage `json:"role_levels"`
		UserLevels json.RawMessage `json:"user_levels"`
	}{ProjectAccessPolicy: &result}
	if json.Unmarshal(envelope["data"], &plain) != nil {
		return ProjectAccessPolicy{}, errProjectAccessResponse
	}
	var revision *int64
	if json.Unmarshal(fields["revision"], &revision) != nil || revision == nil || *revision < 0 {
		return ProjectAccessPolicy{}, errProjectAccessResponse
	}
	if !validCustomModelID(result.OrganizationUUID) || result.ProjectUUID != projectUUID || !projectAccessTokenRE.MatchString(result.ChangeToken) || result.RoleKeys == nil || result.UserUUIDs == nil || !projectAccessRecipientsValid(result.Mode, result.RoleKeys, result.UserUUIDs) {
		return ProjectAccessPolicy{}, errProjectAccessResponse
	}
	if !slices.Equal(result.RoleKeys, canonicalProjectAccessRecipients(result.RoleKeys)) || !slices.Equal(result.UserUUIDs, canonicalProjectAccessRecipients(result.UserUUIDs)) {
		return ProjectAccessPolicy{}, errProjectAccessResponse
	}
	if levels {
		if result.RoleLevels, err = decodeProjectAccessLevels(fields["role_levels"], result.RoleKeys); err != nil {
			return ProjectAccessPolicy{}, err
		}
		if result.UserLevels, err = decodeProjectAccessLevels(fields["user_levels"], result.UserUUIDs); err != nil {
			return ProjectAccessPolicy{}, err
		}
	}
	return result, nil
}

// GetProjectAccess performs one pure snapshot read. Failed or invalid reads
// must not be interpreted as an empty or Organization policy.
func (c *Client) GetProjectAccess(ctx context.Context, projectUUID string) (ProjectAccessPolicy, error) {
	path, err := projectAccessPath(projectUUID)
	if err != nil {
		return ProjectAccessPolicy{}, err
	}
	raw, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return ProjectAccessPolicy{}, err
	}
	return decodeProjectAccess(raw, projectUUID, false)
}

// GetProjectAccessLevels is GetProjectAccess with each grant's level. An API
// that predates levels refuses the request; it is never read as "no levels".
func (c *Client) GetProjectAccessLevels(ctx context.Context, projectUUID string) (ProjectAccessPolicy, error) {
	path, err := projectAccessPath(projectUUID)
	if err != nil {
		return ProjectAccessPolicy{}, err
	}
	raw, err := c.do(ctx, http.MethodGet, path+projectAccessLevelsQuery, nil)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusBadRequest {
			return ProjectAccessPolicy{}, fmt.Errorf("%w: %w", errProjectAccessLevelsUnsupported, err)
		}
		return ProjectAccessPolicy{}, err
	}
	return decodeProjectAccess(raw, projectUUID, true)
}

// ReplaceProjectAccess sends the reviewed whole-policy intent once. Conflicts,
// uncertain responses and transport failures never fetch a new token or retry
// the mutation. The caller verifies its configured organization before writing.
// An input that states levels gets them back in the returned snapshot.
func (c *Client) ReplaceProjectAccess(ctx context.Context, projectUUID string, input ProjectAccessInput) (ProjectAccessPolicy, error) {
	path, err := projectAccessPath(projectUUID)
	if err != nil {
		return ProjectAccessPolicy{}, err
	}
	input, err = projectAccessInput(input)
	if err != nil {
		return ProjectAccessPolicy{}, err
	}
	levels := input.RoleLevels != nil || input.UserLevels != nil
	if levels {
		path += projectAccessLevelsQuery
	}
	raw, err := c.do(ctx, http.MethodPut, path, input)
	if err != nil {
		return ProjectAccessPolicy{}, err
	}
	return decodeProjectAccess(raw, projectUUID, levels)
}
