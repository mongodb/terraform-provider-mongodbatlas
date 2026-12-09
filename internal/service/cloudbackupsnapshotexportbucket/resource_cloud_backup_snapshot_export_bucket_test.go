package cloudbackupsnapshotexportbucket_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"

	sdkterraform "github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/cloudbackupsnapshotexportbucket"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

var (
	resourceName         = "mongodbatlas_cloud_backup_snapshot_export_bucket.test"
	dataSourceName       = "data.mongodbatlas_cloud_backup_snapshot_export_bucket.test"
	dataSourcePluralName = "data.mongodbatlas_cloud_backup_snapshot_export_buckets.test"
)

func TestAccBackupSnapshotExportBucket_basicAWS(t *testing.T) {
	resource.Test(t, *basicAWSTestCase(t))
}

func TestAccBackupSnapshotExportBucket_basicAzure(t *testing.T) {
	resource.Test(t, *basicAzureTestCase(t))
}

func basicAWSTestCase(tb testing.TB) *resource.TestCase {
	tb.Helper()

	var (
		projectID    = acc.ProjectIDExecution(tb)
		bucketName   = os.Getenv("AWS_S3_BUCKET")
		policyName   = acc.RandomName()
		roleName     = acc.RandomIAMRole()
		attrMapCheck = map[string]string{
			"project_id":                 projectID,
			"bucket_name":                bucketName,
			"cloud_provider":             "AWS",
			"require_private_networking": "false",
		}
		pluralAttrMapCheck = map[string]string{
			"project_id":                           projectID,
			"results.#":                            "1",
			"results.0.bucket_name":                bucketName,
			"results.0.cloud_provider":             "AWS",
			"results.0.require_private_networking": "false",
		}
		attrsSet = []string{
			"iam_role_id",
		}
	)
	checks := []resource.TestCheckFunc{checkExists(resourceName)}
	checks = acc.AddAttrChecks(resourceName, checks, attrMapCheck)
	checks = acc.AddAttrSetChecks(resourceName, checks, attrsSet...)
	checks = acc.AddAttrChecks(dataSourceName, checks, attrMapCheck)
	checks = acc.AddAttrSetChecks(dataSourceName, checks, attrsSet...)
	checks = acc.AddAttrChecks(dataSourcePluralName, checks, pluralAttrMapCheck)
	checks = acc.AddAttrSetChecks(dataSourcePluralName, checks, []string{"results.0.iam_role_id"}...)

	return &resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(tb); acc.PreCheckS3Bucket(tb) },
		ExternalProviders:        acc.ExternalProvidersOnlyAWS(),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configAWSBasic(projectID, bucketName, policyName, roleName),
				Check:  resource.ComposeAggregateTestCheckFunc(checks...),
			},
			{
				ResourceName:      resourceName,
				ImportStateIdFunc: importStateIDFunc(resourceName),
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	}
}

func basicAzureTestCase(t *testing.T) *resource.TestCase {
	t.Helper()

	var (
		projectID          = acc.ProjectIDExecution(t)
		tenantID           = os.Getenv("AZURE_TENANT_ID")
		bucketName         = os.Getenv("AZURE_BLOB_STORAGE_CONTAINER_NAME")
		serviceURL         = os.Getenv("AZURE_SERVICE_URL")
		atlasAzureAppID    = os.Getenv("AZURE_ATLAS_APP_ID")
		servicePrincipalID = os.Getenv("AZURE_SERVICE_PRINCIPAL_ID")
		attrMapCheck       = map[string]string{
			"project_id":                 projectID,
			"bucket_name":                bucketName,
			"service_url":                serviceURL,
			"tenant_id":                  tenantID,
			"cloud_provider":             "AZURE",
			"require_private_networking": "false",
		}
		pluralAttrMapCheck = map[string]string{
			"project_id":                           projectID,
			"results.#":                            "1",
			"results.0.bucket_name":                bucketName,
			"results.0.service_url":                serviceURL,
			"results.0.cloud_provider":             "AZURE",
			"results.0.tenant_id":                  tenantID,
			"results.0.require_private_networking": "false",
		}
		attrsSet = []string{
			"role_id",
		}
	)
	checks := []resource.TestCheckFunc{checkExists(resourceName)}
	checks = acc.AddAttrChecks(resourceName, checks, attrMapCheck)
	checks = acc.AddAttrSetChecks(resourceName, checks, attrsSet...)
	checks = acc.AddAttrChecks(dataSourceName, checks, attrMapCheck)
	checks = acc.AddAttrSetChecks(dataSourceName, checks, attrsSet...)
	checks = acc.AddAttrChecks(dataSourcePluralName, checks, pluralAttrMapCheck)
	checks = acc.AddAttrSetChecks(dataSourcePluralName, checks, []string{"results.0.role_id"}...)

	return &resource.TestCase{
		PreCheck: func() {
			acc.PreCheckBasic(t)
			acc.PreCheckCloudProviderAccessAzure(t)
			acc.PreCheckAzureExportBucket(t)
		},
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configAzureBasic(projectID, atlasAzureAppID, servicePrincipalID, tenantID, bucketName, serviceURL),
				Check:  resource.ComposeAggregateTestCheckFunc(checks...),
			},
			{
				ResourceName:      resourceName,
				ImportStateIdFunc: importStateIDFunc(resourceName),
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	}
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
		_, _, err := acc.ConnV2().CloudBackupsAPI.GetExportBucket(context.Background(), ids["project_id"], ids["id"]).Execute()
		if err == nil {
			return nil
		}
		return fmt.Errorf("snapshot export bucket (%s) does not exist", ids["id"])
	}
}

func checkDestroy(state *terraform.State) error {
	for _, rs := range state.RootModule().Resources {
		if rs.Type != "mongodbatlas_cloud_backup_snapshot_export_bucket" {
			continue
		}
		ids := conversion.DecodeStateID(rs.Primary.ID)
		snapshotExportBucket, _, err := acc.ConnV2().CloudBackupsAPI.GetExportBucket(context.Background(), ids["project_id"], ids["id"]).Execute()
		if err == nil && snapshotExportBucket != nil {
			return fmt.Errorf("snapshot export bucket (%s) still exists", ids["id"])
		}
	}
	return nil
}

func importStateIDFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}
		ids := conversion.DecodeStateID(rs.Primary.ID)
		return fmt.Sprintf("%s/%s", ids["project_id"], ids["id"]), nil
	}
}

func configAWSBasic(projectID, bucketName, policyName, roleName string) string {
	return acc.ConfigAWSProviderWithTags() + fmt.Sprintf(`
    resource "aws_iam_role_policy" "test_policy" {
        name = %[3]q
        role = aws_iam_role.test_role.id

        policy = <<-EOF
        {
            "Version": "2012-10-17",
            "Statement": [
            {
                "Effect": "Allow",
                "Action": "s3:GetBucketLocation",
                "Resource": "arn:aws:s3:::%[2]s"
            },
            {
                "Effect": "Allow",
                "Action": "s3:PutObject",
                "Resource": "arn:aws:s3:::%[2]s/*"
            }]
        }
        EOF
      }

      resource "aws_iam_role" "test_role" {
        name = %[4]q

        assume_role_policy = <<EOF
      {
        "Version": "2012-10-17",
        "Statement": [
          {
            "Effect": "Allow",
            "Principal": {
              "AWS": "${mongodbatlas_cloud_provider_access_setup.setup_only.aws_config[0].atlas_aws_account_arn}"
            },
            "Action": "sts:AssumeRole",
            "Condition": {
              "StringEquals": {
                "sts:ExternalId": "${mongodbatlas_cloud_provider_access_setup.setup_only.aws_config[0].atlas_assumed_role_external_id}"
              }
            }
          }
        ]
      }
      EOF
      }

      resource "mongodbatlas_cloud_provider_access_setup" "setup_only" {
        project_id    = %[1]q
        provider_name = "AWS"
      }

      resource "mongodbatlas_cloud_provider_access_authorization" "auth_role" {
       project_id = %[1]q
       role_id    = mongodbatlas_cloud_provider_access_setup.setup_only.role_id

       aws {
         iam_assumed_role_arn = aws_iam_role.test_role.arn
       }
      }


        resource "mongodbatlas_cloud_backup_snapshot_export_bucket" "test" {
            project_id     = %[1]q
            iam_role_id    = mongodbatlas_cloud_provider_access_authorization.auth_role.role_id
            bucket_name    = %[2]q
            cloud_provider = "AWS"
        }

        data "mongodbatlas_cloud_backup_snapshot_export_bucket" "test" {
            project_id   =  mongodbatlas_cloud_backup_snapshot_export_bucket.test.project_id
            export_bucket_id = mongodbatlas_cloud_backup_snapshot_export_bucket.test.export_bucket_id
        }

        data "mongodbatlas_cloud_backup_snapshot_export_buckets" "test" {
            project_id   =  mongodbatlas_cloud_backup_snapshot_export_bucket.test.project_id
        }
    `, projectID, bucketName, policyName, roleName)
}

func configAzureBasic(projectID, atlasAzureAppID, servicePrincipalID, tenantID, bucketName, serviceURL string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_cloud_provider_access_setup" "setup_only" {
			project_id    = %[1]q
			provider_name = "AZURE"
			azure_config {
				atlas_azure_app_id = %[2]q
				service_principal_id = %[3]q
				tenant_id = %[4]q
			}
      	}

		resource "mongodbatlas_cloud_provider_access_authorization" "auth_role" {
			project_id = %[1]q
			role_id    = mongodbatlas_cloud_provider_access_setup.setup_only.role_id
			
			azure {
				atlas_azure_app_id = %[2]q
				service_principal_id = %[3]q
				tenant_id = %[4]q
			}
		}


        resource "mongodbatlas_cloud_backup_snapshot_export_bucket" "test" {
            project_id     = %[1]q
            bucket_name    = %[5]q
            cloud_provider = "AZURE"
			service_url	   = %[6]q
			role_id		   = mongodbatlas_cloud_provider_access_authorization.auth_role.role_id
        }

        data "mongodbatlas_cloud_backup_snapshot_export_bucket" "test" {
            project_id   =  mongodbatlas_cloud_backup_snapshot_export_bucket.test.project_id
            export_bucket_id = mongodbatlas_cloud_backup_snapshot_export_bucket.test.export_bucket_id
        }

        data "mongodbatlas_cloud_backup_snapshot_export_buckets" "test" {
            project_id   =  mongodbatlas_cloud_backup_snapshot_export_bucket.test.project_id
        }
	`, projectID, atlasAzureAppID, servicePrincipalID, tenantID, bucketName, serviceURL)
}

func TestBackupSnapshotExportBucket_diff(t *testing.T) {
	base := map[string]string{
		"id": "project/bucket", "project_id": "project", "bucket_name": "bucket",
		"cloud_provider": "AZURE", "tenant_id": "tenant-from-atlas", "require_private_networking": "false",
	}
	baseCfg := map[string]any{"project_id": "project", "bucket_name": "bucket", "cloud_provider": "AZURE"}
	withState := func(overrides map[string]string) *sdkterraform.InstanceState {
		attrs := map[string]string{}
		maps.Copy(attrs, base)
		maps.Copy(attrs, overrides)
		return &sdkterraform.InstanceState{ID: "project/bucket", Attributes: attrs}
	}
	withCfg := func(extra map[string]any) *sdkterraform.ResourceConfig {
		cfg := map[string]any{}
		maps.Copy(cfg, baseCfg)
		maps.Copy(cfg, extra)
		return sdkterraform.NewResourceConfigRaw(cfg)
	}
	tests := map[string]struct {
		state       *sdkterraform.InstanceState
		cfg         *sdkterraform.ResourceConfig
		wantChanged []string
		wantReplace bool
	}{
		"tenant_id change is suppressed": {
			state: withState(nil),
			cfg:   withCfg(map[string]any{"tenant_id": "other-tenant"}),
		},
		"tenant_id change is suppressed when state tenant_id is empty": {
			state: withState(map[string]string{"tenant_id": ""}),
			cfg:   withCfg(map[string]any{"tenant_id": "other-tenant"}),
		},
		"tenant_id is not suppressed on create": {
			state:       nil,
			cfg:         withCfg(map[string]any{"tenant_id": "other-tenant"}),
			wantChanged: []string{"tenant_id"},
			wantReplace: true,
		},
		"tenant_id is not suppressed when another attribute forces replacement": {
			state:       withState(nil),
			cfg:         withCfg(map[string]any{"bucket_name": "other-bucket", "tenant_id": "other-tenant"}),
			wantChanged: []string{"tenant_id"},
			wantReplace: true,
		},
		"removing require_private_networking produces a diff": {
			state:       withState(map[string]string{"require_private_networking": "true"}),
			cfg:         withCfg(nil),
			wantChanged: []string{"require_private_networking"},
		},
		"require_private_networking change produces a diff": {
			state:       withState(nil),
			cfg:         withCfg(map[string]any{"require_private_networking": true}),
			wantChanged: []string{"require_private_networking"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			diff, err := cloudbackupsnapshotexportbucket.Resource().Diff(t.Context(), tc.state, tc.cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			if diff != nil {
				for k := range diff.Attributes {
					if k == "tenant_id" || k == "require_private_networking" {
						got = append(got, k)
					}
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.wantChanged) {
				t.Fatalf("expected changed %v, got %v", tc.wantChanged, got)
			}
			if diff != nil && diff.RequiresNew() != tc.wantReplace {
				t.Fatalf("expected RequiresNew=%v, got %v", tc.wantReplace, diff.RequiresNew())
			}
		})
	}
}
