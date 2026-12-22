package executor

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/dashboard"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments/v2/environments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/releases"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/spaces"
	"github.com/OctopusDeploy/go-octopusversioning/pkg/versioning"

	"github.com/OctopusDeploy/cli/pkg/executionscommon"
)

// ----- Create Release --------------------------------------

type TaskResultCreateRelease struct {
	Version string
}

// the command processor is responsible for accepting related entity names from the end user
// and looking them up for their ID's; we should only deal with strong references at this level

type TaskOptionsCreateRelease struct {
	ProjectName             string            // Required
	DefaultPackageVersion   string            // Optional
	GitCommit               string            // Optional
	GitReference            string            // Required for version controlled projects
	Version                 string            // optional
	ChannelName             string            // optional
	ReleaseNotes            string            // optional
	IgnoreIfAlreadyExists   bool              // optional
	IgnoreChannelRules      bool              // optional
	PackageVersionOverrides []string          // optional
	GitResourceRefs         []string          // optional
	CustomFields            map[string]string // optional
	// if the task succeeds, the resulting output will be stored here
	Response *releases.CreateReleaseResponseV1
}

func releaseCreate(octopus *client.Client, space *spaces.Space, input any) error {
	params, ok := input.(*TaskOptionsCreateRelease)
	if !ok {
		return errors.New("invalid input type; expecting TaskOptionsCreateRelease")
	}

	if space == nil {
		return errors.New("space must be specified")
	}

	// we have the provided project name; go look it up
	if params.ProjectName == "" {
		return errors.New("project must be specified")
	}

	createReleaseParams := releases.NewCreateReleaseCommandV1(space.ID, params.ProjectName)

	createReleaseParams.PackageVersion = params.DefaultPackageVersion

	if len(params.PackageVersionOverrides) > 0 {
		createReleaseParams.Packages = params.PackageVersionOverrides
	}

	if len(params.GitResourceRefs) > 0 {
		createReleaseParams.GitResources = params.GitResourceRefs
	}

	createReleaseParams.GitCommit = params.GitCommit
	createReleaseParams.GitRef = params.GitReference

	channelName, err := resolveChannelName(octopus, space.ID, params.ProjectName, params.ChannelName)
	if err != nil {
		return err
	}

	createReleaseParams.ReleaseVersion = params.Version
	createReleaseParams.ChannelIDOrName = channelName

	createReleaseParams.ReleaseNotes = params.ReleaseNotes

	createReleaseParams.IgnoreIfAlreadyExists = params.IgnoreIfAlreadyExists
	createReleaseParams.IgnoreChannelRules = params.IgnoreChannelRules

	if len(params.CustomFields) > 0 {
		createReleaseParams.CustomFields = params.CustomFields
	}

	createReleaseResponse, err := releases.CreateReleaseV1(octopus, createReleaseParams)
	if err != nil {
		return err
	}

	params.Response = createReleaseResponse
	return nil
}

// ----- Deploy Release --------------------------------------

type BaseTaskOptionsDeployRelease struct {
	ScheduledStartTime             string
	ScheduledExpiryTime            string
	Tenants                        []string
	TenantTags                     []string
	ExcludedSteps                  []string
	GuidedFailureMode              string // ["", "true", "false", "default"]. Note default and "" are the same, the only difference is whether interactive mode prompts you
	Priority                       string // ["", "true", "false", "default"]. "" and "default" both defer to the lifecycle's priority setting
	ForcePackageDownload           bool
	DeploymentTargets              []string
	ExcludeTargets                 []string
	SpecificTargetTagNames         []string
	ExcludedTargetTagNames         []string
	Variables                      map[string]string
	UpdateVariables                bool
	DeploymentFreezeNames          []string
	DeploymentFreezeOverrideReason string
}

type TaskOptionsDeployRelease struct {
	BaseTaskOptionsDeployRelease
	ProjectName    string   // required
	ReleaseVersion string   // the release to deploy
	Environments   []string // multiple for untenanted deployment, only one entry for tenanted deployment

	// extra behaviour commands

	// true if the value was specified on the command line (because ForcePackageDownload is bool, we can't distinguish 'false' from 'missing')
	ForcePackageDownloadWasSpecified bool

	// so the automation command can mask sensitive variable output
	SensitiveVariableNames []string

	// printing a link to the release (to check deployment status) requires the release ID, not version.
	// the interactive process looks this up, so we can cache it here to avoid a second lookup when generating
	// the link for the browser. It isn't necessary though
	ReleaseID string

	// After we send the request to the server, the response is stored here
	Response *deployments.CreateDeploymentResponseV1
}

func releaseDeploy(octopus *client.Client, space *spaces.Space, input any) error {
	params, ok := input.(*TaskOptionsDeployRelease)
	if !ok {
		return errors.New("invalid input type; expecting TaskOptionsDeployRelease")
	}
	if space == nil {
		return errors.New("space must be specified")
	}

	// we have the provided project name; go look it up
	if params.ProjectName == "" {
		return errors.New("project must be specified")
	}
	if params.ReleaseVersion == "" {
		return errors.New("release version must be specified")
	}
	if len(params.Environments) == 0 {
		return errors.New("environment(s) must be specified")
	}

	environmentNames, err := resolveEnvironmentNames(octopus, space.ID, params.Environments)
	if err != nil {
		return err
	}
	tenantNames, err := resolveTenantNames(octopus, space.ID, params.Tenants)
	if err != nil {
		return err
	}

	// common properties
	abstractCmd := deployments.CreateExecutionAbstractCommandV1{
		SpaceID:                        space.ID,
		ProjectIDOrName:                params.ProjectName,
		ForcePackageDownload:           params.ForcePackageDownload,
		SpecificMachineNames:           params.DeploymentTargets,
		ExcludedMachineNames:           params.ExcludeTargets,
		SpecificTargetTagNames:         params.SpecificTargetTagNames,
		ExcludedTargetTagNames:         params.ExcludedTargetTagNames,
		SkipStepNames:                  params.ExcludedSteps,
		RunAt:                          params.ScheduledStartTime,
		NoRunAfter:                     params.ScheduledExpiryTime,
		Variables:                      params.Variables,
		DeploymentFreezeNames:          params.DeploymentFreezeNames,
		DeploymentFreezeOverrideReason: params.DeploymentFreezeOverrideReason,
	}

	b, err := strconv.ParseBool(params.GuidedFailureMode)
	if err == nil {
		abstractCmd.UseGuidedFailure = &b
	} else {
		// else they must have specified nothing, or perhaps "default". Sanity check it's not garbage
		if params.GuidedFailureMode != "" && !strings.EqualFold("default", params.GuidedFailureMode) {
			return fmt.Errorf("'%s' is not a valid value for guided failure mode", params.GuidedFailureMode)
		}
	}

	abstractCmd.Priority, err = executionscommon.ParsePriorityMode(params.Priority)
	if err != nil {
		return err
	}

	// If either tenants or tenantTags are specified then it must be a tenanted deployment.
	// Otherwise it must be untenanted.
	// If the server has a tenanted deployment and both TenantNames+Tags are empty, the request fails,
	// which makes this a safe thing to build our logic on.
	isTenanted := len(params.Tenants) > 0 || len(params.TenantTags) > 0

	if isTenanted {
		if len(params.Environments) > 1 {
			return fmt.Errorf("tenanted deployments can only specify one environment")
		}
		tenantedCommand := deployments.NewCreateDeploymentTenantedCommandV1(space.ID, params.ProjectName)
		tenantedCommand.ReleaseVersion = params.ReleaseVersion
		tenantedCommand.EnvironmentName = environmentNames[0]
		tenantedCommand.Tenants = tenantNames
		tenantedCommand.TenantTags = params.TenantTags
		tenantedCommand.ForcePackageRedeployment = params.ForcePackageDownload
		tenantedCommand.UpdateVariableSnapshot = params.UpdateVariables
		// tenantedCommand.UpdateVariableSnapshot = params.UpdateVariableSnapshot
		tenantedCommand.CreateExecutionAbstractCommandV1 = abstractCmd

		createDeploymentResponse, err := deployments.CreateDeploymentTenantedV1(octopus, tenantedCommand)
		if err != nil {
			return err
		}
		params.Response = createDeploymentResponse
	} else {
		untenantedCommand := deployments.NewCreateDeploymentUntenantedCommandV1(space.ID, params.ProjectName)
		untenantedCommand.ReleaseVersion = params.ReleaseVersion
		untenantedCommand.EnvironmentNames = environmentNames
		untenantedCommand.ForcePackageRedeployment = params.ForcePackageDownload
		untenantedCommand.UpdateVariableSnapshot = params.UpdateVariables
		untenantedCommand.CreateExecutionAbstractCommandV1 = abstractCmd

		createDeploymentResponse, err := deployments.CreateDeploymentUntenantedV1(octopus, untenantedCommand)
		if err != nil {
			return err
		}
		params.Response = createDeploymentResponse

	}

	return nil
}

// ----- Promote Release --------------------------------------

type TaskOptionsPromoteRelease struct {
	BaseTaskOptionsDeployRelease
	ProjectName      string
	FromEnvironment  string
	ToEnvironments   []string
	LatestSuccessful bool

	// After we send the request to the server, the response is stored here
	Response  *deployments.CreateDeploymentResponseV1
	ReleaseID string
}

func releasePromote(octopus *client.Client, space *spaces.Space, input any) error {
	params, ok := input.(*TaskOptionsPromoteRelease)
	if !ok {
		return errors.New("invalid input type; expecting TaskOptionsPromoteRelease")
	}
	if space == nil {
		return errors.New("space must be specified")
	}

	// we have the provided project name; go look it up
	if params.ProjectName == "" {
		return errors.New("project must be specified")
	}
	if params.FromEnvironment == "" {
		return errors.New("from environment must be specified")
	}
	if len(params.ToEnvironments) == 0 {
		return errors.New("at least one to environment must be specified")
	}

	proj, err := projects.GetByIdentifier(octopus, space.ID, params.ProjectName)
	if err != nil {
		return fmt.Errorf("project not found. %v", err)
	}

	fromEnv, err := getEnvironment(octopus, space, err, params.FromEnvironment)
	if err != nil {
		return err
	}

	dashboardQuery := dashboard.DashboardDynamicQuery{
		Environments: []string{fromEnv.ID},
		Projects:     []string{proj.ID},
		// If using latest successful, we need previous dashboard items as well
		// so that we can ensure we get a previous successful deployment
		IncludePrevious: params.LatestSuccessful,
	}

	dynamicDashboard, err := octopus.Dashboards.GetDynamicDashboard(dashboardQuery)
	if err != nil {
		return err
	}

	// filter the dashboard items based on project & environment
	// this is probably unnecessary, but it mimics the existing logic
	var dashboardItems []*dashboard.DashboardItem
	for _, item := range dynamicDashboard.Items {
		if item.EnvironmentID == fromEnv.ID && item.ProjectID == proj.ID {
			dashboardItems = append(dashboardItems, item)
		}
	}

	// we need to order the dashboard items by the release so we get the latest release first
	slices.SortFunc(dashboardItems, compareDashboardItemsByRelease)

	var dashboardItem *dashboard.DashboardItem
	deploymentType := "deployment"

	if params.LatestSuccessful {
		deploymentType = "successful deployment"
		for _, item := range dashboardItems {
			if item.State == "Success" {
				dashboardItem = item
				break
			}
		}
	} else if len(dashboardItems) > 0 {
		dashboardItem = dashboardItems[0]
	}

	if dashboardItem == nil {
		return errors.New(fmt.Sprintf("Could not find the latest %[1]s of the project for this environment. Please check that a %[1]s for this project/environment exists on the dashboard.", deploymentType))
	}

	params.ReleaseID = dashboardItem.ReleaseID

	deployOptions := &TaskOptionsDeployRelease{
		BaseTaskOptionsDeployRelease: params.BaseTaskOptionsDeployRelease,
		ProjectName:                  proj.Name,
		ReleaseVersion:               dashboardItem.ReleaseVersion,
		Environments:                 params.ToEnvironments,
	}

	err = releaseDeploy(octopus, space, deployOptions)

	// update our params with the deploy response
	params.Response = deployOptions.Response

	return err
}

func compareDashboardItemsByRelease(a, b *dashboard.DashboardItem) int {
	aVersion, err1 := versioning.ParseOctopusVersion(a.ReleaseVersion)
	bVersion, err2 := versioning.ParseOctopusVersion(b.ReleaseVersion)

	if err1 != nil {
		if err2 != nil {
			return 0
		}
		return 1
	}
	if err2 != nil {
		return -1
	}

	// we multiply by -1 to order by descending
	return versioning.Compare(aVersion, bVersion, (*versioning.OctopusVersion).Compare) * -1
}

func getEnvironment(octopus *client.Client, space *spaces.Space, err error, nameOrID string) (*environments.Environment, error) {
	envResponse, err := environments.Get(octopus, space.ID, environments.EnvironmentQuery{
		IDs:  []string{nameOrID},
		Skip: 0,
		Take: 1, // we are matching on ID, so there should only be one
	})
	if err != nil {
		return nil, fmt.Errorf("environment not found. %v", err)
	}

	// double check the ID and return if true
	if len(envResponse.Items) == 1 && envResponse.Items[0].ID == nameOrID {
		return envResponse.Items[0], nil
	}

	// fallback on checking by name
	if len(envResponse.Items) == 0 {
		envResponse, err = environments.Get(octopus, space.ID, environments.EnvironmentQuery{
			Name: nameOrID,
			Skip: 0,
			Take: math.MaxInt32,
		})
		if err != nil {
			return nil, fmt.Errorf("environment not found. %v", err)
		}
	}

	// if we have multiple responses, this means that the `Name` filter didn't work
	// so we do the filtering ourselves
	switch {
	case len(envResponse.Items) == 0:
		return nil, fmt.Errorf("environment not found")
	case len(envResponse.Items) == 1 && strings.EqualFold(envResponse.Items[0].Name, nameOrID):
		return envResponse.Items[0], nil
	case len(envResponse.Items) > 1:
		for _, item := range envResponse.Items {
			// find an exact match to the partial match responses
			if strings.EqualFold(item.Name, nameOrID) {
				return item, nil
			}
		}
	}

	// final fallback
	return nil, fmt.Errorf("environment not found")
}
