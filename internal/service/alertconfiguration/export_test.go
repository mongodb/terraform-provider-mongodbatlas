package alertconfiguration

import "go.mongodb.org/atlas-sdk/v20250312029/admin"

// ComputeAlertConfigurationOutputForTesting exposes the unexported
// computeAlertConfigurationOutput to the external test package.
func ComputeAlertConfigurationOutputForTesting(alert *admin.GroupAlertsConfig, definedOutputs []TfAlertConfigurationOutputModel, defaultLabel string) []TfAlertConfigurationOutputModel {
	return computeAlertConfigurationOutput(alert, definedOutputs, defaultLabel)
}
