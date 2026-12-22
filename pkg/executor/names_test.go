package executor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/OctopusDeploy/cli/test/fixtures"
	"github.com/OctopusDeploy/cli/test/testutil"
)

type entity map[string]any

func newNamesTestClient(t *testing.T, responses map[string]any) (*client.Client, *[]string) {
	requested := &[]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/" || r.URL.Path == "/api" || r.URL.Path == "/api/Spaces-1" {
			_ = json.NewEncoder(w).Encode(testutil.NewRootResource())
			return
		}
		*requested = append(*requested, r.URL.Path)
		response, found := responses[r.URL.Path]
		if status, isStatus := response.(int); isStatus {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(entity{"ErrorMessage": http.StatusText(status)})
			return
		}
		if !found {
			w.WriteHeader(http.StatusNotFound)
			response = entity{"ErrorMessage": "Resource is not found"}
		}
		_ = json.NewEncoder(w).Encode(response)
	}))
	t.Cleanup(server.Close)

	serverUrl, err := url.Parse(server.URL)
	require.NoError(t, err)
	octopus, err := client.NewClientForTool(server.Client(), serverUrl, "API-XXXXXXXXXXXXXXXXXXXXXXXXXXXXX", "Spaces-1", "test")
	require.NoError(t, err)
	*requested = nil
	return octopus, requested
}

func TestResolveEnvironmentNames(t *testing.T) {
	const byID = "/api/Spaces-1/environments/Environments-1"
	const v2 = "/api/Spaces-1/environments/v2"

	tests := []struct {
		name      string
		input     []string
		responses map[string]any
		want      []string
		requested []string
		wantErr   string
	}{
		{name: "names are not looked up", input: []string{"Dev", "Environments"}, want: []string{"Dev", "Environments"}},
		{name: "nothing specified", input: nil, want: nil},
		{
			name: "an ID becomes the name, and the order is kept", input: []string{"Test", "environments-1 "},
			responses: map[string]any{"/api/Spaces-1/environments/environments-1": entity{"Id": "Environments-1", "Name": "Dev"}},
			want:      []string{"Test", "Dev"}, requested: []string{"/api/Spaces-1/environments/environments-1"},
		},
		{
			name: "the ID of an ephemeral environment", input: []string{"Environments-1"},
			responses: map[string]any{v2: entity{"Items": []entity{{"Id": "Environments-1", "Name": "pr-42"}}}},
			want:      []string{"pr-42"}, requested: []string{byID, v2},
		},
		{
			name: "something shaped like an ID that isn't one is sent as a name", input: []string{"Environments-1"},
			want: []string{"Environments-1"}, requested: []string{byID, v2},
		},
		{
			name: "a v2 endpoint that ignores the ID filter doesn't match the wrong environment", input: []string{"Environments-1"},
			responses: map[string]any{v2: entity{"Items": []entity{{"Id": "Environments-2", "Name": "pr-43"}}}},
			want:      []string{"Environments-1"}, requested: []string{byID, v2},
		},
		{
			name: "a failed lookup is reported", input: []string{"Environments-1"},
			responses: map[string]any{byID: http.StatusForbidden},
			requested: []string{byID}, wantErr: "cannot look up 'Environments-1': Octopus API error: Forbidden [] ",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			octopus, requested := newNamesTestClient(t, test.responses)
			names, err := resolveEnvironmentNames(octopus, "Spaces-1", test.input)
			if test.wantErr != "" {
				assert.EqualError(t, err, test.wantErr)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, test.want, names)
			assert.Equal(t, test.requested, *requested)
		})
	}
}

func TestResolveTenantNames(t *testing.T) {
	octopus, requested := newNamesTestClient(t, map[string]any{
		"/api/Spaces-1/tenants/Tenants-1": entity{"Id": "Tenants-1", "Name": "Coke"},
	})
	names, err := resolveTenantNames(octopus, "Spaces-1", []string{"Pepsi", "Tenants-1"})
	assert.NoError(t, err)
	assert.Equal(t, []string{"Pepsi", "Coke"}, names)
	assert.Equal(t, []string{"/api/Spaces-1/tenants/Tenants-1"}, *requested)
}

func TestResolveChannelName(t *testing.T) {
	octopus, _ := newNamesTestClient(t, map[string]any{
		"/api/Spaces-1/projects/Projects-1": fixtures.NewProject("Spaces-1", "Projects-1", "Fire Project", "Lifecycles-1", "ProjectGroups-1", ""),
		"/api/Spaces-1/channels/Channels-1": entity{"Id": "Channels-1", "Name": "Beta", "ProjectId": "Projects-1"},
		"/api/Spaces-1/channels/Channels-2": entity{"Id": "Channels-2", "Name": "Default", "ProjectId": "Projects-2"},
	})

	name, err := resolveChannelName(octopus, "Spaces-1", "Projects-1", "Channels-1")
	assert.NoError(t, err)
	assert.Equal(t, "Beta", name)

	name, err = resolveChannelName(octopus, "Spaces-1", "Projects-1", "Default")
	assert.NoError(t, err)
	assert.Equal(t, "Default", name)

	name, err = resolveChannelName(octopus, "Spaces-1", "Projects-1", "")
	assert.NoError(t, err)
	assert.Equal(t, "", name)

	_, err = resolveChannelName(octopus, "Spaces-1", "Projects-1", "Channels-2")
	assert.EqualError(t, err, "cannot look up 'Channels-2': channel does not belong to project 'Fire Project'")

	_, err = resolveChannelName(octopus, "Spaces-1", "Projects-404", "Channels-1")
	assert.ErrorContains(t, err, "cannot find project 'Projects-404'")
}
