package create

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/OctopusDeploy/cli/pkg/cmd"
)

func newSelectOptionsCreateOptions(selectOptions ...string) *CreateOptions {
	flags := NewCreateFlags()
	flags.PromptSelectOptions.Value = selectOptions
	return NewCreateOptions(flags, &cmd.Dependencies{})
}

func TestParseSelectOptions_DescriptionMayContainPipe(t *testing.T) {
	opts := newSelectOptionsCreateOptions("eu|Europe | West", "us|United States")

	options, err := parseSelectOptions(opts, resources.ControlTypeSelect)

	require.NoError(t, err)
	assert.Equal(t, []*resources.SelectOption{
		{Value: "eu", DisplayName: "Europe | West"},
		{Value: "us", DisplayName: "United States"},
	}, options)
}

func TestParseSelectOptions_IgnoredForOtherControlTypes(t *testing.T) {
	opts := newSelectOptionsCreateOptions("us")

	options, err := parseSelectOptions(opts, resources.ControlTypeSingleLineText)

	require.NoError(t, err)
	assert.Empty(t, options)
}
