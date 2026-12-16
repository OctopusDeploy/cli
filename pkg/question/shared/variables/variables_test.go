package variables_test

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/stretchr/testify/assert"

	"github.com/OctopusDeploy/cli/pkg/question/selectors"
	"github.com/OctopusDeploy/cli/pkg/question/shared/variables"
)

func TestGetSelectOptions(t *testing.T) {
	tests := []struct {
		name     string
		options  string
		expected []*selectors.SelectOption[string]
	}{
		{
			name:    "value and display name on each line",
			options: "a|Option A\nb|Option B",
			expected: []*selectors.SelectOption[string]{
				{Value: "a", Display: "Option A"},
				{Value: "b", Display: "Option B"},
			},
		},
		{
			name:    "display name containing a pipe",
			options: "a|Option A | default",
			expected: []*selectors.SelectOption[string]{
				{Value: "a", Display: "Option A | default"},
			},
		},
		{
			name:    "trailing newline and Windows line endings",
			options: "a|Option A\r\nb|Option B\r\n",
			expected: []*selectors.SelectOption[string]{
				{Value: "a", Display: "Option A"},
				{Value: "b", Display: "Option B"},
			},
		},
		{
			name:    "line without a display name is skipped",
			options: "a|Option A\nmalformed",
			expected: []*selectors.SelectOption[string]{
				{Value: "a", Display: "Option A"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			template := &actiontemplates.ActionTemplateParameter{
				DisplaySettings: map[string]string{"Octopus.SelectOptions": tt.options},
			}
			assert.Equal(t, tt.expected, variables.GetSelectOptions(template))
		})
	}
}
