package shared

import (
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/spf13/cobra"

	"github.com/OctopusDeploy/cli/pkg/cmd"
	"github.com/OctopusDeploy/cli/pkg/constants"
	"github.com/OctopusDeploy/cli/pkg/machinescommon"
	"github.com/OctopusDeploy/cli/pkg/output"
	"github.com/OctopusDeploy/cli/pkg/util"
)

type ContributeEndpointCallback func(opts *ViewOptions, endpoint machines.IEndpoint) ([]*output.DataRow, error)

type ViewFlags struct {
	*machinescommon.WebFlags
}

type ViewOptions struct {
	*cmd.Dependencies
	IdOrName string
	*ViewFlags
	Command *cobra.Command
}

func NewViewFlags() *ViewFlags {
	return &ViewFlags{
		WebFlags: machinescommon.NewWebFlags(),
	}
}

func NewViewOptions(viewFlags *ViewFlags, dependencies *cmd.Dependencies, args []string, command *cobra.Command) *ViewOptions {
	return &ViewOptions{
		ViewFlags:    viewFlags,
		Dependencies: dependencies,
		IdOrName:     args[0],
		Command:      command,
	}
}

func ViewRun(opts *ViewOptions, contributeEndpoint ContributeEndpointCallback, description string) error {
	target, err := opts.Client.Machines.GetByIdentifier(opts.IdOrName)
	if err != nil {
		return err
	}

	data := []*output.DataRow{}

	data = append(data, output.NewDataRow("Name", fmt.Sprintf("%s %s", output.Bold(target.Name), output.Dimf("(%s)", target.GetID()))))
	data = append(data, output.NewDataRow("Health status", getHealthStatus(target)))
	data = append(data, output.NewDataRow("Current status", target.StatusSummary))

	if contributeEndpoint != nil {
		if machines.IsNil(target.Endpoint) {
			return fmt.Errorf("cannot view '%s' as a %s deployment target: its target type is not supported by this version of the CLI", target.Name, description)
		}

		newRows, err := contributeEndpoint(opts, target.Endpoint)
		if err != nil {
			return err
		}
		for _, r := range newRows {
			data = append(data, r)
		}
	}

	if output.ResolveOutputFormat(opts.Command) == constants.OutputFormatJson {
		return output.PrintResource(target, opts.Command, output.Mappers[*machines.DeploymentTarget]{
			Json: func(target *machines.DeploymentTarget) any {
				return GetDeploymentTargetAsJson(opts.Dependencies, target)
			},
		})
	}

	environmentMap, err := GetEnvironmentMap(opts.Client)
	if err != nil {
		return err
	}
	environmentNames := resolveValues(target.EnvironmentIDs, environmentMap)

	data = append(data, output.NewDataRow("Environments", output.FormatAsList(environmentNames)))
	data = append(data, output.NewDataRow("Roles", output.FormatAsList(target.Roles)))

	if !util.Empty(target.TenantIDs) {
		tenantMap, err := GetTenantMap(opts.Client)
		if err != nil {
			return err
		}

		tenantNames := resolveValues(target.TenantIDs, tenantMap)
		data = append(data, output.NewDataRow("Tenants", output.FormatAsList(tenantNames)))
	} else {
		data = append(data, output.NewDataRow("Tenants", "None"))
	}

	if !util.Empty(target.TenantTags) {
		data = append(data, output.NewDataRow("Tenant Tags", output.FormatAsList(target.TenantTags)))
	} else {
		data = append(data, output.NewDataRow("Tenant Tags", "None"))
	}

	if runsOnAWorker, ok := target.Endpoint.(machines.IRunsOnAWorker); ok {
		workerPoolName := "None"
		if runsOnAWorker.GetDefaultWorkerPoolID() != "" {
			workerPoolMap, _ := GetWorkerPoolMap(opts.Client)
			workerPoolName = resolveValues([]string{runsOnAWorker.GetDefaultWorkerPoolID()}, workerPoolMap)[0]
		}
		data = append(data, output.NewDataRow("Default Worker Pool", workerPoolName))
	}

	t := output.NewTable(opts.Out)
	for _, row := range data {
		t.AddRow(row.Name, row.Value)
	}
	_ = t.Print()

	_, _ = fmt.Fprintf(opts.Out, "\n")
	machinescommon.DoWebForTargets(target, opts.Dependencies, opts.WebFlags, description)
	return nil
}

func ContributeProxy(opts *ViewOptions, proxyID string) ([]*output.DataRow, error) {
	if proxyID != "" {
		proxy, err := opts.Client.Proxies.GetById(proxyID)
		if err != nil {
			return nil, err
		}
		return []*output.DataRow{output.NewDataRow("Proxy", proxy.GetName())}, nil
	}

	return []*output.DataRow{output.NewDataRow("Proxy", "None")}, nil
}

func ContributeAccount(opts *ViewOptions, accountID string) ([]*output.DataRow, error) {
	account, err := opts.Client.Accounts.GetByID(accountID)
	if err != nil {
		return nil, err
	}
	data := []*output.DataRow{output.NewDataRow("Account", account.GetName())}
	return data, nil
}

func getHealthStatus(target *machines.DeploymentTarget) string {
	switch target.HealthStatus {
	case "Healthy":
		return output.Green(target.HealthStatus)
	case "Unhealthy":
		return output.Red(target.HealthStatus)
	default:
		return output.Yellow(target.HealthStatus)
	}
}

func GetEnvironmentMap(client *client.Client) (map[string]string, error) {
	environmentMap := make(map[string]string)
	allEnvs, err := client.Environments.GetAll()
	if err != nil {
		return nil, err
	}
	for _, e := range allEnvs {
		environmentMap[e.GetID()] = e.GetName()
	}
	return environmentMap, nil
}

func GetWorkerPoolMap(client *client.Client) (map[string]string, error) {
	workerPoolMap := make(map[string]string)
	allWorkerPools, err := client.WorkerPools.GetAll()
	if err != nil {
		return nil, err
	}
	for _, wp := range allWorkerPools {
		workerPoolMap[wp.ID] = wp.Name
	}
	return workerPoolMap, nil
}

func GetTenantMap(client *client.Client) (map[string]string, error) {
	tenantMap := make(map[string]string)
	allEnvs, err := client.Tenants.GetAll()
	if err != nil {
		return nil, err
	}
	for _, e := range allEnvs {
		tenantMap[e.GetID()] = e.Name
	}
	return tenantMap, nil
}

func resolveValues(keys []string, lookup map[string]string) []string {
	var values []string
	for _, key := range keys {
		values = append(values, lookup[key])
	}
	return values
}

func ResolveDefaultWorkerPool(target *machines.DeploymentTarget, workerPoolMap map[string]string, emptyValue string) string {
	if endpoint, ok := target.Endpoint.(machines.IRunsOnAWorker); ok {
		if endpoint.GetDefaultWorkerPoolID() != "" {
			return resolveValues([]string{endpoint.GetDefaultWorkerPoolID()}, workerPoolMap)[0]
		} else {
			return emptyValue
		}
	}

	return "N/A"
}
