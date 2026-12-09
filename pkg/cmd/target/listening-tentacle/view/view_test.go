package view_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/spaces"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tenants"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	octopusConstants "github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/constants"

	"github.com/OctopusDeploy/cli/pkg/cmd/target/listening-tentacle/view"
	"github.com/OctopusDeploy/cli/pkg/constants"
	"github.com/OctopusDeploy/cli/test/testutil"
)

func TestViewListeningTentacleOutput(t *testing.T) {
	for _, format := range []string{"json", "table"} {
		t.Run(format, func(t *testing.T) {
			api := testutil.NewMockHttpServer()
			space := spaces.NewSpace("Default")
			space.ID = "Spaces-1"
			var stdout bytes.Buffer
			root := &cobra.Command{Use: "listening-tentacle"}
			root.PersistentFlags().StringP(constants.FlagOutputFormat, "f", constants.OutputFormatTable, "")
			root.AddCommand(view.NewCmdView(testutil.NewMockFactoryWithSpace(api, space)))
			root.SetOut(&stdout)
			root.SetArgs([]string{"view", "Machines-100", "-f", format})

			done := testutil.GoBegin2(func() (*cobra.Command, error) {
				defer api.Close()
				return root.ExecuteC()
			})

			rootResource := testutil.NewRootResource()
			rootResource.Links[octopusConstants.LinkMachines] = octopusConstants.TestURIMachines
			api.ExpectRequest(t, "GET", "/api/").RespondWith(rootResource)
			api.ExpectRequest(t, "GET", "/api/Spaces-1").RespondWith(rootResource)
			api.ExpectRequest(t, "GET", "/api/Spaces-1/machines/Machines-100").RespondWith(json.RawMessage(`{
				"Id":"Machines-100",
				"Name":"test tentacle",
				"SpaceId":"Spaces-1",
				"EnvironmentIds":["Environments-1"],
				"Roles":["test"],
				"TenantIds":["Tenants-1"],
				"HealthStatus":"Healthy",
				"Endpoint":{"CommunicationStyle":"TentaclePassive","Thumbprint":"00112233445566778899AABBCCDDEEFF00112233","Uri":"https://tentacle.example.com:10933/"}
			}`))
			development := environments.NewEnvironment("Development")
			development.ID = "Environments-1"
			api.ExpectRequest(t, "GET", "/api/Spaces-1/environments/all").RespondWith([]*environments.Environment{development})
			tenant := &tenants.Tenant{Name: "Test Tenant"}
			tenant.SetID("Tenants-1")
			api.ExpectRequest(t, "GET", "/api/Spaces-1/tenants/all").RespondWith([]*tenants.Tenant{tenant})

			_, err := testutil.ReceivePair(done)
			require.NoError(t, err)
			if format == "json" {
				var target map[string]any
				require.NoError(t, json.Unmarshal(stdout.Bytes(), &target), "stdout: %s", stdout.String())
				assert.Equal(t, "Machines-100", target["Id"])
				assert.Equal(t, "test tentacle", target["Name"])
				assert.Equal(t, "TentaclePassive", target["CommunicationStyle"])
				assert.Equal(t, []any{"Development"}, target["Environments"])
				assert.Equal(t, []any{"Test Tenant"}, target["Tenants"])
				details, ok := target["EndpointDetails"].(map[string]any)
				require.True(t, ok)
				assert.Equal(t, "https://tentacle.example.com:10933/", details["URI"])
			} else {
				assert.Contains(t, stdout.String(), "test tentacle")
				assert.Contains(t, stdout.String(), "Health status")
				assert.Contains(t, stdout.String(), "View this Listening Tentacle on Octopus Deploy:")
			}
		})
	}
}
