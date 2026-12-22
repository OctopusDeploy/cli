package executor

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/channels"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments/v2/ephemeralenvironments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tenants"
)

var (
	channelIDPattern     = regexp.MustCompile(`(?i)^Channels-\d+$`)
	environmentIDPattern = regexp.MustCompile(`(?i)^Environments-\d+$`)
	tenantIDPattern      = regexp.MustCompile(`(?i)^Tenants-\d+$`)
)

func resolveChannelName(octopus *client.Client, spaceID string, projectNameOrID string, channelNameOrID string) (string, error) {
	return resolveName(channelIDPattern, channelNameOrID, func(id string) (string, error) {
		channel, err := channels.GetByID(octopus, spaceID, id)
		if err != nil {
			return "", err
		}
		project, err := projects.GetByIdentifier(octopus, spaceID, projectNameOrID)
		if err != nil {
			return "", fmt.Errorf("cannot find project '%s': %v", projectNameOrID, err)
		}
		if channel.ProjectID != project.GetID() {
			return "", fmt.Errorf("channel does not belong to project '%s'", project.GetName())
		}
		return channel.Name, nil
	})
}

func resolveEnvironmentNames(octopus *client.Client, spaceID string, namesOrIDs []string) ([]string, error) {
	return resolveNames(environmentIDPattern, namesOrIDs, func(id string) (string, error) {
		environment, err := environments.GetByID(octopus, spaceID, id)
		if err == nil {
			return environment.Name, nil
		}
		if isNotFound(err) {
			if name, found := findEphemeralEnvironmentName(octopus, spaceID, id); found {
				return name, nil
			}
		}
		return "", err
	})
}

func findEphemeralEnvironmentName(octopus *client.Client, spaceID string, id string) (string, bool) {
	environment, err := ephemeralenvironments.GetByID(octopus, spaceID, id)
	if err != nil || environment == nil || !strings.EqualFold(environment.ID, id) {
		return "", false
	}
	return environment.Name, true
}

func resolveTenantNames(octopus *client.Client, spaceID string, namesOrIDs []string) ([]string, error) {
	return resolveNames(tenantIDPattern, namesOrIDs, func(id string) (string, error) {
		tenant, err := tenants.GetByID(octopus, spaceID, id)
		if err != nil {
			return "", err
		}
		return tenant.Name, nil
	})
}

func resolveNames(idPattern *regexp.Regexp, namesOrIDs []string, getName func(id string) (string, error)) ([]string, error) {
	if len(namesOrIDs) == 0 {
		return namesOrIDs, nil
	}
	names := make([]string, 0, len(namesOrIDs))
	for _, nameOrID := range namesOrIDs {
		name, err := resolveName(idPattern, nameOrID, getName)
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}

func resolveName(idPattern *regexp.Regexp, nameOrID string, getName func(id string) (string, error)) (string, error) {
	id := strings.TrimSpace(nameOrID)
	if !idPattern.MatchString(id) {
		return nameOrID, nil
	}
	name, err := getName(id)
	if err != nil {
		if isNotFound(err) {
			return nameOrID, nil
		}
		return "", fmt.Errorf("cannot look up '%s': %w", id, err)
	}
	if name == "" {
		return nameOrID, nil
	}
	return name, nil
}

func isNotFound(err error) bool {
	var apiError *core.APIError
	return errors.As(err, &apiError) && apiError.StatusCode == http.StatusNotFound
}
