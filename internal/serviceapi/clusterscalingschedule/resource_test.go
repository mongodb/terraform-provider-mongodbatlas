package clusterscalingschedule_test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/validate"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

const resourceName = "mongodbatlas_cluster_scaling_schedule.test"

// futureScheduleDates and futureScheduledTime memoize their values so repeated config builds
// within a test run produce identical configuration: the empty-plan step after import compares
// exact values, so a computed date that crossed midnight UTC between builds would diff.
var (
	scheduleValuesOnce   sync.Once
	scheduleStartDate    string
	scheduleEndDate      string
	scheduleOneTimeValue string
)

func futureScheduleDates() (startDate, endDate string) {
	computeScheduleValues()
	return scheduleStartDate, scheduleEndDate
}

func futureScheduledTime() string {
	computeScheduleValues()
	return scheduleOneTimeValue
}

func computeScheduleValues() {
	scheduleValuesOnce.Do(func() {
		now := time.Now().In(time.UTC)
		scheduleStartDate = now.AddDate(0, 0, 1).Format("2006-01-02")
		scheduleEndDate = now.AddDate(0, 0, 8).Format("2006-01-02")
		scheduleOneTimeValue = now.Add(48 * time.Hour).Format("2006-01-02T15:04:05Z")
	})
}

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
				// Schema-level discriminator validation: WEEKLY-only attributes are rejected for ONE_TIME.
				Config:      configOneTime(&clusterInfo, true),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`is not allowed when type is "ONE_TIME"`),
			},
			{
				// Schema-level discriminator validation: WEEKLY requires its own attributes.
				Config:      configWeeklyMissingRequired(&clusterInfo),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must be set when type is "WEEKLY"`),
			},
			{
				// Offline validation rejects an unknown schedule type at plan time.
				Config:      configWeeklyInvalidType(&clusterInfo),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`schedule\.type value must be one of`),
			},
			{
				// Offline validation rejects an empty targets collection at plan time.
				Config:      configWeeklyEmptyTargets(&clusterInfo),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Attribute targets list must contain at least 1 elements`),
			},
			{
				Config: configWeekly(&clusterInfo),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkBasic(clusterInfo.ProjectID, clusterInfo.Name, "WEEKLY", "M30"),
					checkExists(resourceName),
					captureScheduleID(resourceName, &scheduleID),
				),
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
				// Deleting the schedule while keeping the cluster proves the DELETE endpoint call:
				// teardown cluster deletion would otherwise cascade the schedules and mask a no-op delete.
				Config: clusterInfo.TerraformStr,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkScheduleDeleted(clusterInfo.ProjectID, clusterInfo.Name, &scheduleID),
					checkClusterExists(clusterInfo.ProjectID, clusterInfo.Name),
				),
			},
		},
	})
}

// TestAccClusterScalingSchedule_provisionedIOPS covers a schedule whose target carries
// provisioned IOPS through `cloud_provider_options`. It is skipped until the API accepts the
// configuration: cloud-dev's schedule validation service rejects it with a 400
// SCALING_SCHEDULE_FAILED_VALIDATION wrapping CLUSTER_ASYMMETRIC_HARDWARE ("unexpected
// configuration mismatch between the cluster's nodes"), although the same target configuration
// is valid for the cluster API itself (M30 with 40 GB and 2000 IOPS, per the advanced cluster
// test precedent). E2E validation with the API team is tracked under the scheduled-scaling epic.
func TestAccClusterScalingSchedule_provisionedIOPS(t *testing.T) {
	t.Skip("Blocked in cloud-dev: a PROVISIONED IOPS target is rejected with CLUSTER_ASYMMETRIC_HARDWARE (SCALING_SCHEDULE_FAILED_VALIDATION); E2E validation tracked under CLOUDP-407320")

	clusterInfo := acc.GetClusterInfo(t, &acc.ClusterRequest{MongoDBMajorVersion: "9.0", DiskSizeGb: 40})

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 acc.PreCheckBasicSleep(t, &clusterInfo, "", ""),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configOneTimeProvisionedIOPS(&clusterInfo),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkBasic(clusterInfo.ProjectID, clusterInfo.Name, "ONE_TIME", "M30"),
					checkProviderOptions(),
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

// configWeekly builds a WEEKLY schedule config targeting M30, with the optional
// `start_date`/`end_date` client-owned fields.
func configWeekly(info *acc.ClusterInfo) string {
	daysHCL := `["FRIDAY", "SATURDAY"]`
	timeZoneID := "America/New_York"
	startDate, endDate := futureScheduleDates()
	datesHCL := fmt.Sprintf("\n\t\t\tstart_date = %q\n\t\t\tend_date   = %q", startDate, endDate)
	targetsHCL := `
	targets = [{
		electable_specs = {
			instance_size = "M30"
		}
	}]`
	return fmt.Sprintf(`
		%[1]s

		resource "mongodbatlas_cluster_scaling_schedule" "test" {
			project_id   = %[2]q
			cluster_name = %[3]s
			schedule = {
				type         = "WEEKLY"
				days_of_week = %[4]s
				local_time   = "20:00"
				time_zone_id = %[5]q%[6]s
			}
%[7]s
		}
	`, info.TerraformStr, info.ProjectID, info.TerraformNameRef, daysHCL, timeZoneID, datesHCL, targetsHCL)
}

// configWeeklyMissingRequired builds a WEEKLY schedule config that omits the required
// `local_time` and `time_zone_id` attributes so discriminator validation rejects it.
func configWeeklyMissingRequired(info *acc.ClusterInfo) string {
	return fmt.Sprintf(`
		%[1]s

		resource "mongodbatlas_cluster_scaling_schedule" "test" {
			project_id   = %[2]q
			cluster_name = %[3]s
			schedule = {
				type         = "WEEKLY"
				days_of_week = ["FRIDAY"]
			}
			targets = [{
				electable_specs = {
					instance_size = "M20"
				}
			}]
		}
	`, info.TerraformStr, info.ProjectID, info.TerraformNameRef)
}

// configWeeklyInvalidType builds a WEEKLY-like schedule config whose `type` is not a valid
// schedule type so the enum validation rejects it at plan time.
func configWeeklyInvalidType(info *acc.ClusterInfo) string {
	return fmt.Sprintf(`
		%[1]s

		resource "mongodbatlas_cluster_scaling_schedule" "test" {
			project_id   = %[2]q
			cluster_name = %[3]s
			schedule = {
				type         = "DAILY"
				days_of_week = ["FRIDAY"]
				local_time   = "20:00"
				time_zone_id = "America/New_York"
			}
			targets = [{
				electable_specs = {
					instance_size = "M20"
				}
			}]
		}
	`, info.TerraformStr, info.ProjectID, info.TerraformNameRef)
}

// configWeeklyEmptyTargets builds a schedule config whose `targets` collection is empty so the
// collection-size validation rejects it at plan time.
func configWeeklyEmptyTargets(info *acc.ClusterInfo) string {
	return fmt.Sprintf(`
		%[1]s

		resource "mongodbatlas_cluster_scaling_schedule" "test" {
			project_id   = %[2]q
			cluster_name = %[3]s
			schedule = {
				type         = "WEEKLY"
				days_of_week = ["FRIDAY"]
				local_time   = "20:00"
				time_zone_id = "America/New_York"
			}
			targets = []
		}
	`, info.TerraformStr, info.ProjectID, info.TerraformNameRef)
}

// configOneTimeProvisionedIOPS builds a ONE_TIME schedule config whose target carries
// provisioned IOPS through `cloud_provider_options` (PROVISIONED IOPS on AWS requires
// Gen1 M30 or higher, and is bounded by the cluster's disk size).
func configOneTimeProvisionedIOPS(info *acc.ClusterInfo) string {
	scheduledTime := futureScheduledTime()
	return fmt.Sprintf(`
		%[1]s

		resource "mongodbatlas_cluster_scaling_schedule" "test" {
			project_id   = %[2]q
			cluster_name = %[3]s
			schedule = {
				type           = "ONE_TIME"
				scheduled_time = %[4]q
			}
			targets = [{
				electable_specs = {
					instance_size = "M30"
				}
				cloud_provider_options = [{
					provider_name   = "AWS"
					disk_iops       = 2000
					ebs_volume_type = "PROVISIONED"
				}]
			}]
		}
	`, info.TerraformStr, info.ProjectID, info.TerraformNameRef, scheduledTime)
}

// configOneTime builds a ONE_TIME schedule config scaling to M20. With `weeklyAttrs`,
// WEEKLY-only attributes are added so discriminator validation rejects the configuration.
func configOneTime(info *acc.ClusterInfo, weeklyAttrs bool) string {
	scheduledTime := futureScheduledTime()
	weeklyAttrsHCL := ""
	if weeklyAttrs {
		weeklyAttrsHCL = "\n\t\t\tdays_of_week = [\"MONDAY\"]\n\t\t\tlocal_time   = \"20:00\"\n\t\t\ttime_zone_id = \"America/New_York\""
	}
	targetsHCL := `
	targets = [{
		electable_specs = {
			instance_size = "M20"
		}
	}]`
	return fmt.Sprintf(`
		%[1]s

		resource "mongodbatlas_cluster_scaling_schedule" "test" {
			project_id   = %[2]q
			cluster_name = %[3]s
			schedule = {
				type           = "ONE_TIME"
				scheduled_time = %[4]q%[5]s
			}
%[6]s
		}
	`, info.TerraformStr, info.ProjectID, info.TerraformNameRef, scheduledTime, weeklyAttrsHCL, targetsHCL)
}

func checkBasic(projectID, clusterName, scheduleType, instanceSize string) resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
		resource.TestCheckResourceAttr(resourceName, "cluster_name", clusterName),
		resource.TestCheckResourceAttr(resourceName, "status", "ACTIVE"),
		resource.TestCheckResourceAttrSet(resourceName, "schedule_id"),
		resource.TestCheckResourceAttrSet(resourceName, "created_at"),
		resource.TestCheckResourceAttrSet(resourceName, "next_scheduled_time"),
		resource.TestCheckResourceAttr(resourceName, "schedule.type", scheduleType),
		resource.TestCheckResourceAttr(resourceName, "targets.0.electable_specs.instance_size", instanceSize),
		// A healthy schedule has no status reason; this also guards the stale-state hook.
		resource.TestCheckResourceAttr(resourceName, "status_reason.%", "0"),
	}
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func checkProviderOptions() resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(resourceName, "targets.0.cloud_provider_options.0.provider_name", "AWS"),
		resource.TestCheckResourceAttr(resourceName, "targets.0.cloud_provider_options.0.disk_iops", "2000"),
		resource.TestCheckResourceAttr(resourceName, "targets.0.cloud_provider_options.0.ebs_volume_type", "PROVISIONED"),
	)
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
