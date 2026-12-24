package alertconfiguration_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/alertconfiguration"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

const (
	resourceName         = "mongodbatlas_alert_configuration.test"
	dataSourceName       = "data.mongodbatlas_alert_configuration.test"
	dataSourcePluralName = "data.mongodbatlas_alert_configurations.test"
)

func TestAccConfigRSAlertConfiguration_basic(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configBasic(projectID, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(resourceName, "notification.#", "2"),
					resource.TestCheckNoResourceAttr(resourceName, "severity_override"),
					// Data source checks
					checkExists(dataSourceName),
					resource.TestCheckResourceAttr(dataSourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(dataSourceName, "notification.#", "2"),
					resource.TestCheckResourceAttrSet(dataSourceName, "notification.0.notifier_id"),
					resource.TestCheckResourceAttr(dataSourceName, "matcher.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "metric_threshold_config.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "threshold_config.#", "0"),
					resource.TestCheckNoResourceAttr(dataSourceName, "severity_override"),
				),
			},
			{
				Config: configBasic(projectID, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(resourceName, "notification.#", "2"),
					resource.TestCheckNoResourceAttr(resourceName, "severity_override"),
					// Data source checks
					checkExists(dataSourceName),
					resource.TestCheckResourceAttr(dataSourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(dataSourceName, "notification.#", "2"),
					resource.TestCheckResourceAttrSet(dataSourceName, "notification.0.notifier_id"),
					resource.TestCheckResourceAttr(dataSourceName, "matcher.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "metric_threshold_config.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "threshold_config.#", "0"),
					resource.TestCheckNoResourceAttr(dataSourceName, "severity_override"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportStateIdFunc:       importStateProjectIDFunc(resourceName),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"updated"},
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_outsideStreamProcessorMetricThreshold(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configOutsideStreamProcessorMetricThresholdAlert(projectID, 5),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "event_type", "OUTSIDE_STREAM_PROCESSOR_METRIC_THRESHOLD"),
					resource.TestCheckResourceAttr(resourceName, "metric_threshold_config.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "threshold_config.#", "0"),
					checkExists(dataSourceName),
					resource.TestCheckResourceAttr(dataSourceName, "metric_threshold_config.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "threshold_config.#", "0"),
				),
			},
			{
				// Regression test for https://github.com/mongodb/terraform-provider-mongodbatlas/issues/4729.
				// Notification-only update on the event type for which the read returns both metricThreshold and threshold.
				// Before the fix the PUT payload carried both fields and the API rejected it with DUPLICATE_THRESHOLD_FIELD.
				Config: configOutsideStreamProcessorMetricThresholdAlert(projectID, 10),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "event_type", "OUTSIDE_STREAM_PROCESSOR_METRIC_THRESHOLD"),
					resource.TestCheckResourceAttr(resourceName, "notification.0.interval_min", "10"),
					resource.TestCheckResourceAttr(resourceName, "metric_threshold_config.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "threshold_config.#", "0"),
				),
			},
			{
				// Regression test for the block-removal update path: the event type changes to one without a
				// threshold block and metric_threshold_config is removed. For OUTSIDE_STREAM_PROCESSOR_METRIC_THRESHOLD
				// the read returns both metricThreshold and threshold, so before the fix the PUT echoed both fields
				// back and the API rejected it with DUPLICATE_THRESHOLD_FIELD.
				Config: configWithoutThresholdAlert(projectID),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "event_type", "CLUSTER_MONGOS_IS_MISSING"),
					resource.TestCheckResourceAttr(resourceName, "metric_threshold_config.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "threshold_config.#", "0"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportStateIdFunc:       importStateProjectIDFunc(resourceName),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"updated"},
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withEmptyMetricThresholdConfig(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithEmptyMetricThresholdConfig(projectID, true),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withEmptyMatcherMetricThresholdConfig(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithEmptyMatcherMetricThresholdConfig(projectID, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(resourceName, "notification.#", "1"),
				),
			},
		},
	})
}
func TestAccConfigRSAlertConfiguration_withNotifications(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithNotifications(projectID, true, true, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
			{
				Config: configWithNotifications(projectID, false, false, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
			{
				ResourceName:            resourceName,
				ImportStateIdFunc:       importStateProjectIDFunc(resourceName),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"updated"},
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withOperationsContact(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
		delayMin  = 5
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				// interval_min is always set because Atlas rejects this alert without it.
				Config: configWithOperationsContact(projectID, nil, 5),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "notification.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "notification.0.type_name", "GROUP"),
					resource.TestCheckResourceAttr(resourceName, "notification.1.type_name", "OPERATIONS_CONTACT"),
					resource.TestCheckResourceAttr(resourceName, "notification.1.interval_min", "5"),
				),
			},
			{
				Config: configWithOperationsContact(projectID, &delayMin, 10),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "notification.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "notification.1.type_name", "OPERATIONS_CONTACT"),
					resource.TestCheckResourceAttr(resourceName, "notification.1.delay_min", "5"),
					resource.TestCheckResourceAttr(resourceName, "notification.1.interval_min", "10"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportStateIdFunc:       importStateProjectIDFunc(resourceName),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"updated"},
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withMatchers(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithMatchers(projectID, true, false, true,
					map[string]any{
						"fieldName": "TYPE_NAME",
						"operator":  "EQUALS",
						"value":     "SECONDARY",
					},
					map[string]any{
						"fieldName": "TYPE_NAME",
						"operator":  "CONTAINS",
						"value":     "MONGOS",
					}),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
			{
				Config: configWithMatchers(projectID, false, true, false,
					map[string]any{
						"fieldName": "TYPE_NAME",
						"operator":  "NOT_EQUALS",
						"value":     "SECONDARY",
					},
					map[string]any{
						"fieldName": "HOSTNAME",
						"operator":  "EQUALS",
						"value":     "PRIMARY",
					}),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withMetricUpdated(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithMetricUpdated(projectID, true, 99.0),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
			{
				Config: configWithMetricUpdated(projectID, false, 89.7),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withThreshold(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithThreshold(projectID, true, 1),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
			{
				Config: configWithThreshold(projectID, false, 3),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(dataSourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(dataSourceName, "notification.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "matcher.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "threshold_config.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "metric_threshold_config.#", "0"),
				),
			},
			{
				// threshold_config is removed together with the event type change; before the fix the PUT
				// re-sent the threshold returned by the read instead of clearing it.
				Config: configWithoutThresholdAlert(projectID),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "event_type", "CLUSTER_MONGOS_IS_MISSING"),
					resource.TestCheckResourceAttr(resourceName, "threshold_config.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "metric_threshold_config.#", "0"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportStateIdFunc:       importStateProjectIDFunc(resourceName),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"updated", "matcher.0.field_name"},
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withoutRoles(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithoutRoles(projectID, true, 99.0),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_addNotification(t *testing.T) {
	projectID := acc.ProjectIDExecution(t)
	step1Checks := []resource.TestCheckFunc{
		checkExists(resourceName),
		resource.TestCheckResourceAttr(resourceName, "notification.0.type_name", "EMAIL"),
		resource.TestCheckResourceAttr(resourceName, "notification.0.email_address", "test@mongodb.com"),
		resource.TestCheckResourceAttr(resourceName, "notification.0.email_enabled", "false"),
		resource.TestCheckResourceAttr(resourceName, "notification.0.sms_enabled", "false"),
	}
	step2Checks := step1Checks
	step2Checks = append(step2Checks,
		resource.TestCheckResourceAttr(resourceName, "notification.1.type_name", "EMAIL"),
		resource.TestCheckResourceAttr(resourceName, "notification.1.email_address", "ops-team@example.com"),
		resource.TestCheckResourceAttr(resourceName, "notification.1.email_enabled", "false"),
		resource.TestCheckResourceAttr(resourceName, "notification.1.sms_enabled", "false"),
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configAddNotification(projectID, false),
				Check:  resource.ComposeAggregateTestCheckFunc(step1Checks...),
			},
			{
				Config: configAddNotification(projectID, true),
				Check:  resource.ComposeAggregateTestCheckFunc(step2Checks...),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withoutOptionalAttributes(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithEmptyOptionalAttributes(projectID),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_importIncorrectId(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configBasic(projectID, true),
			},
			{
				ResourceName:  resourceName,
				ImportState:   true,
				ImportStateId: "incorrect_id_without_project_id_and_dash",
				ExpectError:   regexp.MustCompile("import format error"),
			},
		},
	})
}

// dummy keys used for credential values in third party notifications
const dummy32CharKey = "11111111111111111111111111111111"
const dummy36CharKey = "11111111-1111-1111-1111-111111111111"

func TestAccConfigRSAlertConfiguration_updatePagerDutyWithNotifierId(t *testing.T) {
	var (
		projectID  = acc.ProjectIDExecution(t)
		serviceKey = dummy32CharKey
		notifierID = "651dd9336afac13e1c112222"
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithPagerDutyNotifierID(projectID, notifierID, 10, &serviceKey),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(resourceName, "notification.0.delay_min", "10"),
					resource.TestCheckResourceAttr(resourceName, "notification.0.service_key", serviceKey),
				),
			},
			{
				Config: configWithPagerDutyNotifierID(projectID, notifierID, 15, nil),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(resourceName, "notification.0.delay_min", "15"),
				),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withDataDog(t *testing.T) {
	resource.Test(t, *datadogTestCase(t)) // not run in parallel so acc and mig tests don't interfere
}

func datadogTestCase(t *testing.T) *resource.TestCase {
	t.Helper()

	var (
		projectID = acc.ProjectIDExecution(t)
		ddAPIKey  = dummy32CharKey
		ddRegion  = "US"

		groupNotificationMap = map[string]string{
			"type_name":    "GROUP",
			"interval_min": "5",
			"delay_min":    "0",
		}

		ddNotificationMap = map[string]string{
			"type_name":       "DATADOG",
			"interval_min":    "5",
			"delay_min":       "0",
			"datadog_api_key": ddAPIKey,
			"datadog_region":  ddRegion,
		}

		ddNotificationUpdatedMap = map[string]string{
			"type_name":       "DATADOG",
			"interval_min":    "6",
			"delay_min":       "0",
			"datadog_api_key": ddAPIKey,
			"datadog_region":  ddRegion,
		}
	)

	return &resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithDataDog(projectID, ddAPIKey, ddRegion, true, ddNotificationMap, groupNotificationMap),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "notification.*", groupNotificationMap),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "notification.*", ddNotificationMap),
				),
			},
			{
				Config: configWithDataDog(projectID, ddAPIKey, ddRegion, true, ddNotificationUpdatedMap, groupNotificationMap),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "notification.*", groupNotificationMap),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "notification.*", ddNotificationUpdatedMap),
				),
			},
		},
	}
}
func TestAccConfigRSAlertConfiguration_withPagerDuty(t *testing.T) {
	var (
		projectID  = acc.ProjectIDExecution(t)
		serviceKey = dummy32CharKey
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithPagerDuty(projectID, serviceKey, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
			{
				ResourceName:      resourceName,
				ImportStateIdFunc: importStateProjectIDFunc(resourceName),
				ImportState:       true,
				ImportStateVerify: true,
				// service key is not returned by api in import operation
				// integration_id is not returned during Create
				ImportStateVerifyIgnore: []string{"updated", "notification.0.service_key", "notification.0.integration_id"},
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withEmailToPagerDuty(t *testing.T) {
	var (
		projectID  = acc.ProjectIDExecution(t)
		serviceKey = dummy32CharKey
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithEmail(projectID, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
			{
				Config: configWithPagerDuty(projectID, serviceKey, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
			{
				ResourceName:      resourceName,
				ImportStateIdFunc: importStateProjectIDFunc(resourceName),
				ImportState:       true,
				ImportStateVerify: true,
				// service_key is not returned by api in import operation
				// integration_id is not returned during Create
				ImportStateVerifyIgnore: []string{"updated", "notification.0.service_key", "notification.0.integration_id"},
			},
		},
	})
}

func TestAccConfigAlertConfiguration_PagerDutyUsingIntegrationID(t *testing.T) {
	// create a new project as it need to ensure no third party integration has already been created
	var (
		orgID       = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName = acc.RandomProjectName()
		serviceKey  = dummy32CharKey
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithPagerDutyIntegrationID(orgID, projectName, serviceKey),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttrSet(resourceName, "notification.0.integration_id"),
					resource.TestCheckResourceAttrSet(dataSourceName, "notification.0.integration_id"),
				),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withOpsGenie(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
		apiKey    = dummy36CharKey
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithOpsGenie(projectID, apiKey, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withVictorOps(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
		apiKey    = dummy36CharKey
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithVictorOps(projectID, apiKey, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
				),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_updateNotificationTypeFromTeamsToPagerDuty(t *testing.T) {
	// This test reproduces issue #3869: updating from MICROSOFT_TEAMS with interval_min
	// to PAGER_DUTY should work without requiring deletion and recreation
	var (
		projectID       = acc.ProjectIDExecution(t)
		teamsWebhookURL = "https://outlook.office.com/webhook/11111111-1111-1111-1111-111111111111@22222222-2222-2222-2222-222222222222/IncomingWebhook/33333333333333333333333333333333/44444444-4444-4444-4444-444444444444"
		pagerDutyKey    = dummy32CharKey
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				// Verify that explicitly setting interval_min with PAGER_DUTY fails at schema validation level
				Config:      configWithPagerDutyAndIntervalMin(projectID, pagerDutyKey, true),
				ExpectError: regexp.MustCompile(`(?s).*'interval_min'.*must not be set.*PAGER_DUTY`),
			},
			{
				Config: configWithTeamsNotificationAndIntervalMin(projectID, teamsWebhookURL, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(resourceName, "notification.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "notification.0.type_name", "MICROSOFT_TEAMS"),
					resource.TestCheckResourceAttr(resourceName, "notification.0.interval_min", "30"),
				),
			},
			{
				Config: configWithPagerDutyNotification(projectID, pagerDutyKey, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(resourceName, "notification.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "notification.0.type_name", "PAGER_DUTY"),
					// interval_min should not be set for PAGER_DUTY
					resource.TestCheckNoResourceAttr(resourceName, "notification.0.interval_min"),
				),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withWebhookTemplates(t *testing.T) {
	var (
		projectID    = acc.ProjectIDExecution(t)
		webhookURL   = "https://webhook.com/xxxx"
		bodyTemplate = `{"alert": "${eventType}", "project": "${projectId}"}`
		headers      = `{"X-Custom-Header": "static-value"}`
		updatedBody  = `{"alert": "${eventType}"}`
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithWebhookTemplates(projectID, webhookURL, bodyTemplate, headers),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "notification.0.type_name", "WEBHOOK"),
					resource.TestCheckResourceAttr(resourceName, "notification.0.webhook_url", webhookURL),
					resource.TestCheckResourceAttr(resourceName, "notification.0.webhook_body_template", bodyTemplate),
					resource.TestCheckResourceAttr(resourceName, "notification.0.webhook_headers_template", headers),
				),
			},
			{
				// Import while the templates are configured. Sensitive attributes are
				// redacted by the API on read, so the imported state has them null.
				ResourceName:      resourceName,
				ImportStateIdFunc: importStateProjectIDFunc(resourceName),
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"updated",
					"notification.0.webhook_url",
					"notification.0.webhook_body_template",
					"notification.0.webhook_headers_template",
					"notification.0.integration_id",
				},
			},
			{
				// Update body template and unset headers template.
				Config: configWithWebhookTemplates(projectID, webhookURL, updatedBody, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "notification.0.webhook_body_template", updatedBody),
					resource.TestCheckNoResourceAttr(resourceName, "notification.0.webhook_headers_template"),
				),
			},
			{
				// Unset both templates.
				Config: configWithWebhookTemplates(projectID, webhookURL, "", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckNoResourceAttr(resourceName, "notification.0.webhook_body_template"),
					resource.TestCheckNoResourceAttr(resourceName, "notification.0.webhook_headers_template"),
				),
			},
		},
	})
}

func TestAccConfigRSAlertConfiguration_withSeverityOverride(t *testing.T) {
	var (
		projectID  = acc.ProjectIDExecution(t)
		errorStr   = "ERROR"
		warningStr = "WARNING"
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithSeverityOverride(projectID, &errorStr),
				Check:  checkSeverityOverride(&errorStr),
			},
			{
				Config: configWithSeverityOverride(projectID, &warningStr),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: checkSeverityOverride(&warningStr),
			},
			{
				Config: configWithSeverityOverride(projectID, nil),
				Check:  checkSeverityOverride(nil),
			},
		},
	})
}

func checkExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}
		ids := conversion.DecodeStateID(rs.Primary.ID)
		_, _, err := acc.ConnV2().AlertConfigurationsAPI.GetAlertConfig(context.Background(), ids[alertconfiguration.EncodedIDKeyProjectID], ids[alertconfiguration.EncodedIDKeyAlertID]).Execute()
		if err != nil {
			return fmt.Errorf("the Alert Configuration(%s) does not exist", ids[alertconfiguration.EncodedIDKeyAlertID])
		}
		return nil
	}
}

func checkSeverityOverride(severity *string) resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{checkExists(resourceName), checkExists(dataSourceName)}
	if severity == nil {
		checks = append(checks,
			resource.TestCheckNoResourceAttr(resourceName, "severity_override"),
			resource.TestCheckNoResourceAttr(dataSourceName, "severity_override"),
		)
	} else {
		checks = append(checks,
			resource.TestCheckResourceAttr(resourceName, "severity_override", *severity),
			resource.TestCheckResourceAttr(dataSourceName, "severity_override", *severity),
		)
	}
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func checkDestroy() resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "mongodbatlas_alert_configuration" {
				continue
			}
			ids := conversion.DecodeStateID(rs.Primary.ID)
			alert, _, err := acc.ConnV2().AlertConfigurationsAPI.GetAlertConfig(context.Background(), ids[alertconfiguration.EncodedIDKeyProjectID], ids[alertconfiguration.EncodedIDKeyAlertID]).Execute()
			if alert != nil {
				return fmt.Errorf("the Project Alert Configuration(%s) still exists %s", ids[alertconfiguration.EncodedIDKeyAlertID], err)
			}
		}
		return nil
	}
}

func importStateProjectIDFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}
		return fmt.Sprintf("%s/%s", rs.Primary.Attributes["project_id"], rs.Primary.Attributes["alert_configuration_id"]), nil
	}
}

func configBasic(projectID string, enabled bool) string {
	return fmt.Sprintf(`
	resource "mongodbatlas_alert_configuration" "test" {
		project_id = %[1]q
		enabled    = %[2]t
		event_type = "OUTSIDE_METRIC_THRESHOLD"

		notification {
			type_name     = "GROUP"
			interval_min  = 5
			delay_min     = 0
			sms_enabled   = false
			email_enabled = true
			roles = ["GROUP_DATA_ACCESS_READ_ONLY", "GROUP_CLUSTER_MANAGER", "GROUP_DATA_ACCESS_ADMIN"]
		}

		notification {
			type_name     = "ORG"
			interval_min  = 5
			delay_min     = 0
			sms_enabled   = true
			email_enabled = false
		}

		matcher {
			field_name = "HOSTNAME_AND_PORT"
			operator   = "EQUALS"
			value      = "SECONDARY"
		}

		metric_threshold_config {
			metric_name = "ASSERT_REGULAR"
			operator    = "LESS_THAN"
			threshold   = 99.0
			units       = "RAW"
			mode        = "AVERAGE"
		}
	}

	data "mongodbatlas_alert_configuration" "test" {
		project_id             = mongodbatlas_alert_configuration.test.project_id
		alert_configuration_id = mongodbatlas_alert_configuration.test.id
	}
	`, projectID, enabled)
}

func configOutsideStreamProcessorMetricThresholdAlert(projectID string, intervalMin int) string {
	return fmt.Sprintf(`
	resource "mongodbatlas_alert_configuration" "test" {
		project_id = %[1]q
		enabled    = true
		event_type = "OUTSIDE_STREAM_PROCESSOR_METRIC_THRESHOLD"

		notification {
			type_name     = "GROUP"
			interval_min  = %[2]d
			delay_min     = 0
			sms_enabled   = false
			email_enabled = true
		}

		metric_threshold_config {
			metric_name = "STREAM_PROCESSOR_CHANGE_STREAM_LAG"
			operator    = "GREATER_THAN"
			threshold   = 0.0
			units       = "NANOSECONDS"
			mode        = "AVERAGE"
		}
	}

	data "mongodbatlas_alert_configuration" "test" {
		project_id             = mongodbatlas_alert_configuration.test.project_id
		alert_configuration_id = mongodbatlas_alert_configuration.test.id
	}
	`, projectID, intervalMin)
}

// configWithoutThresholdAlert switches the alert configuration to an event type that takes no threshold block,
// removing metric_threshold_config or threshold_config from the configuration in the same update.
func configWithoutThresholdAlert(projectID string) string {
	return fmt.Sprintf(`
	resource "mongodbatlas_alert_configuration" "test" {
		project_id = %[1]q
		enabled    = true
		event_type = "CLUSTER_MONGOS_IS_MISSING"

		notification {
			type_name     = "GROUP"
			interval_min  = 5
			delay_min     = 0
			sms_enabled   = false
			email_enabled = true
		}
	}
	`, projectID)
}

func configWithNotifications(projectID string, enabled, smsEnabled, emailEnabled bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			event_type = "NO_PRIMARY"
			enabled    = %[2]t

			notification {
				type_name     = "GROUP"
				interval_min  = 5
				delay_min     = 0
				sms_enabled   = %[3]t
				email_enabled = %[4]t
				roles = ["GROUP_DATA_ACCESS_READ_ONLY"]
			}

			notification {
				type_name     = "ORG"
				interval_min  = 5
				delay_min     = 1
				sms_enabled   = %[3]t
				email_enabled = %[4]t
			}
		}
	`, projectID, enabled, smsEnabled, emailEnabled)
}

// configWithOperationsContact returns a stateful alert with an ordinary GROUP notification next to an
// OPERATIONS_CONTACT one. A nil delayMin omits delay_min from the OPERATIONS_CONTACT block.
func configWithOperationsContact(projectID string, delayMin *int, intervalMin int) string {
	var delayMinString string
	if delayMin != nil {
		delayMinString = fmt.Sprintf("delay_min = %d", *delayMin)
	}
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = true
			event_type = "OUTSIDE_METRIC_THRESHOLD"

			notification {
				type_name     = "GROUP"
				interval_min  = 5
				delay_min     = 0
				sms_enabled   = false
				email_enabled = true
			}

			notification {
				type_name    = "OPERATIONS_CONTACT"
				interval_min = %[2]d
				%[3]s
			}

			matcher {
				field_name = "HOSTNAME_AND_PORT"
				operator   = "EQUALS"
				value      = "SECONDARY"
			}

			metric_threshold_config {
				metric_name = "ASSERT_REGULAR"
				operator    = "LESS_THAN"
				threshold   = 99.0
				units       = "RAW"
				mode        = "AVERAGE"
			}
		}
	`, projectID, intervalMin, delayMinString)
}

func configWithMatchers(projectID string, enabled, smsEnabled, emailEnabled bool, m1, m2 map[string]any) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[2]t
			event_type = "HOST_DOWN"

			notification {
				type_name     = "GROUP"
				interval_min  = 5
				delay_min     = 0
				sms_enabled   = %[3]t
				email_enabled = %[4]t
				roles = ["GROUP_DATA_ACCESS_READ_ONLY", "GROUP_CLUSTER_MANAGER"]
			}

			matcher {
				field_name = %[5]q
				operator   = %[6]q
				value      = %[7]q
			}
			matcher {
				field_name = %[8]q
				operator   = %[9]q
				value      = %[10]q
			}
		}
	`, projectID, enabled, smsEnabled, emailEnabled,
		m1["fieldName"], m1["operator"], m1["value"],
		m2["fieldName"], m2["operator"], m2["value"])
}

func configWithMetricUpdated(projectID string, enabled bool, threshold float64) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[2]t
			event_type = "OUTSIDE_METRIC_THRESHOLD"

			notification {
				type_name     = "GROUP"
				interval_min  = 5
				delay_min     = 0
				sms_enabled   = false
				email_enabled = true
				roles = ["GROUP_DATA_ACCESS_READ_ONLY"]
			}

			matcher {
				field_name = "HOSTNAME_AND_PORT"
				operator   = "EQUALS"
				value      = "SECONDARY"
			}

			metric_threshold_config {
				metric_name = "ASSERT_REGULAR"
				operator    = "LESS_THAN"
				threshold   = %[3]f
				units       = "RAW"
				mode        = "AVERAGE"
			}
		}
	`, projectID, enabled, threshold)
}

func configWithoutRoles(projectID string, enabled bool, threshold float64) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[2]t
			event_type = "OUTSIDE_METRIC_THRESHOLD"

			notification {
				type_name     = "EMAIL"
				email_address = "mongodbatlas.testing@gmail.com"
				interval_min  = 5
				delay_min     = 0
				sms_enabled   = false
				email_enabled = false
			}

			matcher {
				field_name = "HOSTNAME_AND_PORT"
				operator   = "EQUALS"
				value      = "SECONDARY"
			}

			metric_threshold_config {
				metric_name = "ASSERT_REGULAR"
				operator    = "LESS_THAN"
				threshold   = %[3]f
				units       = "RAW"
				mode        = "AVERAGE"
			}
		}
	`, projectID, enabled, threshold)
}

func configWithDataDog(projectID, dataDogAPIKey, dataDogRegion string, enabled bool, ddNotificationMap, groupNotificationMap map[string]string) string {
	ddNotificationBlock := fmt.Sprintf(`
	notification {
		type_name = %[1]q
		datadog_api_key = mongodbatlas_third_party_integration.atlas_datadog.api_key
		datadog_region = mongodbatlas_third_party_integration.atlas_datadog.region
		interval_min  = %[2]v
		delay_min     = %[3]v
	}
	`, ddNotificationMap["type_name"], ddNotificationMap["interval_min"], ddNotificationMap["delay_min"])

	groupNotificationBlock := fmt.Sprintf(`
	notification {
		type_name     = %[1]q
		interval_min  = %[2]v
		delay_min     = %[3]v
		sms_enabled   = false
		email_enabled = true
		roles         = ["GROUP_OWNER"]
	}
	`, groupNotificationMap["type_name"], groupNotificationMap["interval_min"], groupNotificationMap["delay_min"])

	return fmt.Sprintf(`
		resource "mongodbatlas_third_party_integration" "atlas_datadog" {
			project_id = %[1]q
			api_key    = %[2]q
			region     = %[3]q
			type = "DATADOG"
		}

		resource "mongodbatlas_alert_configuration" "test" {
			project_id = mongodbatlas_third_party_integration.atlas_datadog.project_id
			event_type = "REPLICATION_OPLOG_WINDOW_RUNNING_OUT"
			enabled    = %[4]t

			%[5]s

			%[6]s

			matcher {
				field_name = "REPLICA_SET_NAME"
				operator   = "EQUALS"
				value      = "SECONDARY"
			}

			threshold_config {
				operator    = "LESS_THAN"
				threshold   = 72
				units       = "HOURS"
			}
		}
	`, projectID, dataDogAPIKey, dataDogRegion, enabled, groupNotificationBlock, ddNotificationBlock)
}

func configWithPagerDuty(projectID, serviceKey string, enabled bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[3]t
			event_type = "NO_PRIMARY"

			notification {
				type_name    = "PAGER_DUTY"
				service_key  = %[2]q
				delay_min    = 0
			}
		}
	`, projectID, serviceKey, enabled)
}

func configWithEmail(projectID string, enabled bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[2]t
			event_type = "NO_PRIMARY"

			notification {
				type_name     = "EMAIL"
				interval_min  = 60
				email_address = "test@mongodbtest.com"
			}
		}
	`, projectID, enabled)
}

func configWithPagerDutyIntegrationID(orgID, projectName, serviceKey string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
			org_id = %[1]q
			name   = %[2]q
		}
	
		resource "mongodbatlas_third_party_integration" "test" {
			project_id = mongodbatlas_project.test.id
			type = "PAGER_DUTY"
			service_key = %[3]q
		}

		resource "mongodbatlas_alert_configuration" "test" {
			project_id = mongodbatlas_project.test.id
			enabled    = true
			event_type = "USERS_WITHOUT_MULTI_FACTOR_AUTH"
		  
			notification {
				type_name     = "PAGER_DUTY"
				integration_id = mongodbatlas_third_party_integration.test.id
			}
		}

		data "mongodbatlas_alert_configuration" "test" {
			project_id             = mongodbatlas_alert_configuration.test.project_id
			alert_configuration_id = mongodbatlas_alert_configuration.test.id
		}
	`, orgID, projectName, serviceKey)
}

func configWithPagerDutyNotifierID(projectID, notifierID string, delayMin int, serviceKey *string) string {
	var serviceKeyString string
	if serviceKey != nil {
		serviceKeyString = fmt.Sprintf(`service_key = %q`, *serviceKey)
	}
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = true
			event_type = "NO_PRIMARY"

			notification {
				type_name    = "PAGER_DUTY"
				notifier_id  = %[2]q
				%[3]s
				delay_min    = %[4]d
			}
		}
	`, projectID, notifierID, serviceKeyString, delayMin)
}

func configWithOpsGenie(projectID, apiKey string, enabled bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[3]t
			event_type = "NO_PRIMARY"

			notification {
				type_name          = "OPS_GENIE"
				ops_genie_api_key  = %[2]q
				ops_genie_region   = "US"
				delay_min          = 0
			}
		}
	`, projectID, apiKey, enabled)
}

func configWithVictorOps(projectID, apiKey string, enabled bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[3]t
			event_type = "NO_PRIMARY"

			notification {
				type_name              = "VICTOR_OPS"
				victor_ops_api_key     = %[2]q
				victor_ops_routing_key = "testing"
				delay_min              = 0
			}
		}
	`, projectID, apiKey, enabled)
}

func configWithWebhookTemplates(projectID, webhookURL, bodyTemplate, headersTemplate string) string {
	var templates string
	if bodyTemplate != "" {
		templates += fmt.Sprintf("webhook_body_template    = %q\n", escapeHclInterpolation(bodyTemplate))
	}
	if headersTemplate != "" {
		templates += fmt.Sprintf("webhook_headers_template = %q\n", escapeHclInterpolation(headersTemplate))
	}
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = true
			event_type = "NO_PRIMARY"

			notification {
				type_name    = "WEBHOOK"
				webhook_url  = %[2]q
				interval_min = 5
				%[3]s
			}
		}
	`, projectID, webhookURL, templates)
}

// escapeHclInterpolation doubles the dollar sign so Terraform renders ${field} literally in the config.
func escapeHclInterpolation(s string) string {
	return strings.ReplaceAll(s, "${", "$${")
}

func configWithTeamsNotificationAndIntervalMin(projectID, webhookURL string, enabled bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[3]t
			event_type = "NO_PRIMARY"

			notification {
				type_name                   = "MICROSOFT_TEAMS"
				microsoft_teams_webhook_url = %[2]q
				interval_min                = 30
				delay_min                   = 0
			}
		}
	`, projectID, webhookURL, enabled)
}

func configWithPagerDutyNotification(projectID, serviceKey string, enabled bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[3]t
			event_type = "NO_PRIMARY"

			notification {
				type_name   = "PAGER_DUTY"
				service_key = %[2]q
				delay_min   = 0
			}
		}
	`, projectID, serviceKey, enabled)
}

func configWithPagerDutyAndIntervalMin(projectID, serviceKey string, enabled bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[3]t
			event_type = "NO_PRIMARY"

			notification {
				type_name   = "PAGER_DUTY"
				service_key = %[2]q
				interval_min = 30
				delay_min   = 0
			}
		}
	`, projectID, serviceKey, enabled)
}

func configWithEmptyMetricThresholdConfig(projectID string, enabled bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[2]t
			event_type = "REPLICATION_OPLOG_WINDOW_RUNNING_OUT"

			notification {
				type_name     = "GROUP"
				interval_min  = 60
				delay_min     = 0
				sms_enabled   = true
				email_enabled = false
			roles         = ["GROUP_OWNER"]
			}

			threshold_config {
				operator    = "LESS_THAN"
				threshold   = 72
				units       = "HOURS"
			}
		}
	`, projectID, enabled)
}

func configWithEmptyMatcherMetricThresholdConfig(projectID string, enabled bool) string {
	return fmt.Sprintf(`
resource "mongodbatlas_alert_configuration" "test" {
  project_id = %[1]q
  enabled    = %[2]t
  event_type = "CLUSTER_MONGOS_IS_MISSING"

  notification {
    type_name     = "GROUP"
    interval_min  = 60
    delay_min     = 0
    sms_enabled   = true
    email_enabled = false
	roles         = ["GROUP_OWNER"]
  }
}
	`, projectID, enabled)
}

// configWithEmptyOptionalAttributes does not define notification.delay_min, notification.sms_enabled, and metric_threshold_config.threshold.
func configWithEmptyOptionalAttributes(projectID string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			event_type = "OUTSIDE_METRIC_THRESHOLD"

			notification {
			  type_name     = "ORG"
			  interval_min  = 5
			  email_enabled   = true
			}

			metric_threshold_config {
			  metric_name = "ASSERT_REGULAR"
			  operator    = "LESS_THAN"
			  units       = "RAW"
			  mode        = "AVERAGE"
			}
		  }
	`, projectID)
}

func configWithEmptyOptionalBlocks(projectID string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			event_type = "NO_PRIMARY"
			enabled    = true

			notification {
				type_name     = "GROUP"
				interval_min  = 5
				delay_min     = 0
				sms_enabled   = true
				email_enabled = false
				roles = ["GROUP_DATA_ACCESS_READ_ONLY"]
			}
		}
	`, projectID)
}

func configWithSeverityOverride(projectID string, severity *string) string {
	severityOverride := ""
	if severity != nil {
		severityOverride = fmt.Sprintf("severity_override = %[1]q", *severity)
	}

	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id        = %[1]q
			enabled           = true
			event_type        = "NO_PRIMARY"
			%[2]s

			notification {
				type_name     = "EMAIL"
				interval_min  = 60
				email_address = "test@mongodbtest.com"
			}
		}

		data "mongodbatlas_alert_configuration" "test" {
			project_id             = mongodbatlas_alert_configuration.test.project_id
			alert_configuration_id = mongodbatlas_alert_configuration.test.id
		}
		`, projectID, severityOverride)
}

func TestAccConfigDSAlertConfiguration_withOutput(t *testing.T) {
	var (
		projectID   = acc.ProjectIDExecution(t)
		outputLabel = "resource_import"
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithOutputs(projectID, outputLabel),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(dataSourceName),
					resource.TestCheckResourceAttr(dataSourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(dataSourceName, "notification.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "output.0.label", outputLabel),
					resource.TestCheckResourceAttr(dataSourceName, "output.0.type", "resource_import"),
					resource.TestCheckResourceAttrWith(dataSourceName, "output.0.value", acc.MatchesExpression("terraform import mongodbatlas_alert_configuration.*")),
					resource.TestCheckResourceAttr(dataSourceName, "output.1.label", outputLabel),
					resource.TestCheckResourceAttr(dataSourceName, "output.1.type", "resource_hcl"),
					resource.TestCheckResourceAttrWith(dataSourceName, "output.1.value", acc.MatchesExpression("resource \"mongodbatlas_alert_configuration\".*")),
				),
			},
		},
	})
}

func TestAccConfigDSAlertConfiguration_withPagerDuty(t *testing.T) {
	var (
		projectID  = acc.ProjectIDExecution(t)
		serviceKey = dummy32CharKey
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy(),
		Steps: []resource.TestStep{
			{
				Config: configWithPagerDutyDS(projectID, serviceKey, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(dataSourceName),
					resource.TestCheckResourceAttr(dataSourceName, "project_id", projectID),
				),
			},
		},
	})
}

// Plural Data Source Tests
func TestAccConfigDSAlertConfigurations_basic(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config: configBasicPluralDS(projectID),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkCount(dataSourcePluralName),
					resource.TestCheckResourceAttr(dataSourcePluralName, "project_id", projectID),
					resource.TestCheckNoResourceAttr(dataSourcePluralName, "total_count"),
				),
			},
		},
	})
}

func TestAccConfigDSAlertConfigurations_withOutputTypes(t *testing.T) {
	var (
		projectID   = acc.ProjectIDExecution(t)
		outputTypes = []string{"resource_hcl", "resource_import"}
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config: configOutputType(projectID, outputTypes),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkCount(dataSourcePluralName),
					resource.TestCheckResourceAttr(dataSourcePluralName, "project_id", projectID),
					resource.TestCheckResourceAttr(dataSourcePluralName, "results.0.output.#", "2"),
				),
			},
		},
	})
}

func TestAccConfigDSAlertConfigurations_invalidOutputTypeValue(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config:      configOutputType(projectID, []string{"resource_hcl", "invalid_type"}),
				ExpectError: regexp.MustCompile("value must be one of:"),
			},
		},
	})
}

func TestAccConfigDSAlertConfigurations_totalCount(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config: configTotalCount(projectID),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkCount(dataSourcePluralName),
					resource.TestCheckResourceAttr(dataSourcePluralName, "project_id", projectID),
					resource.TestCheckResourceAttrSet(dataSourcePluralName, "total_count"),
				),
			},
		},
	})
}

func configWithThreshold(projectID string, enabled bool, threshold float64) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = %[2]t
			event_type = "REPLICATION_OPLOG_WINDOW_RUNNING_OUT"

			notification {
				type_name     = "GROUP"
				interval_min  = 5
				delay_min     = 0
				sms_enabled   = false
				email_enabled = true
				roles = ["GROUP_DATA_ACCESS_READ_ONLY", "GROUP_CLUSTER_MANAGER"]
			}

			matcher {
				field_name = "REPLICA_SET_NAME"
				operator   = "EQUALS"
				value      = "SECONDARY"
			}

			threshold_config {
				operator    = "LESS_THAN"
				units       = "HOURS"
				threshold   = %[3]f
			}
		}

		data "mongodbatlas_alert_configuration" "test" {
			project_id             = mongodbatlas_alert_configuration.test.project_id
			alert_configuration_id = mongodbatlas_alert_configuration.test.id
		}
	`, projectID, enabled, threshold)
}

func configWithOutputs(projectID, outputLabel string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q

			event_type = "NO_PRIMARY"
			enabled    = true

			notification {
				type_name     = "GROUP"
				interval_min  = 5
				delay_min     = 0
				sms_enabled   = true
				email_enabled = false
				roles = ["GROUP_DATA_ACCESS_READ_ONLY"]
			}
		}

		data "mongodbatlas_alert_configuration" "test" {
			project_id             = mongodbatlas_alert_configuration.test.project_id
			alert_configuration_id = mongodbatlas_alert_configuration.test.id

			output {
				type = "resource_import"
				label = %[2]q
			}
			output {
				type = "resource_hcl"
				label = %[2]q
			}
		}
	`, projectID, outputLabel)
}

func configWithPagerDutyDS(projectID, serviceKey string, enabled bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			enabled    = "%[3]t"
			event_type = "NO_PRIMARY"

			notification {
				type_name    = "PAGER_DUTY"
				service_key  = %[2]q
				delay_min    = 0
			}
		}

		data "mongodbatlas_alert_configuration" "test" {
			project_id             = mongodbatlas_alert_configuration.test.project_id
			alert_configuration_id = mongodbatlas_alert_configuration.test.id
		}
	`, projectID, serviceKey, enabled)
}

func configBasicPluralDS(projectID string) string {
	return fmt.Sprintf(`
		data "mongodbatlas_alert_configurations" "test" {
			project_id = %[1]q

			list_options {
				page_num = 0
			}
		}
	`, projectID)
}

func configOutputType(projectID string, outputTypes []string) string {
	return fmt.Sprintf(`
		data "mongodbatlas_alert_configurations" "test" {
			project_id = %[1]q
			output_type = %[2]s
		}
	`, projectID, strings.ReplaceAll(fmt.Sprintf("%+q", outputTypes), " ", ","))
}

func configTotalCount(projectID string) string {
	return fmt.Sprintf(`
		data "mongodbatlas_alert_configurations" "test" {
			project_id = %[1]q

			list_options {
				include_count = true
			}
		}
	`, projectID)
}

func checkCount(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}
		ids := conversion.DecodeStateID(rs.Primary.ID)
		projectID := ids["project_id"]

		alertResp, _, err := acc.ConnV2().AlertConfigurationsAPI.ListAlertConfigs(context.Background(), projectID).Execute()

		if err != nil {
			return fmt.Errorf("the Alert Configurations List for project (%s) could not be read", projectID)
		}

		resultsCountAttr := rs.Primary.Attributes["results.#"]
		var resultsCount int
		if resultsCount, err = strconv.Atoi(resultsCountAttr); err != nil {
			return fmt.Errorf("%s results count is somehow not a number %s", resourceName, resultsCountAttr)
		}

		if resultsCount != len(alertResp.GetResults()) {
			return fmt.Errorf("%s results count (%d) did not match that of current Alert Configurations (%d)", resourceName, resultsCount, len(alertResp.GetResults()))
		}

		if totalCountAttr := rs.Primary.Attributes["total_count"]; totalCountAttr != "" {
			var totalCount int
			if totalCount, err = strconv.Atoi(totalCountAttr); err != nil {
				return fmt.Errorf("%s total count is somehow not a number %s", resourceName, totalCountAttr)
			}
			if totalCount != resultsCount {
				return fmt.Errorf("%s total count (%d) did not match that of results count (%d)", resourceName, totalCount, resultsCount)
			}
		}

		return nil
	}
}

func configAddNotification(projectID string, twoNotifications bool) string {
	secondNotification := ""
	if twoNotifications {
		secondNotification = `
			notification {
				type_name     = "EMAIL"
				email_address = "ops-team@example.com"
			}`
	}
	return fmt.Sprintf(`
		resource "mongodbatlas_alert_configuration" "test" {
			project_id = %[1]q
			event_type = "CPS_SNAPSHOT_BEHIND"
			enabled    = true

			notification {
				type_name     = "EMAIL"
				email_address = "test@mongodb.com"
			}

			threshold_config {
				operator  = "GREATER_THAN"
				threshold = 48
				units     = "HOURS"
			}

			%[2]s
		}
	`, projectID, secondNotification)
}
