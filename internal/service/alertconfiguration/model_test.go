package alertconfiguration_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/alertconfiguration"
	"github.com/stretchr/testify/assert"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

const (
	group               string  = "GROUP"
	previousIntervalMin int     = 10
	intervalMin         int     = 5
	delayMin            int     = 0
	enabled             bool    = true
	disabled            bool    = false
	previousOperator    string  = "MORE_THAN"
	operator            string  = "LESS_THAN"
	threshold           float64 = 99.0
	units               string  = "RAW"
	mode                string  = "AVERAGE"
	integrationID       string  = "fake-intregration-id"
)

var (
	roles = []string{"GROUP_DATA_ACCESS_READ_ONLY", "GROUP_CLUSTER_MANAGER", "GROUP_DATA_ACCESS_ADMIN"}
)

func TestNotificationSDKToTFModel(t *testing.T) {
	testCases := map[string]struct {
		SDKResp                   *[]admin.AlertsNotificationRootForGroup
		currentStateNotifications []alertconfiguration.TfNotificationModel
		expectedTFModel           []alertconfiguration.TfNotificationModel
	}{
		"Complete SDK response": {
			SDKResp: &[]admin.AlertsNotificationRootForGroup{
				{
					TypeName:      new(group),
					IntervalMin:   new(intervalMin),
					DelayMin:      new(delayMin),
					SmsEnabled:    new(disabled),
					EmailEnabled:  new(enabled),
					ChannelName:   new("#channel"),
					Roles:         &roles,
					ApiToken:      new("newApiToken"),
					IntegrationId: new(integrationID),
				},
			},
			currentStateNotifications: []alertconfiguration.TfNotificationModel{
				{
					TypeName:               types.StringValue(group),
					IntervalMin:            types.Int64Value(int64(previousIntervalMin)),
					DelayMin:               types.Int64Value(int64(delayMin)),
					SMSEnabled:             types.BoolValue(disabled),
					EmailEnabled:           types.BoolValue(enabled),
					APIToken:               types.StringValue("apiToken"),
					Roles:                  roles,
					WebhookBodyTemplate:    types.StringValue(`{"alert": "${eventType}"}`),
					WebhookHeadersTemplate: types.StringValue(`{"X-Custom": "value"}`),
				},
			},
			expectedTFModel: []alertconfiguration.TfNotificationModel{
				{
					TypeName:               types.StringValue(group),
					IntervalMin:            types.Int64Value(int64(intervalMin)),
					DelayMin:               types.Int64Value(int64(delayMin)),
					SMSEnabled:             types.BoolValue(disabled),
					EmailEnabled:           types.BoolValue(enabled),
					ChannelName:            types.StringNull(),
					APIToken:               types.StringValue("apiToken"),
					Roles:                  roles,
					IntegrationID:          types.StringValue(integrationID),
					WebhookBodyTemplate:    types.StringValue(`{"alert": "${eventType}"}`),
					WebhookHeadersTemplate: types.StringValue(`{"X-Custom": "value"}`),
				},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			resultModel := alertconfiguration.NewTFNotificationModelList(*tc.SDKResp, tc.currentStateNotifications)
			assert.Equal(t, tc.expectedTFModel, resultModel, "created terraform model did not match expected output")
		})
	}
}

func TestMetricThresholdSDKToTFModel(t *testing.T) {
	testCases := map[string]struct {
		SDKResp                     *admin.StreamProcessorMetricThreshold
		currentStateMetricThreshold []alertconfiguration.TfMetricThresholdConfigModel
		expectedTFModel             []alertconfiguration.TfMetricThresholdConfigModel
	}{
		"Complete SDK response": {
			SDKResp: &admin.StreamProcessorMetricThreshold{
				MetricName: new("ASSERT_REGULAR"),
				Operator:   new(operator),
				Threshold:  new(threshold),
				Units:      new(units),
				Mode:       new(mode),
			},
			currentStateMetricThreshold: []alertconfiguration.TfMetricThresholdConfigModel{
				{
					Threshold:  types.Float64Value(threshold),
					MetricName: types.StringValue("ASSERT_REGULAR"),
					Operator:   types.StringValue(previousOperator),
					Units:      types.StringNull(),
					Mode:       types.StringValue(mode),
				},
			},
			expectedTFModel: []alertconfiguration.TfMetricThresholdConfigModel{
				{
					Threshold:  types.Float64Value(threshold),
					MetricName: types.StringValue("ASSERT_REGULAR"),
					Operator:   types.StringValue(operator),
					Units:      types.StringNull(),
					Mode:       types.StringValue(mode),
				},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			resultModel := alertconfiguration.NewTFMetricThresholdConfigModel(tc.SDKResp, tc.currentStateMetricThreshold)
			assert.Equal(t, tc.expectedTFModel, resultModel, "created terraform model did not match expected output")
		})
	}
}

func TestThresholdConfigSDKToTFModel(t *testing.T) {
	testCases := map[string]struct {
		SDKResp                     *admin.StreamProcessorMetricThreshold
		currentStateThresholdConfig []alertconfiguration.TfThresholdConfigModel
		expectedTFModel             []alertconfiguration.TfThresholdConfigModel
	}{
		"Complete SDK response": {
			SDKResp: &admin.StreamProcessorMetricThreshold{
				Threshold: new(1.0),
				Operator:  new("LESS_THAN"),
				Units:     new("HOURS"),
			},
			currentStateThresholdConfig: []alertconfiguration.TfThresholdConfigModel{
				{
					Threshold: types.Float64Value(1.0),
					Operator:  types.StringNull(),
					Units:     types.StringValue("MINUTES"),
				},
			},
			expectedTFModel: []alertconfiguration.TfThresholdConfigModel{
				{
					Threshold: types.Float64Value(1.0),
					Operator:  types.StringNull(),
					Units:     types.StringValue("HOURS"),
				},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			resultModel := alertconfiguration.NewTFThresholdConfigModel(tc.SDKResp, tc.currentStateThresholdConfig)
			assert.Equal(t, tc.expectedTFModel, resultModel, "created terraform model did not match expected output")
		})
	}
}

func TestMatcherSDKToTFModel(t *testing.T) {
	testCases := map[string]struct {
		SDKResp             []admin.StreamsPrivateLinkEndpointMatcher
		currentStateMatcher []alertconfiguration.TfMatcherModel
		expectedTFModel     []alertconfiguration.TfMatcherModel
	}{
		"Complete SDK response": {
			SDKResp: []admin.StreamsPrivateLinkEndpointMatcher{{
				FieldName: "HOSTNAME",
				Operator:  "EQUALS",
				Value:     "PRIMARY",
			},
			},
			currentStateMatcher: []alertconfiguration.TfMatcherModel{
				{
					FieldName: types.StringValue("HOSTNAME"),
					Operator:  types.StringValue("EQUALS"),
					Value:     types.StringValue("SECONDARY"),
				},
			},
			expectedTFModel: []alertconfiguration.TfMatcherModel{
				{
					FieldName: types.StringValue("HOSTNAME"),
					Operator:  types.StringValue("EQUALS"),
					Value:     types.StringValue("PRIMARY"),
				},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			resultModel := alertconfiguration.NewTFMatcherModelList(tc.SDKResp, tc.currentStateMatcher)
			assert.Equal(t, tc.expectedTFModel, resultModel, "created terraform model did not match expected output")
		})
	}
}

func TestAlertConfigurationSDKToTFModel(t *testing.T) {
	testCases := map[string]struct {
		SDKResp                        *admin.GroupAlertsConfig
		currentStateAlertConfiguration *alertconfiguration.TfAlertConfigurationRSModel
		expectedTFModel                alertconfiguration.TfAlertConfigurationRSModel
	}{
		"Complete SDK response": {
			SDKResp: &admin.GroupAlertsConfig{
				Enabled:       new(true),
				EventTypeName: new("EventType"),
				GroupId:       new("projectId"),
				Id:            new("alertConfigurationId"),
			},
			currentStateAlertConfiguration: &alertconfiguration.TfAlertConfigurationRSModel{
				ID:                    types.StringValue("id"),
				ProjectID:             types.StringValue("projectId"),
				AlertConfigurationID:  types.StringValue("alertConfigurationId"),
				EventType:             types.StringValue("EventType"),
				Matcher:               []alertconfiguration.TfMatcherModel{},
				MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{},
				ThresholdConfig:       []alertconfiguration.TfThresholdConfigModel{},
				Notification:          []alertconfiguration.TfNotificationModel{},
				Enabled:               types.BoolValue(true),
			},
			expectedTFModel: alertconfiguration.TfAlertConfigurationRSModel{
				ID:                    types.StringValue("id"),
				ProjectID:             types.StringValue("projectId"),
				AlertConfigurationID:  types.StringValue("alertConfigurationId"),
				EventType:             types.StringValue("EventType"),
				Matcher:               []alertconfiguration.TfMatcherModel{},
				MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{},
				ThresholdConfig:       []alertconfiguration.TfThresholdConfigModel{},
				Notification:          []alertconfiguration.TfNotificationModel{},
				Enabled:               types.BoolValue(true),
			},
		},
		"Response with both threshold and metricThreshold sets only metric_threshold": {
			SDKResp: &admin.GroupAlertsConfig{
				Enabled:       new(true),
				EventTypeName: new("OUTSIDE_STREAM_PROCESSOR_METRIC_THRESHOLD"),
				GroupId:       new("projectId"),
				Id:            new("alertConfigurationId"),
				MetricThreshold: &admin.StreamProcessorMetricThreshold{
					MetricName: new("STREAM_PROCESSOR_CHANGE_STREAM_LAG"),
					Operator:   new("GREATER_THAN"),
					Threshold:  new(5.0),
					Units:      new("NANOSECONDS"),
					Mode:       new("AVERAGE"),
				},
				Threshold: &admin.StreamProcessorMetricThreshold{
					Operator:  new("GREATER_THAN"),
					Threshold: new(5.0),
					Units:     new("NANOSECONDS"),
				},
			},
			currentStateAlertConfiguration: &alertconfiguration.TfAlertConfigurationRSModel{
				ID:        types.StringValue("id"),
				ProjectID: types.StringValue("projectId"),
				MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{
					{
						MetricName: types.StringValue("STREAM_PROCESSOR_CHANGE_STREAM_LAG"),
						Operator:   types.StringValue("GREATER_THAN"),
						Threshold:  types.Float64Value(5.0),
						Units:      types.StringValue("NANOSECONDS"),
						Mode:       types.StringValue("AVERAGE"),
					},
				},
				ThresholdConfig: []alertconfiguration.TfThresholdConfigModel{},
				Notification:    []alertconfiguration.TfNotificationModel{},
				Matcher:         []alertconfiguration.TfMatcherModel{},
			},
			expectedTFModel: alertconfiguration.TfAlertConfigurationRSModel{
				ID:        types.StringValue("id"),
				ProjectID: types.StringValue("projectId"),
				MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{
					{
						MetricName: types.StringValue("STREAM_PROCESSOR_CHANGE_STREAM_LAG"),
						Operator:   types.StringValue("GREATER_THAN"),
						Threshold:  types.Float64Value(5.0),
						Units:      types.StringValue("NANOSECONDS"),
						Mode:       types.StringValue("AVERAGE"),
					},
				},
				ThresholdConfig:      []alertconfiguration.TfThresholdConfigModel{},
				Notification:         []alertconfiguration.TfNotificationModel{},
				Matcher:              []alertconfiguration.TfMatcherModel{},
				EventType:            types.StringValue("OUTSIDE_STREAM_PROCESSOR_METRIC_THRESHOLD"),
				AlertConfigurationID: types.StringValue("alertConfigurationId"),
				Enabled:              types.BoolValue(true),
			},
		},
		"Complete SDK response with SeverityOverride": {
			SDKResp: &admin.GroupAlertsConfig{
				Enabled:          new(true),
				EventTypeName:    new("EventType"),
				GroupId:          new("projectId"),
				Id:               new("alertConfigurationId"),
				SeverityOverride: new("WARNING"),
			},
			currentStateAlertConfiguration: &alertconfiguration.TfAlertConfigurationRSModel{
				ID:                    types.StringValue("id"),
				ProjectID:             types.StringValue("projectId"),
				AlertConfigurationID:  types.StringValue("alertConfigurationId"),
				EventType:             types.StringValue("EventType"),
				Matcher:               []alertconfiguration.TfMatcherModel{},
				MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{},
				ThresholdConfig:       []alertconfiguration.TfThresholdConfigModel{},
				Notification:          []alertconfiguration.TfNotificationModel{},
				Enabled:               types.BoolValue(true),
				SeverityOverride:      types.StringValue("WARNING"),
			},
			expectedTFModel: alertconfiguration.TfAlertConfigurationRSModel{
				ID:                    types.StringValue("id"),
				ProjectID:             types.StringValue("projectId"),
				AlertConfigurationID:  types.StringValue("alertConfigurationId"),
				EventType:             types.StringValue("EventType"),
				Matcher:               []alertconfiguration.TfMatcherModel{},
				MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{},
				ThresholdConfig:       []alertconfiguration.TfThresholdConfigModel{},
				Notification:          []alertconfiguration.TfNotificationModel{},
				Enabled:               types.BoolValue(true),
				SeverityOverride:      types.StringValue("WARNING"),
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			resultModel := alertconfiguration.NewTFAlertConfigurationModel(tc.SDKResp, tc.currentStateAlertConfiguration)
			assert.Equal(t, tc.expectedTFModel, resultModel, "created terraform model did not match expected output")
		})
	}
}

func TestNotificationTFModelToSDK(t *testing.T) {
	testCases := map[string]struct {
		expectedSDKReq *[]admin.AlertsNotificationRootForGroup
		tfModel        []alertconfiguration.TfNotificationModel
	}{
		"Complete TF model": {
			tfModel: []alertconfiguration.TfNotificationModel{
				{
					TypeName:               types.StringValue(group),
					IntervalMin:            types.Int64Value(int64(intervalMin)),
					DelayMin:               types.Int64Value(int64(delayMin)),
					SMSEnabled:             types.BoolValue(disabled),
					EmailEnabled:           types.BoolValue(enabled),
					Roles:                  roles,
					IntegrationID:          types.StringValue(integrationID),
					WebhookBodyTemplate:    types.StringValue(`{"alert": "${eventType}"}`),
					WebhookHeadersTemplate: types.StringValue(`{"X-Custom": "value"}`),
				},
			},
			expectedSDKReq: &[]admin.AlertsNotificationRootForGroup{
				{
					TypeName:               new(group),
					IntervalMin:            new(intervalMin),
					DelayMin:               new(delayMin),
					SmsEnabled:             new(disabled),
					EmailEnabled:           new(enabled),
					Roles:                  &roles,
					IntegrationId:          new(integrationID),
					WebhookBodyTemplate:    new(`{"alert": "${eventType}"}`),
					WebhookHeadersTemplate: new(`{"X-Custom": "value"}`),
				},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			apiReqResult, _ := alertconfiguration.NewNotificationList(tc.tfModel)
			assert.Equal(t, *tc.expectedSDKReq, *apiReqResult, "created sdk model did not match expected output")
		})
	}
}

func TestThresholdTFModelToSDK(t *testing.T) {
	testCases := map[string]struct {
		expectedSDKReq *admin.StreamProcessorMetricThreshold
		tfModel        []alertconfiguration.TfThresholdConfigModel
	}{
		"Empty TF model": {
			tfModel:        []alertconfiguration.TfThresholdConfigModel{},
			expectedSDKReq: nil,
		},
		"Complete TF model": {
			tfModel: []alertconfiguration.TfThresholdConfigModel{
				{
					Threshold: types.Float64Value(1.0),
					Operator:  types.StringValue("LESS_THAN"),
					Units:     types.StringValue("MINUTES"),
				},
			},
			expectedSDKReq: &admin.StreamProcessorMetricThreshold{
				Threshold: new(1.0),
				Operator:  new("LESS_THAN"),
				Units:     new("MINUTES"),
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			apiReqResult := alertconfiguration.NewThreshold(tc.tfModel)
			assert.Equal(t, tc.expectedSDKReq, apiReqResult, "created sdk model did not match expected output")
		})
	}
}

func TestMetricThresholdTFModelToSDK(t *testing.T) {
	testCases := map[string]struct {
		expectedSDKReq *admin.StreamProcessorMetricThreshold
		tfModel        []alertconfiguration.TfMetricThresholdConfigModel
	}{
		"Empty TF model": {
			tfModel:        []alertconfiguration.TfMetricThresholdConfigModel{},
			expectedSDKReq: nil,
		},
		"Complete TF model": {
			tfModel: []alertconfiguration.TfMetricThresholdConfigModel{
				{
					Threshold:  types.Float64Value(threshold),
					MetricName: types.StringValue("ASSERT_REGULAR"),
					Operator:   types.StringValue(operator),
					Units:      types.StringValue(units),
					Mode:       types.StringValue(mode),
				},
			},
			expectedSDKReq: &admin.StreamProcessorMetricThreshold{
				MetricName: new("ASSERT_REGULAR"),
				Operator:   new(operator),
				Threshold:  new(threshold),
				Units:      new(units),
				Mode:       new(mode),
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			apiReqResult := alertconfiguration.NewMetricThreshold(tc.tfModel)
			assert.Equal(t, tc.expectedSDKReq, apiReqResult, "created sdk model did not match expected output")
		})
	}
}

func TestPopulateThresholdFromPlan(t *testing.T) {
	apiReqWithBoth := func() *admin.GroupAlertsConfig {
		return &admin.GroupAlertsConfig{
			MetricThreshold: &admin.StreamProcessorMetricThreshold{MetricName: new("STREAM_PROCESSOR_CHANGE_STREAM_LAG")},
			Threshold:       &admin.StreamProcessorMetricThreshold{Threshold: new(1.0)},
		}
	}

	testCases := map[string]struct {
		apiReq                  *admin.GroupAlertsConfig
		expectedMetricThreshold *admin.StreamProcessorMetricThreshold
		expectedThreshold       *admin.StreamProcessorMetricThreshold
		metricThreshold         []alertconfiguration.TfMetricThresholdConfigModel
		threshold               []alertconfiguration.TfThresholdConfigModel
		stateMetricThreshold    []alertconfiguration.TfMetricThresholdConfigModel
		stateThreshold          []alertconfiguration.TfThresholdConfigModel
	}{
		"Both fields set by the read, only metric in plan": {
			apiReq: apiReqWithBoth(),
			metricThreshold: []alertconfiguration.TfMetricThresholdConfigModel{
				{MetricName: types.StringValue("STREAM_PROCESSOR_CHANGE_STREAM_LAG"), Threshold: types.Float64Value(0.0)},
			},
			stateMetricThreshold: []alertconfiguration.TfMetricThresholdConfigModel{
				{MetricName: types.StringValue("STREAM_PROCESSOR_CHANGE_STREAM_LAG"), Threshold: types.Float64Value(0.0)},
			},
			expectedMetricThreshold: &admin.StreamProcessorMetricThreshold{MetricName: new("STREAM_PROCESSOR_CHANGE_STREAM_LAG"), Threshold: new(0.0)},
			expectedThreshold:       nil,
		},
		"Only threshold in plan": {
			apiReq: apiReqWithBoth(),
			threshold: []alertconfiguration.TfThresholdConfigModel{
				{Threshold: types.Float64Value(1.0), Operator: types.StringValue("LESS_THAN")},
			},
			stateThreshold: []alertconfiguration.TfThresholdConfigModel{
				{Threshold: types.Float64Value(1.0), Operator: types.StringValue("LESS_THAN")},
			},
			expectedMetricThreshold: nil,
			expectedThreshold:       &admin.StreamProcessorMetricThreshold{Threshold: new(1.0), Operator: new("LESS_THAN")},
		},
		"Both in plan, metric wins": {
			apiReq: apiReqWithBoth(),
			metricThreshold: []alertconfiguration.TfMetricThresholdConfigModel{
				{MetricName: types.StringValue("STREAM_PROCESSOR_CHANGE_STREAM_LAG")},
			},
			threshold: []alertconfiguration.TfThresholdConfigModel{
				{Threshold: types.Float64Value(1.0)},
			},
			stateMetricThreshold: []alertconfiguration.TfMetricThresholdConfigModel{
				{MetricName: types.StringValue("STREAM_PROCESSOR_CHANGE_STREAM_LAG")},
			},
			expectedMetricThreshold: &admin.StreamProcessorMetricThreshold{MetricName: new("STREAM_PROCESSOR_CHANGE_STREAM_LAG")},
			expectedThreshold:       nil,
		},
		"Metric block removed from plan clears both fields": {
			apiReq: apiReqWithBoth(),
			stateMetricThreshold: []alertconfiguration.TfMetricThresholdConfigModel{
				{MetricName: types.StringValue("STREAM_PROCESSOR_CHANGE_STREAM_LAG"), Threshold: types.Float64Value(0.0)},
			},
			expectedMetricThreshold: nil,
			expectedThreshold:       nil,
		},
		"Threshold block removed from plan clears both fields": {
			apiReq: apiReqWithBoth(),
			stateThreshold: []alertconfiguration.TfThresholdConfigModel{
				{Threshold: types.Float64Value(1.0), Operator: types.StringValue("LESS_THAN")},
			},
			expectedMetricThreshold: nil,
			expectedThreshold:       nil,
		},
		"Neither in plan nor state leaves the request unchanged": {
			apiReq:                  apiReqWithBoth(),
			expectedMetricThreshold: apiReqWithBoth().MetricThreshold,
			expectedThreshold:       apiReqWithBoth().Threshold,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			alertconfiguration.PopulateThresholdFromPlan(tc.apiReq, tc.metricThreshold, tc.threshold, tc.stateMetricThreshold, tc.stateThreshold)
			assert.Equal(t, tc.expectedMetricThreshold, tc.apiReq.MetricThreshold)
			assert.Equal(t, tc.expectedThreshold, tc.apiReq.Threshold)
		})
	}
}

func TestMatcherTFModelToSDK(t *testing.T) {
	testCases := map[string]struct {
		expectedSDKReq []admin.StreamsPrivateLinkEndpointMatcher
		tfModel        []alertconfiguration.TfMatcherModel
	}{
		"Empty TF model": {
			tfModel:        []alertconfiguration.TfMatcherModel{},
			expectedSDKReq: make([]admin.StreamsPrivateLinkEndpointMatcher, 0),
		},
		"Complete TF model": {
			tfModel: []alertconfiguration.TfMatcherModel{
				{
					FieldName: types.StringValue("HOSTNAME"),
					Operator:  types.StringValue("EQUALS"),
					Value:     types.StringValue("PRIMARY"),
				},
			},
			expectedSDKReq: []admin.StreamsPrivateLinkEndpointMatcher{{
				FieldName: "HOSTNAME",
				Operator:  "EQUALS",
				Value:     "PRIMARY",
			}},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			apiReqResult := *alertconfiguration.NewMatcherList(tc.tfModel)
			assert.Equal(t, tc.expectedSDKReq, apiReqResult, "created sdk model did not match expected output")
		})
	}
}

func TestAlertConfigurationSdkToTFDSModel(t *testing.T) {
	testCases := map[string]struct {
		apiRespConfig   *admin.GroupAlertsConfig
		projectID       string
		expectedTFModel alertconfiguration.TFAlertConfigurationDSModel
	}{
		"Complete SDK model": {
			apiRespConfig: &admin.GroupAlertsConfig{
				Enabled:       new(true),
				EventTypeName: new("EventType"),
				GroupId:       new("projectId"),
				Id:            new("alertConfigurationId"),
			},
			projectID: "123",
			expectedTFModel: alertconfiguration.TFAlertConfigurationDSModel{
				ID: types.StringValue(conversion.EncodeStateID(map[string]string{
					"id":         "alertConfigurationId",
					"project_id": "123",
				})),
				ProjectID:             types.StringValue("123"),
				AlertConfigurationID:  types.StringValue("alertConfigurationId"),
				EventType:             types.StringValue("EventType"),
				Enabled:               types.BoolValue(true),
				Matcher:               []alertconfiguration.TfMatcherModel{},
				MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{},
				ThresholdConfig:       []alertconfiguration.TfThresholdConfigModel{},
				Notification:          []alertconfiguration.TfNotificationModel{},
			},
		},
		"SDK model with nil EventTypeName": {
			apiRespConfig: &admin.GroupAlertsConfig{
				Enabled: new(true),
				GroupId: new("projectId"),
				Id:      new("alertConfigurationId"),
			},
			projectID: "projectId",
			expectedTFModel: alertconfiguration.TFAlertConfigurationDSModel{
				ID: types.StringValue(conversion.EncodeStateID(map[string]string{
					"id":         "alertConfigurationId",
					"project_id": "projectId",
				})),
				ProjectID:             types.StringValue("projectId"),
				AlertConfigurationID:  types.StringValue("alertConfigurationId"),
				EventType:             types.StringValue(""),
				Enabled:               types.BoolValue(true),
				Matcher:               []alertconfiguration.TfMatcherModel{},
				MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{},
				ThresholdConfig:       []alertconfiguration.TfThresholdConfigModel{},
				Notification:          []alertconfiguration.TfNotificationModel{},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			resultModel := alertconfiguration.NewTfAlertConfigurationDSModel(tc.apiRespConfig, tc.projectID)
			assert.Equal(t, tc.expectedTFModel, resultModel, "created terraform model did not match expected output")
		})
	}
}

func TestAlertConfigurationSdkToDSModelList(t *testing.T) {
	testCases := map[string]struct {
		projectID       string
		definedOutputs  []string
		alerts          []admin.GroupAlertsConfig
		expectedTfModel []alertconfiguration.TFAlertConfigurationDSModel
	}{
		"Complete SDK model": {
			alerts: []admin.GroupAlertsConfig{
				{
					Enabled:       new(true),
					EventTypeName: new("EventType"),
					GroupId:       new("projectId"),
					Id:            new("alertConfigurationId"),
				},
			},
			projectID:      "projectId",
			definedOutputs: []string{"resource_hcl"},
			expectedTfModel: []alertconfiguration.TFAlertConfigurationDSModel{
				{
					ID: types.StringValue(conversion.EncodeStateID(map[string]string{
						"id":         "alertConfigurationId",
						"project_id": "projectId",
					})),
					ProjectID:             types.StringValue("projectId"),
					AlertConfigurationID:  types.StringValue("alertConfigurationId"),
					EventType:             types.StringValue("EventType"),
					Enabled:               types.BoolValue(true),
					Matcher:               []alertconfiguration.TfMatcherModel{},
					MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{},
					ThresholdConfig:       []alertconfiguration.TfThresholdConfigModel{},
					Notification:          []alertconfiguration.TfNotificationModel{},
					Output: []alertconfiguration.TfAlertConfigurationOutputModel{
						{
							Type:  types.StringValue("resource_hcl"),
							Label: types.StringValue("EventType_0"),
							Value: types.StringValue(`resource "mongodbatlas_alert_configuration" "EventType_0" {
  project_id = "projectId"
  event_type = "EventType"
  enabled    = true
}
`),
						},
					},
				},
			},
		},
		"Complete SDK model with SeverityOverride": {
			alerts: []admin.GroupAlertsConfig{
				{
					Enabled:          new(true),
					EventTypeName:    new("EventType"),
					GroupId:          new("projectId"),
					Id:               new("alertConfigurationId"),
					SeverityOverride: new("WARNING"),
				},
			},
			projectID:      "projectId",
			definedOutputs: []string{"resource_hcl"},
			expectedTfModel: []alertconfiguration.TFAlertConfigurationDSModel{
				{
					ID: types.StringValue(conversion.EncodeStateID(map[string]string{
						"id":         "alertConfigurationId",
						"project_id": "projectId",
					})),
					ProjectID:             types.StringValue("projectId"),
					AlertConfigurationID:  types.StringValue("alertConfigurationId"),
					EventType:             types.StringValue("EventType"),
					Enabled:               types.BoolValue(true),
					Matcher:               []alertconfiguration.TfMatcherModel{},
					MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{},
					ThresholdConfig:       []alertconfiguration.TfThresholdConfigModel{},
					Notification:          []alertconfiguration.TfNotificationModel{},
					Output: []alertconfiguration.TfAlertConfigurationOutputModel{
						{
							Type:  types.StringValue("resource_hcl"),
							Label: types.StringValue("EventType_0"),
							Value: types.StringValue(`resource "mongodbatlas_alert_configuration" "EventType_0" {
  project_id        = "projectId"
  event_type        = "EventType"
  enabled           = true
  severity_override = "WARNING"
}
`),
						},
					},
					SeverityOverride: types.StringValue("WARNING"),
				},
			},
		},
		"SDK model with nil EventTypeName": {
			alerts: []admin.GroupAlertsConfig{
				{
					Enabled: new(true),
					GroupId: new("projectId"),
					Id:      new("alertConfigurationId"),
				},
			},
			projectID:      "projectId",
			definedOutputs: []string{"resource_hcl"},
			expectedTfModel: []alertconfiguration.TFAlertConfigurationDSModel{
				{
					ID: types.StringValue(conversion.EncodeStateID(map[string]string{
						"id":         "alertConfigurationId",
						"project_id": "projectId",
					})),
					ProjectID:             types.StringValue("projectId"),
					AlertConfigurationID:  types.StringValue("alertConfigurationId"),
					EventType:             types.StringValue(""),
					Enabled:               types.BoolValue(true),
					Matcher:               []alertconfiguration.TfMatcherModel{},
					MetricThresholdConfig: []alertconfiguration.TfMetricThresholdConfigModel{},
					ThresholdConfig:       []alertconfiguration.TfThresholdConfigModel{},
					Notification:          []alertconfiguration.TfNotificationModel{},
					Output: []alertconfiguration.TfAlertConfigurationOutputModel{
						{
							Type:  types.StringValue("resource_hcl"),
							Label: types.StringValue("_0"),
							Value: types.StringValue(`resource "mongodbatlas_alert_configuration" "_0" {
  project_id = "projectId"
  event_type = ""
  enabled    = true
}
`),
						},
					},
				},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			resultModel := alertconfiguration.NewTFAlertConfigurationDSModelList(tc.alerts, tc.projectID, tc.definedOutputs)
			assert.Equal(t, tc.expectedTfModel, resultModel, "created terraform model did not match expected output")
		})
	}
}
