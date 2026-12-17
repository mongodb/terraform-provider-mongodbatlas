package federateddatabaseinstance_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

const (
	resourceName         = "mongodbatlas_federated_database_instance.test"
	dataSourceName       = "data.mongodbatlas_federated_database_instance.test"
	pluralDataSourceName = "data.mongodbatlas_federated_database_instances.test"
)

func TestAccFederatedDatabaseInstance_basic(t *testing.T) {
	var (
		orgID       = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName = acc.RandomProjectName()
		name        = acc.RandomName()
	)

	valueChecks := map[string]string{
		"name":                                                      name,
		"data_process_region.0.cloud_provider":                      "AWS",
		"data_process_region.0.region":                              "OREGON_USA",
		"storage_stores.0.read_preference.0.tag_sets.#":             "2",
		"storage_stores.0.read_preference.0.tag_sets.0.tags.#":      "2",
		"storage_databases.0.collections.0.data_sources.0.database": "sample_airbnb",
		"private_endpoint_hostnames.#":                              "0",
	}
	setChecks := []string{"project_id", "storage_stores.0.read_preference.0.tag_sets.#"}
	firstStepChecks := acc.AddAttrChecks(resourceName, nil, valueChecks)
	firstStepChecks = acc.AddAttrSetChecks(resourceName, firstStepChecks, setChecks...)
	firstStepChecks = acc.AddAttrChecks(dataSourceName, firstStepChecks, valueChecks)
	firstStepChecks = acc.AddAttrSetChecks(dataSourceName, firstStepChecks, setChecks...)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyFederatedDatabaseInstance,
		Steps: []resource.TestStep{
			{
				Config: configFirstSteps(name, projectName, orgID),
				Check:  resource.ComposeAggregateTestCheckFunc(firstStepChecks...),
			},
			{
				Config: configFirstStepsUpdate(name, projectName, orgID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "project_id"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttrSet(resourceName, "storage_stores.0.read_preference.0.tag_sets.#"),
					resource.TestCheckResourceAttr(resourceName, "storage_stores.0.read_preference.0.tag_sets.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "storage_stores.0.read_preference.0.tag_sets.0.tags.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "storage_databases.0.collections.0.data_sources.0.database_regex", ".sample_airbnb"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportStateIdFunc: importStateIDFunc(resourceName),
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{"storage_stores.0.allow_insecure", "storage_stores.0.include_tags", "storage_stores.0.read_preference.0.max_staleness_seconds",
					"storage_stores.1.allow_insecure", "storage_stores.1.include_tags", "storage_stores.1.read_preference.0.max_staleness_seconds"},
			},
		},
	})
}

func TestAccFederatedDatabaseInstance_s3bucket(t *testing.T) {
	var (
		orgID        = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName  = acc.RandomProjectName()
		name         = acc.RandomName()
		policyName   = acc.RandomName()
		roleName     = acc.RandomIAMRole()
		testS3Bucket = os.Getenv("AWS_S3_BUCKET")
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acc.PreCheckBasic(t); acc.PreCheckS3Bucket(t) },
		CheckDestroy: acc.CheckDestroyFederatedDatabaseInstance,
		Steps: []resource.TestStep{
			{
				ExternalProviders:        acc.ExternalProvidersOnlyAWS(),
				ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
				Config:                   configWithS3Bucket(policyName, roleName, projectName, orgID, name, testS3Bucket),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "project_id"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
				),
			},
			{
				ResourceName:             resourceName,
				ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
				ImportStateIdFunc:        importStateIDFuncS3Bucket(resourceName, testS3Bucket),
				ImportState:              true,
				ImportStateVerify:        true,
			},
		},
	})
}

func TestAccFederatedDatabaseInstance_azureCloudProviderConfig(t *testing.T) {
	var (
		projectID          = acc.ProjectIDExecution(t)
		name               = acc.RandomName()
		atlasAzureAppID    = os.Getenv("AZURE_ATLAS_APP_ID")
		servicePrincipalID = os.Getenv("AZURE_SERVICE_PRINCIPAL_ID")
		tenantID           = os.Getenv("AZURE_TENANT_ID")
	)

	extraChecks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(resourceName, "cloud_provider_config.0.aws.#", "0"),
		resource.TestCheckResourceAttr(resourceName, "cloud_provider_config.0.gcp.#", "0"),
		resource.TestCheckResourceAttrSet(resourceName, "cloud_provider_config.0.azure.0.role_id"),
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckCloudProviderAccessAzure(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyFederatedDatabaseInstance,
		Steps: []resource.TestStep{
			{
				Config: configAzureCloudProvider(projectID, name, atlasAzureAppID, servicePrincipalID, tenantID),
				Check: checkAttrs(
					projectID,
					name,
					"azure",
					map[string]string{
						"cloud_provider_config.0.azure.0.atlas_app_id":         atlasAzureAppID,
						"cloud_provider_config.0.azure.0.service_principal_id": servicePrincipalID,
						"cloud_provider_config.0.azure.0.tenant_id":            tenantID,
					},
					extraChecks...,
				),
			},
			{
				ResourceName:      resourceName,
				ImportStateIdFunc: importStateIDFunc(resourceName),
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccFederatedDatabaseInstance_gcpCloudProviderConfig(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
		name      = acc.RandomName()
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyFederatedDatabaseInstance,
		Steps: []resource.TestStep{
			{
				Config: configGCPCloudProvider(projectID, name),
				Check: checkAttrs(
					projectID,
					name,
					"gcp",
					map[string]string{
						"cloud_provider_config.0.aws.#":   "0",
						"cloud_provider_config.0.azure.#": "0",
					},
					resource.TestCheckResourceAttrSet(resourceName, "cloud_provider_config.0.gcp.0.role_id"),
					resource.TestCheckResourceAttrSet(resourceName, "cloud_provider_config.0.gcp.0.gcp_service_account"),
					resource.TestCheckResourceAttrPair(
						// Both fields must match
						resourceName, "cloud_provider_config.0.gcp.0.gcp_service_account",
						"mongodbatlas_cloud_provider_access_setup.gcp_setup", "gcp_config.0.service_account_for_atlas",
					),
				),
				// The execution project is shared by every test in this package, so the plural
				// data source can also return instances created by other tests. Match by name
				// rather than assuming the instance is at a given position.
				ConfigStateChecks: []statecheck.StateCheck{
					acc.PluralResultCheck(pluralDataSourceName, "name", knownvalue.StringExact(name), map[string]knownvalue.Check{
						"cloud_provider_config.0.gcp.0.role_id":             knownvalue.NotNull(),
						"cloud_provider_config.0.gcp.0.gcp_service_account": knownvalue.NotNull(),
					}),
				},
			},
			{
				ResourceName:      resourceName,
				ImportStateIdFunc: importStateIDFunc(resourceName),
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccFederatedDatabaseInstance_gcpMissingRoleID(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config:      configGCPMissingRoleID(),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`The argument "role_id" is required`),
			},
		},
	})
}

// Testing the resource and plural data source type filter together to avoid creating multiple clusters.
func TestAccFederatedDatabaseInstance_atlasClusterAndPluralDSType(t *testing.T) {
	var (
		clusterInfo = acc.GetClusterInfo(t, &acc.ClusterRequest{
			// Online Archive is only supported in specific regions in cloud-dev. EU_WEST_1 being one of them.
			ReplicationSpecs: []acc.ReplicationSpecRequest{{Region: "EU_WEST_1"}},
		})
		name   = acc.RandomName()
		config = configWithCluster(&clusterInfo, name)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 acc.PreCheckBasicSleep(t, &clusterInfo, "", ""),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             resource.ComposeAggregateTestCheckFunc(acc.CheckDestroyFederatedDatabaseInstance, acc.CheckDestroyCluster),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "project_id"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "storage_stores.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "storage_databases.0.collections.0.data_sources.#", "2"),
					resource.TestCheckResourceAttrSet(resourceName, "storage_stores.0.read_preference.0.tag_sets.#"),
					resource.TestCheckResourceAttr(resourceName, "storage_stores.0.read_preference.0.tag_sets.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "storage_stores.0.read_preference.0.tag_sets.0.tags.#", "2"),
					// The online archive needs sample data before it can be created in the next step.
					acc.PopulateWithSampleDataTestCheck(clusterInfo.ProjectID, clusterInfo.Name),
				),
			},
			{
				Config: config + configPluralDSType(clusterInfo.ResourceName, "ONLINE_ARCHIVE"),
				Check:  checkPluralDSOnlineArchiveInstances(name),
			},
			{
				Config: config + configPluralDSType(clusterInfo.ResourceName, "USER"),
				Check:  checkPluralDSUserInstances(name),
			},
			{
				Config: config + configPluralDSType(clusterInfo.ResourceName, ""),
				Check:  checkPluralDSUserInstances(name),
			},
		},
	})
}

func TestAccFederatedDatabaseInstance_withPrivateEndpoint(t *testing.T) {
	var (
		projectID = acc.ProjectIDExecution(t)
		name      = acc.RandomName()
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t); acc.PreCheckAwsEnvBasic(t) },
		ExternalProviders:        acc.ExternalProvidersOnlyAWS(),
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyFederatedDatabaseInstance,
		Steps: []resource.TestStep{
			{
				Config: configWithPrivateEndpoint(projectID, name),
			},
			{
				// privateEndpointHostnames is populated asynchronously after the endpoint is registered.
				// PreConfig waits for Atlas to finish, and RefreshState is needed so the Check runs against
				// the latest API state instead of the cached state (hostnames were empty).
				PreConfig:    waitForStatusUpdate,
				RefreshState: true,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "private_endpoint_hostnames.#", "1"),
					resource.TestCheckResourceAttrSet(resourceName, "private_endpoint_hostnames.0.hostname"),
					resource.TestCheckResourceAttrSet(resourceName, "private_endpoint_hostnames.0.private_endpoint"),
				),
			},
		},
	})
}

func TestAccFederatedDatabaseInstanceDS_s3Bucket(t *testing.T) {
	var (
		federatedInstance = admin.DataLakeTenant{}
		orgID             = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName       = acc.RandomProjectName()
		name              = acc.RandomName()
		policyName        = acc.RandomName()
		roleName          = acc.RandomIAMRole()
		testS3Bucket      = os.Getenv("AWS_S3_BUCKET")
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acc.PreCheckBasic(t); acc.PreCheckS3Bucket(t) },
		CheckDestroy: acc.CheckDestroyFederatedDatabaseInstance,
		Steps: []resource.TestStep{
			{
				ExternalProviders:        acc.ExternalProvidersOnlyAWS(),
				ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
				Config:                   configDSWithS3Bucket(policyName, roleName, projectName, orgID, name, testS3Bucket),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(dataSourceName, &federatedInstance),
					checkAttributes(&federatedInstance, name),
					resource.TestCheckResourceAttrSet(dataSourceName, "project_id"),
					resource.TestCheckResourceAttr(dataSourceName, "name", name),
					resource.TestCheckResourceAttr(dataSourceName, "private_endpoint_hostnames.#", "0"),
				),
			},
		},
	})
}

func TestAccFederatedDatabaseInstanceDSPlural_basic(t *testing.T) {
	var (
		orgID        = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName  = acc.RandomProjectName()
		firstName    = acc.RandomName()
		secondName   = acc.RandomName()
		policyName   = acc.RandomName()
		roleName     = acc.RandomIAMRole()
		testS3Bucket = os.Getenv("AWS_S3_BUCKET")
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acc.PreCheckBasic(t); acc.PreCheckS3Bucket(t) },
		CheckDestroy: acc.CheckDestroyFederatedDatabaseInstance,
		Steps: []resource.TestStep{
			{
				ExternalProviders:        acc.ExternalProvidersOnlyAWS(),
				ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
				Config:                   configDSPlural(policyName, roleName, projectName, orgID, firstName, secondName, testS3Bucket),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(pluralDataSourceName, "project_id"),
					resource.TestCheckResourceAttrSet(pluralDataSourceName, "results.#"),
					resource.TestCheckResourceAttr(pluralDataSourceName, "results.0.private_endpoint_hostnames.#", "0"),
				),
			},
		},
	})
}

func checkExists(dsResourceName string, dataFederatedInstance *admin.DataLakeTenant) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[dsResourceName]
		if !ok {
			return fmt.Errorf("not found: %s", dsResourceName)
		}
		if rs.Primary.Attributes["project_id"] == "" {
			return fmt.Errorf("no ID is set")
		}
		ids := conversion.DecodeStateID(rs.Primary.ID)
		if resp, _, err := acc.ConnV2().DataFederationAPI.GetDataFederation(context.Background(), ids["project_id"], ids["name"]).Execute(); err == nil {
			*dataFederatedInstance = *resp
			return nil
		}
		return fmt.Errorf("federated database instance (%s) does not exist", ids["project_id"])
	}
}

func checkAttributes(dataFederatedInstance *admin.DataLakeTenant, name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		log.Printf("[DEBUG] difference dataFederatedInstance.Name: %s , username : %s", dataFederatedInstance.GetName(), name)
		if dataFederatedInstance.GetName() != name {
			return fmt.Errorf("bad data federated instance name: %s", dataFederatedInstance.GetName())
		}
		return nil
	}
}

func configDSWithS3Bucket(policyName, roleName, projectName, orgID, name, testS3Bucket string) string {
	dsConfig := fmt.Sprintf(`
		data "mongodbatlas_federated_database_instance" "test" {
		  project_id = mongodbatlas_federated_database_instance.test.project_id
		  name       = mongodbatlas_federated_database_instance.test.name

		  cloud_provider_config {
		    aws {
		      test_s3_bucket = %[1]q
		    }
		  }
		}
	`, testS3Bucket)
	return configWithS3Bucket(policyName, roleName, projectName, orgID, name, testS3Bucket) + dsConfig
}

func configDSPlural(policyName, roleName, projectName, orgID, firstName, secondName, testS3Bucket string) string {
	stepConfig := configDSPluralFirstStep(firstName, secondName, testS3Bucket)
	bucketResourceName := "arn:aws:s3:::" + testS3Bucket
	return acc.ConfigAWSProviderWithTags() + fmt.Sprintf(`
		resource "aws_iam_role_policy" "test_policy" {
		  name = %[1]q
		  role = aws_iam_role.test_role.id

		  policy = <<-EOF
		    {
		      "Version": "2012-10-17",
		      "Statement": [
		        {
		          "Effect": "Allow",
		          "Action": [
		            "s3:GetObject",
		            "s3:ListBucket",
		            "s3:GetObjectVersion"
		          ],
		          "Resource": "*"
		        },
		        {
		          "Effect": "Allow",
		          "Action": "s3:*",
		          "Resource": %[6]q
		        }
		      ]
		    }
		  EOF
		}

		resource "aws_iam_role" "test_role" {
		  name = %[2]q

		  assume_role_policy = <<EOF
		    {
		      "Version": "2012-10-17",
		      "Statement": [
		        {
		          "Effect": "Allow",
		          "Principal": {
		            "AWS": "${mongodbatlas_cloud_provider_access_setup.setup_only.aws_config.0.atlas_aws_account_arn}"
		          },
		          "Action": "sts:AssumeRole",
		          "Condition": {
		            "StringEquals": {
		              "sts:ExternalId": "${mongodbatlas_cloud_provider_access_setup.setup_only.aws_config.0.atlas_assumed_role_external_id}"
		            }
		          }
		        }
		      ]
		    }
		  EOF

		}
		resource "mongodbatlas_project" "test" {
		  name   = %[3]q
		  org_id = %[4]q
		}

		resource "mongodbatlas_cloud_provider_access_setup" "setup_only" {
		  project_id    = mongodbatlas_project.test.id
		  provider_name = "AWS"
		}

		resource "mongodbatlas_cloud_provider_access_authorization" "auth_role" {
		  project_id = mongodbatlas_project.test.id
		  role_id    = mongodbatlas_cloud_provider_access_setup.setup_only.role_id

		  aws {
		    iam_assumed_role_arn = aws_iam_role.test_role.arn
		  }
		}

		%[5]s
	`, policyName, roleName, projectName, orgID, stepConfig, bucketResourceName)
}

func configDSPluralFirstStep(firstName, secondName, testS3Bucket string) string {
	secondInstance := fmt.Sprintf(`
		resource "mongodbatlas_federated_database_instance" "test2" {
		  project_id = mongodbatlas_project.test.id
		  name       = %[1]q

		  storage_databases {
		    name = "VirtualDatabase0"
		    collections {
		      name = "VirtualCollection0"
		      data_sources {
		        collection = "listingsAndReviews"
		        database   = "sample_airbnb"
		        store_name = "ClusterTest2"
		      }
		    }
		  }

		  storage_stores {
		    name         = "ClusterTest2"
		    cluster_name = "ClusterTest2"
		    project_id   = mongodbatlas_project.test.id
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		    }
		  }

		  storage_stores {
		    name         = "dataStore0"
		    cluster_name = "ClusterTest2"
		    project_id   = mongodbatlas_project.test.id
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		    }
		  }
		}

		data "mongodbatlas_federated_database_instances" "test" {
		  project_id = mongodbatlas_federated_database_instance.test.project_id
		}
	`, secondName)
	return configFirstStepS3Bucket(firstName, testS3Bucket) + secondInstance
}

func configWithCluster(clusterInfo *acc.ClusterInfo, name string) string {
	return fmt.Sprintf(`
		%[1]s

		resource "mongodbatlas_federated_database_instance" "test" {
		  project_id = %[2]s.project_id
		  name       = %[3]q
		  storage_databases {
		    name = "VirtualDatabase0"
		    collections {
		      name = "VirtualCollection0"
		      data_sources {
		        collection = "listingsAndReviews"
		        database   = "sample_airbnb"
		        store_name = "ClusterStore0"
		      }
		      data_sources {

		        collection = "listingsAndReviews"
		        database   = "sample_airbnb"
		        store_name = "ClusterStore1"
		      }
		    }
		  }

		  storage_stores {
		    name         = "ClusterStore0"
		    cluster_name = %[2]s.name
		    project_id   = %[2]s.project_id
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		      tag_sets {
		        tags {
		          name  = "environment"
		          value = "development"
		        }
		        tags {
		          name  = "application"
		          value = "app"
		        }
		      }
		      tag_sets {
		        tags {
		          name  = "environment1"
		          value = "development1"
		        }
		        tags {
		          name  = "application1"
		          value = "app-1"
		        }
		      }
		    }
		  }

		  storage_stores {
		    name         = "ClusterStore1"
		    cluster_name = %[2]s.name
		    project_id   = %[2]s.project_id
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		      tag_sets {
		        tags {
		          name  = "environment"
		          value = "development"
		        }
		        tags {
		          name  = "application"
		          value = "app"
		        }
		      }
		      tag_sets {
		        tags {
		          name  = "environment1"
		          value = "development1"
		        }
		        tags {
		          name  = "application1"
		          value = "app-1"
		        }
		      }
		    }
		  }
		}
	`, clusterInfo.TerraformStr, clusterInfo.ResourceName, name)
}

func importStateIDFuncS3Bucket(resourceName, s3Bucket string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}

		ids := conversion.DecodeStateID(rs.Primary.ID)

		return fmt.Sprintf("%s/%s/%s", ids["project_id"], ids["name"], s3Bucket), nil
	}
}

func importStateIDFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}

		ids := conversion.DecodeStateID(rs.Primary.ID)

		return fmt.Sprintf("%s/%s", ids["project_id"], ids["name"]), nil
	}
}

func configWithS3Bucket(policyName, roleName, projectName, orgID, name, testS3Bucket string) string {
	stepConfig := configFirstStepS3Bucket(name, testS3Bucket)
	bucketResourceName := "arn:aws:s3:::" + testS3Bucket
	return acc.ConfigAWSProviderWithTags() + fmt.Sprintf(`
		resource "aws_iam_role_policy" "test_policy" {
		  name = %[1]q
		  role = aws_iam_role.test_role.id

		  policy = <<-EOF
		    {
		      "Version": "2012-10-17",
		      "Statement": [
		        {
		          "Effect": "Allow",
		          "Action": [
		            "s3:GetObject",
		            "s3:ListBucket",
		            "s3:GetObjectVersion"
		          ],
		          "Resource": "*"
		        },
		        {
		          "Effect": "Allow",
		          "Action": "s3:*",
		          "Resource": %[6]q
		        }
		      ]
		    }
		  EOF
		}

		resource "aws_iam_role" "test_role" {
		  name = %[2]q

		  assume_role_policy = <<EOF
		    {
		      "Version": "2012-10-17",
		      "Statement": [
		        {
		          "Effect": "Allow",
		          "Principal": {
		            "AWS": "${mongodbatlas_cloud_provider_access_setup.setup_only.aws_config.0.atlas_aws_account_arn}"
		          },
		          "Action": "sts:AssumeRole",
		          "Condition": {
		            "StringEquals": {
		              "sts:ExternalId": "${mongodbatlas_cloud_provider_access_setup.setup_only.aws_config.0.atlas_assumed_role_external_id}"
		            }
		          }
		        }
		      ]
		    }
		  EOF

		}
		resource "mongodbatlas_project" "test" {
		  name   = %[3]q
		  org_id = %[4]q
		}


		resource "mongodbatlas_cloud_provider_access_setup" "setup_only" {
		  project_id    = mongodbatlas_project.test.id
		  provider_name = "AWS"
		}

		resource "mongodbatlas_cloud_provider_access_authorization" "auth_role" {
		  project_id = mongodbatlas_project.test.id
		  role_id    = mongodbatlas_cloud_provider_access_setup.setup_only.role_id

		  aws {
		    iam_assumed_role_arn = aws_iam_role.test_role.arn
		  }
		}

		%[5]s
	`, policyName, roleName, projectName, orgID, stepConfig, bucketResourceName)
}

func configFirstStepS3Bucket(name, testS3Bucket string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_federated_database_instance" "test" {
		  project_id = mongodbatlas_project.test.id
		  name       = %[1]q

		  cloud_provider_config {
		    aws {
		      role_id        = mongodbatlas_cloud_provider_access_authorization.auth_role.role_id
		      test_s3_bucket = %[2]q
		    }
		  }

		  storage_databases {
		    name = "VirtualDatabase0"
		    collections {
		      name = "VirtualCollection0"
		      data_sources {
		        collection = "listingsAndReviews"
		        database   = "sample_airbnb"
		        store_name = "ClusterTest"
		      }
		      data_sources {
		        store_name = %[2]q
		        path       = "/{fileName string}.yaml"
		      }
		    }
		  }

		  storage_stores {
		    name         = "ClusterTest"
		    cluster_name = "ClusterTest"
		    project_id   = mongodbatlas_project.test.id
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		    }
		  }

		  storage_stores {
		    bucket    = %[2]q
		    delimiter = "/"
		    name      = %[2]q
		    prefix    = "templates/"
		    provider  = "s3"
		    region    = "EU_WEST_1"
		  }

		  storage_stores {
		    name         = "dataStore0"
		    cluster_name = "ClusterTest"
		    project_id   = mongodbatlas_project.test.id
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		    }
		  }
		}
	`, name, testS3Bucket)
}

func configGCPCloudProvider(projectID, name string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_cloud_provider_access_setup" "gcp_setup" {
		  project_id    = %[1]q
		  provider_name = "GCP"
		}

		resource "mongodbatlas_federated_database_instance" "test" {
		  project_id = %[1]q
		  name       = %[2]q

		  cloud_provider_config {
		    gcp {
		      role_id = mongodbatlas_cloud_provider_access_setup.gcp_setup.role_id
		    }
		  }
		}

		data "mongodbatlas_federated_database_instance" "test" {
		  project_id = mongodbatlas_federated_database_instance.test.project_id
		  name       = mongodbatlas_federated_database_instance.test.name
		}

		data "mongodbatlas_federated_database_instances" "test" {
		  project_id = mongodbatlas_federated_database_instance.test.project_id
		}
	`, projectID, name)
}

func configGCPMissingRoleID() string {
	return `
		resource "mongodbatlas_federated_database_instance" "test" {
		  project_id = "000000000000000000000000"
		  name       = "gcp-missing-role-id"

		  cloud_provider_config {
		    gcp {}
		  }
		}
	`
}

func configAzureCloudProvider(projectID, name, atlasAzureAppID, servicePrincipalID, tenantID string) string {
	azureCloudProviderAccess := acc.ConfigSetupAzure(projectID, atlasAzureAppID, servicePrincipalID, tenantID)

	return azureCloudProviderAccess + fmt.Sprintf(`
		resource "mongodbatlas_federated_database_instance" "test" {
		  project_id = %[1]q
		  name       = %[2]q

		  cloud_provider_config {
		    azure {
		      role_id = mongodbatlas_cloud_provider_access_setup.test.role_id
		    }
		  }

		  storage_databases {
		    name = "VirtualDatabase0"
		    collections {
		      name = "VirtualCollection0"
		      data_sources {
		        collection = "listingsAndReviews"
		        database   = "sample_airbnb"
		        store_name = "ClusterTest"
		      }
		    }
		  }

		  storage_stores {
		    name         = "ClusterTest"
		    cluster_name = "ClusterTest"
		    project_id   = %[1]q
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		    }
		  }
		}

		data "mongodbatlas_federated_database_instance" "test" {
		  project_id = mongodbatlas_federated_database_instance.test.project_id
		  name       = mongodbatlas_federated_database_instance.test.name
		}
	`, projectID, name)
}

func checkAttrs(projectID, name, cloudProvider string, extraAttrs map[string]string, extra ...resource.TestCheckFunc) resource.TestCheckFunc {
	attrsMap := map[string]string{
		"project_id": projectID,
		"name":       name,

		"cloud_provider_config.#":                         "1",
		"cloud_provider_config.0." + cloudProvider + ".#": "1",
	}

	maps.Copy(attrsMap, extraAttrs)
	dataSourceName := "data.mongodbatlas_federated_database_instance.test"
	check := acc.CheckRSAndDS(resourceName, &dataSourceName, nil, nil, attrsMap, extra...)
	return check
}

func configFirstSteps(federatedInstanceName, projectName, orgID string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
		  name   = %[2]q
		  org_id = %[3]q
		}

		resource "mongodbatlas_federated_database_instance" "test" {
		  project_id = mongodbatlas_project.test.id
		  name       = %[1]q

		  data_process_region {
		    cloud_provider = "AWS"
		    region         = "OREGON_USA"
		  }

		  storage_databases {
		    name = "VirtualDatabase0"
		    collections {
		      name = "VirtualCollection0"
		      data_sources {
		        collection = "listingsAndReviews"
		        database   = "sample_airbnb"
		        store_name = "ClusterTest"
		      }
		    }
		  }

		  storage_stores {
		    name         = "ClusterTest"
		    cluster_name = "ClusterTest"
		    project_id   = mongodbatlas_project.test.id
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		      tag_sets {
		        tags {
		          name  = "environment"
		          value = "development"
		        }
		        tags {
		          name  = "application"
		          value = "app"
		        }
		      }
		      tag_sets {
		        tags {
		          name  = "environment1"
		          value = "development1"
		        }
		        tags {
		          name  = "application1"
		          value = "app-1"
		        }
		      }
		    }
		  }

		  storage_stores {
		    name         = "dataStore0"
		    cluster_name = "ClusterTest"
		    project_id   = mongodbatlas_project.test.id
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		      tag_sets {
		        tags {
		          name  = "environment"
		          value = "development"
		        }
		        tags {
		          name  = "application"
		          value = "app"
		        }
		      }
		      tag_sets {
		        tags {
		          name  = "environment1"
		          value = "development1"
		        }
		        tags {
		          name  = "application1"
		          value = "app-1"
		        }
		      }
		    }
		  }
		}

		data "mongodbatlas_federated_database_instance" "test" {
		  project_id = mongodbatlas_federated_database_instance.test.project_id
		  name       = mongodbatlas_federated_database_instance.test.name
		}
	`, federatedInstanceName, projectName, orgID)
}

func waitForStatusUpdate() {
	time.Sleep(4 * time.Minute)
}

func configWithPrivateEndpoint(projectID, name string) string {
	return acc.ConfigAWSProviderWithTags() + fmt.Sprintf(`
		resource "aws_vpc" "test" {
		  cidr_block           = "10.0.0.0/16"
		  enable_dns_hostnames = true
		  enable_dns_support   = true
		}

		resource "aws_subnet" "test" {
		  vpc_id            = aws_vpc.test.id
		  cidr_block        = "10.0.1.0/24"
		  availability_zone = "us-east-1a"
		}

		data "aws_security_group" "default" {
		  name   = "default"
		  vpc_id = aws_vpc.test.id
		}

		resource "aws_vpc_endpoint" "test" {
		  vpc_id             = aws_vpc.test.id
		  service_name       = "com.amazonaws.vpce.us-east-1.vpce-svc-0a7247db33497082e"
		  vpc_endpoint_type  = "Interface"
		  subnet_ids         = [aws_subnet.test.id]
		  security_group_ids = [data.aws_security_group.default.id]
		}

		resource "mongodbatlas_privatelink_endpoint_service_data_federation_online_archive" "test" {
		  project_id                 = %[1]q
		  endpoint_id                = aws_vpc_endpoint.test.id
		  provider_name              = "AWS"
		  comment                    = "Terraform Acceptance Test"
		  customer_endpoint_dns_name = aws_vpc_endpoint.test.dns_entry[0].dns_name
		  region                     = "US_EAST_1"
		}

		resource "mongodbatlas_federated_database_instance" "test" {
		  project_id = %[1]q
		  name       = %[2]q

		  data_process_region {
		    cloud_provider = "AWS"
		    region         = "VIRGINIA_USA"
		  }

		  depends_on = [mongodbatlas_privatelink_endpoint_service_data_federation_online_archive.test]
		}
	`, projectID, name)
}

func configFirstStepsUpdate(federatedInstanceName, projectName, orgID string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
		  name   = %[2]q
		  org_id = %[3]q
		}

		resource "mongodbatlas_federated_database_instance" "test" {
		  project_id = mongodbatlas_project.test.id
		  name       = %[1]q

		  data_process_region {
		    cloud_provider = "AWS"
		    region         = "OREGON_USA"
		  }

		  storage_databases {
		    name = "VirtualDatabase0"
		    collections {
		      name = "VirtualCollection0"
		      data_sources {
		        collection     = "listingsAndReviews"
		        database_regex = ".sample_airbnb"
		        store_name     = "ClusterTest"
		      }
		    }
		  }

		  storage_stores {
		    name         = "ClusterTest"
		    cluster_name = "ClusterTest"
		    project_id   = mongodbatlas_project.test.id
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		      tag_sets {
		        tags {
		          name  = "environment"
		          value = "development"
		        }
		      }
		    }
		  }

		  storage_stores {
		    name         = "dataStore0"
		    cluster_name = "ClusterTest"
		    project_id   = mongodbatlas_project.test.id
		    provider     = "atlas"
		    read_preference {
		      mode = "secondary"
		      tag_sets {
		        tags {
		          name  = "environment"
		          value = "development"
		        }
		      }
		      tag_sets {
		        tags {
		          name  = "environment"
		          value = "development"
		        }
		      }
		    }
		  }
		}
	`, federatedInstanceName, projectName, orgID)
}

func checkPluralDSOnlineArchiveInstances(userName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		attrs := s.RootModule().Resources[pluralDataSourceName].Primary.Attributes
		count, err := strconv.Atoi(attrs["results.#"])
		if err != nil {
			return fmt.Errorf("reading federated database instance count: %w", err)
		}
		if count == 0 {
			return errors.New("expected at least one online archive instance")
		}
		for i := range count {
			name := attrs[fmt.Sprintf("results.%d.name", i)]
			if name == userName || !strings.Contains(name, "atlas-online-archive-") {
				return fmt.Errorf("expected an online archive instance, got %q", name)
			}
		}
		return nil
	}
}

func checkPluralDSUserInstances(userName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		attrs := s.RootModule().Resources[pluralDataSourceName].Primary.Attributes
		count, err := strconv.Atoi(attrs["results.#"])
		if err != nil {
			return fmt.Errorf("reading federated database instance count: %w", err)
		}
		foundUser := false
		for i := range count {
			name := attrs[fmt.Sprintf("results.%d.name", i)]
			if strings.Contains(name, "atlas-online-archive-") {
				return fmt.Errorf("expected only user instances, got archive instance %q", name)
			}
			if name == userName {
				foundUser = true
			}
		}
		if !foundUser {
			return fmt.Errorf("expected user instance %q in results", userName)
		}
		return nil
	}
}

func configPluralDSType(clusterResourceName, instanceType string) string {
	hclType := ""
	if instanceType != "" {
		hclType = fmt.Sprintf("type = %q", instanceType)
	}
	return fmt.Sprintf(`
		resource "mongodbatlas_online_archive" "test" {
		  project_id      = %[1]s.project_id
		  cluster_name    = %[1]s.name
		  coll_name       = "listingsAndReviews"
		  collection_type = "STANDARD"
		  db_name         = "sample_airbnb"
		  sync_creation   = true

		  criteria {
		    type              = "DATE"
		    date_field        = "last_review"
		    date_format       = "ISODATE"
		    expire_after_days = 2
		  }

		  partition_fields {
		    field_name = "last_review"
		    order      = 0
		  }
		}

		data "mongodbatlas_federated_database_instances" "test" {
		  project_id = %[1]s.project_id
		  %[2]s
		  depends_on = [mongodbatlas_online_archive.test, mongodbatlas_federated_database_instance.test]
		}
	`, clusterResourceName, hclType)
}
