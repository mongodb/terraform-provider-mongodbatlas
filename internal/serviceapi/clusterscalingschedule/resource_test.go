package clusterscalingschedule_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

const (
	resourceName     = "mongodbatlas_cluster_scaling_schedule.test"
	apiVersionHeader = "application/vnd.atlas.2026-12-09+json"
)

func TestAccClusterScalingSchedule_basic(t *testing.T) {
	clusterInfo := acc.GetClusterInfo(t, &acc.ClusterRequest{MongoDBMajorVersion: "9.0"})

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 acc.PreCheckBasicSleep(t, &clusterInfo, "", ""),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				// Schema-level discriminator validation: WEEKLY-only attributes are rejected for ONE_TIME.
				Config:      configOneTime(&clusterInfo, true, true),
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
				Config: configWeekly(&clusterInfo, true, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkBasic(clusterInfo.ProjectID, clusterInfo.Name),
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
	clusterInfo := acc.GetClusterInfo(t, &acc.ClusterRequest{MongoDBMajorVersion: "9.0"})

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 acc.PreCheckBasicSleep(t, &clusterInfo, "", ""),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configOneTime(&clusterInfo, false, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkBasic(clusterInfo.ProjectID, clusterInfo.Name),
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

// configWeekly builds a WEEKLY schedule config. With `withTargets`, the targets block includes
// provisioned IOPS through `cloud_provider_options`; `withDates` adds the optional
// `start_date`/`end_date` client-owned fields.
func configWeekly(info *acc.ClusterInfo, withTargets, withDates bool) string {
	daysHCL := `["FRIDAY", "SATURDAY"]`
	timeZoneID := "America/New_York"
	datesHCL := ""
	if withDates {
		startDate := time.Now().In(time.UTC).AddDate(0, 0, 1).Format("2006-01-02")
		endDate := time.Now().In(time.UTC).AddDate(0, 0, 8).Format("2006-01-02")
		datesHCL = fmt.Sprintf("\n\t\t\tstart_date = %q\n\t\t\tend_date   = %q", startDate, endDate)
	}
	targetsHCL := ""
	if withTargets {
		targetsHCL = `
	targets = [{
		electable_specs = {
			instance_size = "M20"
		}
		cloud_provider_options = [{
			provider_name   = "AWS"
			disk_iops       = 3000
			ebs_volume_type = "PROVISIONED"
		}]
	}]`
	}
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

// configOneTime builds a ONE_TIME schedule config. With `weeklyAttrs`, WEEKLY-only attributes
// are added so discriminator validation rejects the configuration. With `withTargets`, the
// targets block scales to a larger instance size.
func configOneTime(info *acc.ClusterInfo, weeklyAttrs, withTargets bool) string {
	scheduledTime := time.Now().In(time.UTC).Add(48 * time.Hour).Format("2006-01-02T15:04:05Z")
	weeklyAttrsHCL := ""
	if weeklyAttrs {
		weeklyAttrsHCL = "\n\t\t\tdays_of_week = [\"MONDAY\"]\n\t\t\tlocal_time   = \"20:00\"\n\t\t\ttime_zone_id = \"America/New_York\""
	}
	targetsHCL := ""
	if withTargets {
		targetsHCL = `
	targets = [{
		electable_specs = {
			instance_size = "M20"
		}
	}]`
	}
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

func checkBasic(projectID, clusterName string) resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
		resource.TestCheckResourceAttr(resourceName, "cluster_name", clusterName),
		resource.TestCheckResourceAttrSet(resourceName, "schedule_id"),
		resource.TestCheckResourceAttrSet(resourceName, "created_at"),
		resource.TestCheckResourceAttrSet(resourceName, "status"),
	}
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func scalingScheduleRequest(projectID, clusterName, scheduleID, method string) config.APICallParams {
	return config.APICallParams{
		VersionHeader: apiVersionHeader,
		RelativePath:  "/api/atlas/v2/groups/{projectId}/clusters/{clusterName}/scalingSchedules/{scheduleId}",
		PathParams: map[string]string{
			"projectId":   projectID,
			"clusterName": clusterName,
			"scheduleId":  scheduleID,
		},
		Method: method,
	}
}

// getSchedule fetches the scaling schedule with the untyped client because the Go SDK does not
// expose the scalingSchedules endpoints yet; the version header matches the resource's API version.
// The response body is only decoded for successful (2xx) responses.
func getSchedule(ctx context.Context, projectID, clusterName, scheduleID string) (map[string]any, *http.Response, error) {
	resp, err := acc.MongoDBClient.UntypedAPICall(ctx, scalingScheduleRequest(projectID, clusterName, scheduleID, http.MethodGet), nil)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		return nil, resp, err
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp, fmt.Errorf("GET scaling schedule %s/%s/%s returned status %d: %s", projectID, clusterName, scheduleID, resp.StatusCode, body)
	}
	var schedule map[string]any
	if err := json.Unmarshal(body, &schedule); err != nil {
		return nil, resp, err
	}
	return schedule, resp, nil
}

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
		if _, _, err := getSchedule(context.Background(), projectID, clusterName, scheduleID); err != nil {
			return fmt.Errorf("scaling schedule (%s/%s/%s) does not exist: %w", projectID, clusterName, scheduleID, err)
		}
		return nil
	}
}

func checkDestroy(s *terraform.State) error {
	ctx := context.Background()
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
		_, resp, err := getSchedule(ctx, projectID, clusterName, scheduleID)
		if err == nil {
			return fmt.Errorf("scaling schedule (%s/%s/%s) still exists", projectID, clusterName, scheduleID)
		}
		if resp == nil || resp.StatusCode != http.StatusNotFound {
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
