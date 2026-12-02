package alertconfiguration_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/alertconfiguration"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

// TestComputeAlertConfigurationOutput covers the output label logic for alert
// configurations, including the fallback used when the default label is empty
// (which happens when the API returns a null eventTypeName).
func TestComputeAlertConfigurationOutput(t *testing.T) {
	alert := &admin.GroupAlertsConfig{
		Enabled: new(true),
		GroupId: new("projectId"),
		Id:      new("alertConfigurationId"),
	}

	testCases := map[string]struct {
		defaultLabel   string
		expectedLabel  string
		definedOutputs []alertconfiguration.TfAlertConfigurationOutputModel
	}{
		"null label with empty default label (nil EventTypeName) uses alert ID fallback": {
			defaultLabel:  "",
			expectedLabel: "alert_alertConfigurationId",
			definedOutputs: []alertconfiguration.TfAlertConfigurationOutputModel{
				{Type: types.StringValue("resource_hcl"), Label: types.StringNull()},
			},
		},
		"null label with non-empty default label keeps the default": {
			defaultLabel:  "EventType",
			expectedLabel: "EventType",
			definedOutputs: []alertconfiguration.TfAlertConfigurationOutputModel{
				{Type: types.StringValue("resource_hcl"), Label: types.StringNull()},
			},
		},
		"explicit label is preserved": {
			defaultLabel:  "",
			expectedLabel: "my_label",
			definedOutputs: []alertconfiguration.TfAlertConfigurationOutputModel{
				{Type: types.StringValue("resource_hcl"), Label: types.StringValue("my_label")},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			result := alertconfiguration.ComputeAlertConfigurationOutputForTesting(alert, tc.definedOutputs, tc.defaultLabel)
			if len(result) != 1 {
				t.Fatalf("expected 1 output, got %d", len(result))
			}
			label := result[0].Label.ValueString()
			if label != tc.expectedLabel {
				t.Errorf("expected label %q, got %q", tc.expectedLabel, label)
			}
			value := result[0].Value.ValueString()
			if value != "" && !strings.Contains(value, label) {
				t.Errorf("expected output value to contain label %q, got %q", label, value)
			}
		})
	}
}
