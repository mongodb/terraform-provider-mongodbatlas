package clusterscalingschedule_test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/validate"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

const (
	resourceName         = "mongodbatlas_cluster_scaling_schedule.test"
	dataSourceName       = "data.mongodbatlas_cluster_scaling_schedule.test"
	pluralDataSourceName = "data.mongodbatlas_cluster_scaling_schedules.test"
)

// Schedule values are computed once per test-binary run so every step's config carries
// identical dates; a schedule fires within 48h and the dates must stay in the future.
var (
	scheduleStartDate    = time.Now().In(time.UTC).AddDate(0, 0, 1).Format("2006-01-02")
	scheduleEndDate      = time.Now().In(time.UTC).AddDate(0, 0, 8).Format("2006-01-02")
	scheduleOneTimeValue = time.Now().In(time.UTC).Add(48 * time.Hour).Format("2006-01-02T15:04:05Z")
)

func TestAccClusterScalingSchedule_basic(t *testing.T) {
	// DiskSizeGb 40 with PROVISIONED IOPS 2000 matches the advanced cluster test precedent that
	// avoids diskIOPS validation failure (PROVISIONED IOPS is bounded by the volume size).
	clusterInfo := acc.GetClusterInfo(t, &acc.ClusterRequest{MongoDBMajorVersion: "9.0", DiskSizeGb: 40})
	var scheduleID string

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 acc.PreCheckBasicSleep(t, &clusterInfo, "", ""),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config:      configOneTime(&clusterInfo, true),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`is not allowed when type is "ONE_TIME"`),
			},
			{
				Config:      configWeeklyMissingRequired(&clusterInfo),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must be set when type is "WEEKLY"`),
			},
			{
				Config: configWeekly(&clusterInfo) + configDataSources(&clusterInfo),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkBasic(clusterInfo.ProjectID, clusterInfo.Name, "WEEKLY", "M30"),
					checkExists(resourceName),
					captureScheduleID(resourceName, &scheduleID),
					checkDataSources(&clusterInfo),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					// Each test run gets its own randomly named cluster, so the plural data source
					// must list this test's weekly schedule; the start date is known upfront and
					// identifies it regardless of result order.
					acc.PluralResultCheck(
						pluralDataSourceName,
						"schedule.start_date",
						knownvalue.StringExact(scheduleStartDate),
						map[string]knownvalue.Check{
							"schedule.type": knownvalue.StringExact("WEEKLY"),
							"status":        knownvalue.StringExact("ACTIVE"),
						},
					),
				},
			},
			{
				ResourceName:                         resourceName,
				ImportStateIdFunc:                    importStateIDFunc(resourceName),
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "schedule_id",
			},
			{
				// After import, planning the same configuration must produce no diff for the immutable fields.
				Config:   configWeekly(&clusterInfo),
				PlanOnly: true,
			},
			{
				Config: clusterInfo.TerraformStr,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkScheduleDeleted(clusterInfo.ProjectID, clusterInfo.Name, &scheduleID),
					checkClusterExists(clusterInfo.ProjectID, clusterInfo.Name),
				),
			},
		},
	})
}

func TestAccClusterScalingSchedule_oneTime(t *testing.T) {
	clusterInfo := acc.GetClusterInfo(t, &acc.ClusterRequest{MongoDBMajorVersion: "9.0", DiskSizeGb: 40})

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 acc.PreCheckBasicSleep(t, &clusterInfo, "", ""),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configOneTime(&clusterInfo, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkBasic(clusterInfo.ProjectID, clusterInfo.Name, "ONE_TIME", "M20"),
					checkExists(resourceName),
				),
			},
			{
				ResourceName:                         resourceName,
				ImportStateIdFunc:                    importStateIDFunc(resourceName),
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "schedule_id",
			},
		},
	})
}

// configSchedule renders the resource config for the given schedule body and target instance size.
func configSchedule(info *acc.ClusterInfo, scheduleHCL, instanceSize string) string {
	return fmt.Sprintf(`
		%[1]s

		resource "mongodbatlas_cluster_scaling_schedule" "test" {
			project_id   = %[2]q
			cluster_name = %[3]s
			schedule = %[4]s
			targets = [{
				electable_specs = {
					instance_size = %[5]q
				}
			}]
		}
	`, info.TerraformStr, info.ProjectID, info.TerraformNameRef, scheduleHCL, instanceSize)
}

func weeklyScheduleHCL() string {
	return fmt.Sprintf(`{
			type         = "WEEKLY"
			days_of_week = ["FRIDAY", "SATURDAY"]
			local_time   = "20:00"
			time_zone_id = "America/New_York"
			start_date   = %q
			end_date     = %q
		}`, scheduleStartDate, scheduleEndDate)
}

// oneTimeScheduleHCL builds a ONE_TIME schedule body. With `weeklyAttrs`, WEEKLY-only
// attributes are added so discriminator validation rejects the configuration.
func oneTimeScheduleHCL(weeklyAttrs bool) string {
	weeklyAttrsHCL := ""
	if weeklyAttrs {
		weeklyAttrsHCL = "\n\t\t\tdays_of_week = [\"MONDAY\"]\n\t\t\tlocal_time   = \"20:00\"\n\t\t\ttime_zone_id = \"America/New_York\""
	}
	return fmt.Sprintf(`{
			type           = "ONE_TIME"
			scheduled_time = %q%[2]s
		}`, scheduleOneTimeValue, weeklyAttrsHCL)
}

func configWeekly(info *acc.ClusterInfo) string {
	return configSchedule(info, weeklyScheduleHCL(), "M30")
}

// configDataSources reads back the schedule with the singular data source and all schedules of
// the cluster with the plural one, both in the same step the schedule exists. The plural data
// source needs depends_on: its arguments are all known at plan time, so Terraform would otherwise
// read it before the cluster and schedule exist.
func configDataSources(info *acc.ClusterInfo) string {
	return fmt.Sprintf(`
		data "mongodbatlas_cluster_scaling_schedule" "test" {
			project_id   = mongodbatlas_cluster_scaling_schedule.test.project_id
			cluster_name = %[1]s
			schedule_id  = mongodbatlas_cluster_scaling_schedule.test.schedule_id
		}

		data "mongodbatlas_cluster_scaling_schedules" "test" {
			project_id   = mongodbatlas_cluster_scaling_schedule.test.project_id
			cluster_name = %[1]s

			depends_on = [mongodbatlas_cluster_scaling_schedule.test]
		}
	`, info.TerraformNameRef)
}

// checkDataSources verifies the singular data source returns the created schedule; the plural one
// is verified through the step's ConfigStateChecks plural result check.
func checkDataSources(info *acc.ClusterInfo) resource.TestCheckFunc {
	singularChecks := acc.AddAttrChecks(dataSourceName, nil, map[string]string{
		"project_id":    info.ProjectID,
		"cluster_name":  info.Name,
		"status":        "ACTIVE",
		"schedule.type": "WEEKLY",
	})
	singularChecks = append(singularChecks,
		resource.TestCheckResourceAttrPair(dataSourceName, "schedule_id", resourceName, "schedule_id"),
	)
	return resource.ComposeAggregateTestCheckFunc(singularChecks...)
}

// configWeeklyMissingRequired builds a WEEKLY schedule config that omits the required
// `local_time` and `time_zone_id` attributes so discriminator validation rejects it.
func configWeeklyMissingRequired(info *acc.ClusterInfo) string {
	return configSchedule(info, `{
			type         = "WEEKLY"
			days_of_week = ["FRIDAY"]
		}`, "M20")
}

// configOneTime builds a ONE_TIME schedule config scaling to M20. With `weeklyAttrs`,
// WEEKLY-only attributes are added so discriminator validation rejects the configuration.
func configOneTime(info *acc.ClusterInfo, weeklyAttrs bool) string {
	return configSchedule(info, oneTimeScheduleHCL(weeklyAttrs), "M20")
}

func checkBasic(projectID, clusterName, scheduleType, instanceSize string) resource.TestCheckFunc {
	checks := acc.AddAttrChecks(resourceName, nil, map[string]string{
		"project_id":    projectID,
		"cluster_name":  clusterName,
		"status":        "ACTIVE",
		"schedule.type": scheduleType,
		"targets.0.electable_specs.instance_size": instanceSize,
		// A healthy schedule has no status reason; this also guards the stale-state hook.
		"status_reason.%": "0",
	})
	checks = acc.AddAttrSetChecks(resourceName, checks, "schedule_id", "created_at", "next_scheduled_time")
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

// checkExists uses the typed preview SDK (dev-latest), whose scalingSchedules methods send the
// same `2026-12-09` version header as the resource; move to acc.ConnV2() when the endpoint
// ships in a tagged versioned SDK release.
func checkExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}
		projectID := rs.Primary.Attributes["project_id"]
		clusterName := rs.Primary.Attributes["cluster_name"]
		scheduleID := rs.Primary.Attributes["schedule_id"]
		if projectID == "" || clusterName == "" || scheduleID == "" {
			return fmt.Errorf("checkExists, attributes not found for: %s", name)
		}
		if _, _, err := acc.ConnPreview().ClustersAPI.GetScalingSchedule(context.Background(), projectID, clusterName, scheduleID).Execute(); err != nil {
			return fmt.Errorf("scaling schedule (%s/%s/%s) does not exist: %w", projectID, clusterName, scheduleID, err)
		}
		return nil
	}
}

func captureScheduleID(name string, scheduleID *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}
		if id := rs.Primary.Attributes["schedule_id"]; id != "" {
			*scheduleID = id
		}
		return nil
	}
}

// checkScheduleDeleted verifies the schedule is gone from Atlas while the cluster still exists,
// proving the resource DELETE call ran rather than a cascade from a cluster deletion.
func checkScheduleDeleted(projectID, clusterName string, scheduleID *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if scheduleID == nil || *scheduleID == "" {
			return fmt.Errorf("checkScheduleDeleted, no schedule ID captured")
		}
		_, resp, err := acc.ConnPreview().ClustersAPI.GetScalingSchedule(context.Background(), projectID, clusterName, *scheduleID).Execute()
		if err == nil {
			return fmt.Errorf("scaling schedule (%s/%s/%s) still exists", projectID, clusterName, *scheduleID)
		}
		if !validate.StatusNotFound(resp) {
			return fmt.Errorf("checkScheduleDeleted, expected not found for scaling schedule (%s/%s/%s): %w", projectID, clusterName, *scheduleID, err)
		}
		return nil
	}
}

func checkClusterExists(projectID, clusterName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if _, _, err := acc.ConnPreview().ClustersAPI.GetCluster(context.Background(), projectID, clusterName).Execute(); err != nil {
			return fmt.Errorf("cluster (%s/%s) does not exist: %w", projectID, clusterName, err)
		}
		return nil
	}
}

func checkDestroy(s *terraform.State) error {
	for name, rs := range s.RootModule().Resources {
		if !strings.HasPrefix(name, "mongodbatlas_cluster_scaling_schedule.") {
			continue
		}
		projectID := rs.Primary.Attributes["project_id"]
		clusterName := rs.Primary.Attributes["cluster_name"]
		scheduleID := rs.Primary.Attributes["schedule_id"]
		if projectID == "" || clusterName == "" || scheduleID == "" {
			return fmt.Errorf("checkDestroy, attributes not found for: %s", name)
		}
		_, resp, err := acc.ConnPreview().ClustersAPI.GetScalingSchedule(context.Background(), projectID, clusterName, scheduleID).Execute()
		if err == nil {
			return fmt.Errorf("scaling schedule (%s/%s/%s) still exists", projectID, clusterName, scheduleID)
		}
		if !validate.StatusNotFound(resp) {
			return fmt.Errorf("checkDestroy, could not confirm deletion of scaling schedule (%s/%s/%s): %w", projectID, clusterName, scheduleID, err)
		}
	}
	return nil
}

func importStateIDFunc(name string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return "", fmt.Errorf("not found: %s", name)
		}
		projectID := rs.Primary.Attributes["project_id"]
		clusterName := rs.Primary.Attributes["cluster_name"]
		scheduleID := rs.Primary.Attributes["schedule_id"]
		if projectID == "" || clusterName == "" || scheduleID == "" {
			return "", fmt.Errorf("import, attributes not found for: %s", name)
		}
		return fmt.Sprintf("%s/%s/%s", projectID, clusterName, scheduleID), nil
	}
}
