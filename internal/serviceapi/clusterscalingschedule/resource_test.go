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

func runParallel(t *testing.T, clusterInfo *acc.ClusterInfo, steps []resource.TestStep) {
	t.Helper()
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 acc.PreCheckBasicSleep(t, clusterInfo, "", ""),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps:                    steps,
	})
}

func TestAccClusterScalingSchedule_basic(t *testing.T) {
	// DiskSizeGb 40 matches the advanced cluster test precedent that avoids diskIOPS validation failure.
	clusterInfo := acc.GetClusterInfo(t, &acc.ClusterRequest{MongoDBMajorVersion: "9.0", DiskSizeGb: 40})
	var scheduleID string

	runParallel(t, &clusterInfo, []resource.TestStep{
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
				checkBasic(&clusterInfo, "WEEKLY", "M30"),
				checkExists(),
				captureScheduleID(&scheduleID),
				checkDataSources(&clusterInfo),
			),
			ConfigStateChecks: []statecheck.StateCheck{
				// The start date is known upfront and identifies this test's weekly schedule
				// regardless of the order the plural data source returns results in.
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
		importStep(),
		{
			// Planning the same configuration after apply must produce no diff for the immutable fields.
			Config:   configWeekly(&clusterInfo),
			PlanOnly: true,
		},
		{
			Config: clusterInfo.TerraformStr,
			Check: resource.ComposeAggregateTestCheckFunc(
				checkScheduleDeleted(&clusterInfo, &scheduleID),
				checkClusterExists(&clusterInfo),
			),
		},
	})
}

func TestAccClusterScalingSchedule_oneTime(t *testing.T) {
	clusterInfo := acc.GetClusterInfo(t, &acc.ClusterRequest{MongoDBMajorVersion: "9.0", DiskSizeGb: 40})

	runParallel(t, &clusterInfo, []resource.TestStep{
		{
			Config: configOneTime(&clusterInfo, false),
			Check: resource.ComposeAggregateTestCheckFunc(
				checkBasic(&clusterInfo, "ONE_TIME", "M20"),
				checkExists(),
			),
		},
		importStep(),
	})
}

// TestAccClusterScalingSchedule_autoScalingOffTierDrift pins the documented plan behavior for
// clusters with auto-scaling off (see the resource documentation): a fired schedule changes the
// cluster's tier like a manual edit, which this test simulates with a Terraform-applied tier
// change instead of waiting days for a schedule to fire. Without lifecycle ignore_changes the
// next plan reports the drift and an apply would revert it; with the recommended ignore_changes
// the plan stays empty.
func TestAccClusterScalingSchedule_autoScalingOffTierDrift(t *testing.T) {
	if acc.ExistingClusterUsed() {
		t.Skip("requires a Terraform-managed cluster fixture")
	}
	req := &acc.ClusterRequest{
		MongoDBMajorVersion: "9.0",
		DiskSizeGb:          40,
		ReplicationSpecs:    []acc.ReplicationSpecRequest{{InstanceSize: "M10"}},
	}
	clusterInfo := acc.GetClusterInfo(t, req)
	req.ReplicationSpecs[0].InstanceSize = "M20"
	m20Config, _, _, err := acc.ClusterResourceHcl(req)
	if err != nil {
		t.Fatalf("failed to render the M20 cluster config: %v", err)
	}

	runParallel(t, &clusterInfo, []resource.TestStep{
		{
			Config: clusterInfo.TerraformStr,
			Check: resource.ComposeAggregateTestCheckFunc(
				checkClusterExists(&clusterInfo),
			),
		},
		{
			// Simulates a fired schedule: the tier in Atlas is now M20 while the configuration still says M10.
			Config: m20Config,
		},
		{
			// The recommended guidance: ignoring the tier and storage spec changes keeps the plan empty.
			Config:   withIgnoreSpecChanges(clusterInfo.TerraformStr),
			PlanOnly: true,
		},
		{
			// Without the guidance, the plan reports the drift and an apply would revert the tier change.
			Config:             clusterInfo.TerraformStr,
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
		},
	})
}

// withIgnoreSpecChanges appends the lifecycle block the documentation recommends (instance size,
// disk IOPS, and disk size) so the out-of-band tier change does not show as drift. The fixture
// renders a single resource block, so the last closing brace is the resource's.
func withIgnoreSpecChanges(config string) string {
	const lifecycle = "\n  lifecycle {\n    ignore_changes = [\n      replication_specs[0].region_configs[0].electable_specs.instance_size,\n      replication_specs[0].region_configs[0].electable_specs.disk_iops,\n      replication_specs[0].region_configs[0].electable_specs.disk_size_gb,\n    ]\n  }"
	idx := strings.LastIndex(config, "\n}")
	if idx < 0 {
		panic("no resource closing brace found in the cluster fixture")
	}
	return config[:idx] + lifecycle + config[idx:]
}

// configSchedule renders the resource config for the given schedule body and target instance size.
func configSchedule(info *acc.ClusterInfo, scheduleHCL, instanceSize string) string {
	return fmt.Sprintf(`
		%s

		resource "mongodbatlas_cluster_scaling_schedule" "test" {
			project_id   = %q
			cluster_name = %s
			schedule = %s
			targets = [{
				electable_specs = {
					instance_size = %q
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
		weeklyAttrsHCL = `
			days_of_week = ["MONDAY"]
			local_time   = "20:00"
			time_zone_id = "America/New_York"`
	}
	return fmt.Sprintf(`{
			type           = "ONE_TIME"
			scheduled_time = %q%s
		}`, scheduleOneTimeValue, weeklyAttrsHCL)
}

func configWeekly(info *acc.ClusterInfo) string {
	return configSchedule(info, weeklyScheduleHCL(), "M30")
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

func checkBasic(info *acc.ClusterInfo, scheduleType, instanceSize string) resource.TestCheckFunc {
	checks := acc.AddAttrChecks(resourceName, nil, map[string]string{
		"project_id":    info.ProjectID,
		"cluster_name":  info.Name,
		"status":        "ACTIVE",
		"schedule.type": scheduleType,
		"targets.0.electable_specs.instance_size": instanceSize,
		// A healthy schedule has no status reason; the stale-state hook has its own unit test.
		"status_reason.%": "0",
	})
	checks = acc.AddAttrSetChecks(resourceName, checks, "schedule_id", "created_at", "next_scheduled_time")
	return resource.ComposeAggregateTestCheckFunc(checks...)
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

// checkExists uses the typed preview SDK (dev-latest), whose scalingSchedules methods send the
// same `2026-12-09` version header as the resource; move to acc.ConnV2() when the endpoint
// ships in a tagged versioned SDK release.
func checkExists() resource.TestCheckFunc {
	return func(s *terraform.State) error {
		projectID, clusterName, scheduleID, err := scheduleIdentifiers(s, resourceName)
		if err != nil {
			return err
		}
		if _, _, err := acc.ConnPreview().ClustersAPI.GetScalingSchedule(context.Background(), projectID, clusterName, scheduleID).Execute(); err != nil {
			return fmt.Errorf("scaling schedule (%s/%s/%s) does not exist: %w", projectID, clusterName, scheduleID, err)
		}
		return nil
	}
}

func captureScheduleID(scheduleID *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		_, _, id, err := scheduleIdentifiers(s, resourceName)
		if err != nil {
			return err
		}
		*scheduleID = id
		return nil
	}
}

// checkScheduleDeleted verifies the schedule is gone from Atlas while the cluster still exists,
// proving the resource DELETE call ran rather than a cascade from a cluster deletion.
func checkScheduleDeleted(info *acc.ClusterInfo, scheduleID *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if scheduleID == nil || *scheduleID == "" {
			return fmt.Errorf("no schedule ID captured")
		}
		return expectScheduleGone(info.ProjectID, info.Name, *scheduleID)
	}
}

func checkClusterExists(info *acc.ClusterInfo) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if _, _, err := acc.ConnPreview().ClustersAPI.GetCluster(context.Background(), info.ProjectID, info.Name).Execute(); err != nil {
			return fmt.Errorf("cluster (%s/%s) does not exist: %w", info.ProjectID, info.Name, err)
		}
		return nil
	}
}

func checkDestroy(s *terraform.State) error {
	for name := range s.RootModule().Resources {
		if !strings.HasPrefix(name, "mongodbatlas_cluster_scaling_schedule.") {
			continue
		}
		projectID, clusterName, scheduleID, err := scheduleIdentifiers(s, name)
		if err != nil {
			return err
		}
		if err := expectScheduleGone(projectID, clusterName, scheduleID); err != nil {
			return err
		}
	}
	return nil
}

// scheduleIdentifiers reads the test resource's project, cluster, and schedule identifiers from the state.
func scheduleIdentifiers(s *terraform.State, name string) (projectID, clusterName, scheduleID string, err error) {
	rs, ok := s.RootModule().Resources[name]
	if !ok {
		return "", "", "", fmt.Errorf("not found: %s", name)
	}
	projectID = rs.Primary.Attributes["project_id"]
	clusterName = rs.Primary.Attributes["cluster_name"]
	scheduleID = rs.Primary.Attributes["schedule_id"]
	if projectID == "" || clusterName == "" || scheduleID == "" {
		return "", "", "", fmt.Errorf("schedule identifiers not found for: %s", name)
	}
	return projectID, clusterName, scheduleID, nil
}

// expectScheduleGone fetches the schedule and expects Atlas to answer not found.
func expectScheduleGone(projectID, clusterName, scheduleID string) error {
	_, resp, err := acc.ConnPreview().ClustersAPI.GetScalingSchedule(context.Background(), projectID, clusterName, scheduleID).Execute()
	if err == nil {
		return fmt.Errorf("scaling schedule (%s/%s/%s) still exists", projectID, clusterName, scheduleID)
	}
	if !validate.StatusNotFound(resp) {
		return fmt.Errorf("expected not found for scaling schedule (%s/%s/%s): %w", projectID, clusterName, scheduleID, err)
	}
	return nil
}

func importStep() resource.TestStep {
	return resource.TestStep{
		ResourceName:                         resourceName,
		ImportStateIdFunc:                    importStateID,
		ImportState:                          true,
		ImportStateVerify:                    true,
		ImportStateVerifyIdentifierAttribute: "schedule_id",
	}
}

func importStateID(s *terraform.State) (string, error) {
	projectID, clusterName, scheduleID, err := scheduleIdentifiers(s, resourceName)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s/%s", projectID, clusterName, scheduleID), nil
}
