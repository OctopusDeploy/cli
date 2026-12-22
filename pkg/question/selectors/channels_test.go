package selectors

import (
	"net/url"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/channels"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/stretchr/testify/assert"

	octopusApiClient "github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"

	"github.com/OctopusDeploy/cli/test/fixtures"
	"github.com/OctopusDeploy/cli/test/testutil"
)

func TestFindChannel(t *testing.T) {
	serverUrl, _ := url.Parse("http://server")
	project := fixtures.NewProject("Spaces-1", "Projects-1", "Fire Project", "Lifecycles-1", "ProjectGroups-1", "")
	beta := fixtures.NewChannel("Spaces-1", "Channels-1", "Beta", project.ID)
	confusing := fixtures.NewChannel("Spaces-1", "Channels-2", "Channels-1", project.ID)

	tests := []struct {
		name     string
		nameOrID string
		want     *channels.Channel
		wantErr  string
	}{
		{name: "by name, ignoring case", nameOrID: "beta", want: beta},
		{name: "by ID, ahead of a channel with that name", nameOrID: "Channels-1", want: beta},
		{name: "not found", nameOrID: "Channels-3", wantErr: "no channel found with name of Channels-3"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			api := testutil.NewMockHttpServer()
			receiver := testutil.GoBegin2(func() (*channels.Channel, error) {
				defer api.Close()
				octopus, _ := octopusApiClient.NewClient(testutil.NewMockHttpClientWithTransport(api), serverUrl, "API-XXXXXXXXXXXXXXXXXXXXXXXXXXXXX", "")
				return FindChannel(octopus, project, test.nameOrID)
			})
			api.ExpectRequest(t, "GET", "/api/").RespondWith(testutil.NewRootResource())
			api.ExpectRequest(t, "GET", "/api/spaces").RespondWith(testutil.NewRootResource())
			api.ExpectRequest(t, "GET", "/api/Spaces-1/projects/Projects-1/channels").RespondWith(resources.Resources[*channels.Channel]{
				Items: []*channels.Channel{confusing, beta},
			})

			channel, err := testutil.ReceivePair(receiver)
			if test.wantErr != "" {
				assert.EqualError(t, err, test.wantErr)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, test.want.ID, channel.ID)
		})
	}
}
