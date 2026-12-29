package streaminboundvpcpeeringconnection_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/streaminboundvpcpeeringconnection"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

const (
	resourceType         = "mongodbatlas_stream_inbound_vpc_peering_connection"
	resourceName         = resourceType + ".test"
	pluralDataSourceName = "data.mongodbatlas_stream_inbound_vpc_peering_connections.test"
)

// streamsRegions maps the AWS_REGION value to the streams data-process region name that the
// stream workspace's `data_process_region.region` requires (city-based naming, e.g. VIRGINIA_USA
// for us-east-1, unlike the US_EAST_1-style names the cluster and the stream account details API
// use). Only regions where a streams workspace can be created in the test environment are listed.
var streamsRegions = map[string]string{
	"us-east-1": "VIRGINIA_USA",
	"eu-west-1": "DUBLIN_IRL",
}

func TestAccStreamRSInboundVpcPeeringConnection_basic(t *testing.T) {
	var (
		awsRegion = os.Getenv("AWS_REGION")
		// atlasRegion is the US_EAST_1-style name used by the cluster and the stream account
		// details data source. It is derived from AWS_REGION so the test runs in whatever
		// region the requester VPC (AWS_VPC_ID) lives in: VPC peering is regional.
		atlasRegion = conversion.AWSRegionToMongoDBRegion(awsRegion)
		// workspaceRegion is the streams data-process region name for the workspace; unsupported
		// regions fail in the PreCheck.
		workspaceRegion = streamsRegions[strings.ToLower(awsRegion)]
		// The cluster provisions the Atlas network container (VPC) that the peering request
		// targets; creating a stream workspace does not create it. The workspace is still
		// required because Atlas only runs the periodic scan that discovers the AWS peering
		// request in regions where a workspace exists.
		clusterInfo = acc.GetClusterInfo(t, &acc.ClusterRequest{
			ReplicationSpecs: []acc.ReplicationSpecRequest{{Region: atlasRegion}},
		})
		projectID      = clusterInfo.ProjectID
		requesterVpcID = os.Getenv("AWS_VPC_ID")
		workspaceName  = acc.RandomStreamInstanceName()
	)

	// Tests include testing of the plural data source and so cannot be run in parallel.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheckStreamVPCAWS(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		ExternalProviders:        acc.ExternalProvidersOnlyAWS(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configInboundVpcPeeringConnection(&clusterInfo, projectID, requesterVpcID, atlasRegion, workspaceRegion, workspaceName, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttrPair(resourceName, "requester_account_id", "data.aws_caller_identity.current", "account_id"),
					resource.TestCheckResourceAttr(resourceName, "requester_vpc_id", requesterVpcID),
					resource.TestCheckResourceAttr(resourceName, "cloud_status", streaminboundvpcpeeringconnection.CloudStatusActive),
					resource.TestCheckResourceAttrSet(resourceName, "accepter_vpc_id"),
					resource.TestCheckResourceAttrSet(resourceName, "accepter_account_id"),
					resource.TestCheckResourceAttrSet(resourceName, "accepter_cidr"),
					resource.TestCheckResourceAttrSet(resourceName, "requester_cidr"),
					resource.TestCheckResourceAttrSet(resourceName, "local_status"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					acc.PluralResultCheck(pluralDataSourceName, "requester_vpc_id", knownvalue.StringExact(requesterVpcID), map[string]knownvalue.Check{
						"id":                   knownvalue.NotNull(),
						"requester_account_id": knownvalue.NotNull(),
						"cloud_status":         knownvalue.StringExact(streaminboundvpcpeeringconnection.CloudStatusActive),
						"accepter_vpc_id":      knownvalue.NotNull(),
					}),
				},
			},
			acc.TestStepCheckEmptyPlan(configInboundVpcPeeringConnection(&clusterInfo, projectID, requesterVpcID, atlasRegion, workspaceRegion, workspaceName, false)),
			{
				// Setting accepter_vpc_id to the Atlas VPC the request targets must converge
				// without replacement: the computed value is already the same.
				Config: configInboundVpcPeeringConnection(&clusterInfo, projectID, requesterVpcID, atlasRegion, workspaceRegion, workspaceName, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttrPair(resourceName, "accepter_vpc_id", "data.mongodbatlas_stream_account_details.test", "vpc_id"),
			},
			{
				// Removing the attribute must not replace the resource either: the computed
				// value is retained in state.
				Config: configInboundVpcPeeringConnection(&clusterInfo, projectID, requesterVpcID, atlasRegion, workspaceRegion, workspaceName, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttrPair(resourceName, "accepter_vpc_id", "data.mongodbatlas_stream_account_details.test", "vpc_id"),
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

func TestAccStreamRSInboundVpcPeeringConnection_missingRequiredFields(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config:      configResourceWithFields(`requester_account_id = "123456789012"` + "\n" + `requester_vpc_id = "vpc-0abc123def4567890"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`The argument "project_id" is required`),
			},
			{
				Config:      configResourceWithFields(`project_id = "111111111111111111111111"` + "\n" + `requester_vpc_id = "vpc-0abc123def4567890"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`The argument "requester_account_id" is required`),
			},
			{
				Config:      configResourceWithFields(`project_id = "111111111111111111111111"` + "\n" + `requester_account_id = "123456789012"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`The argument "requester_vpc_id" is required`),
			},
		},
	})
}

func TestAccStreamRSInboundVpcPeeringConnection_invalidAttributes(t *testing.T) {
	// Malformed values must fail at plan time: otherwise create polls the discovery timeout
	// before failing (a wrong account ID makes the list API return no connections).
	tests := map[string]struct {
		fields       string
		expectedAttr string
	}{
		"short requester account ID": {
			fields:       `requester_account_id = "12345"` + "\n" + `requester_vpc_id = "vpc-0abc123def4567890"`,
			expectedAttr: "requester_account_id",
		},
		"non-numeric requester account ID": {
			fields:       `requester_account_id = "12345678901a"` + "\n" + `requester_vpc_id = "vpc-0abc123def4567890"`,
			expectedAttr: "requester_account_id",
		},
		"vpc ID without vpc- prefix": {
			fields:       `requester_account_id = "123456789012"` + "\n" + `requester_vpc_id = "0abc123def4567890"`,
			expectedAttr: "requester_vpc_id",
		},
		"vpc ID with invalid length": {
			fields:       `requester_account_id = "123456789012"` + "\n" + `requester_vpc_id = "vpc-12345678a"`,
			expectedAttr: "requester_vpc_id",
		},
		"peering ID without pcx prefix": {
			fields:       `requester_account_id = "123456789012"` + "\n" + `requester_vpc_id = "vpc-0abc123def4567890"` + "\n" + `aws_peering_connection_id = "0abc123def4567890"`,
			expectedAttr: "aws_peering_connection_id",
		},
		"peering ID with invalid length": {
			fields:       `requester_account_id = "123456789012"` + "\n" + `requester_vpc_id = "vpc-0abc123def4567890"` + "\n" + `aws_peering_connection_id = "pcx-12345678a"`,
			expectedAttr: "aws_peering_connection_id",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				PreCheck:                 func() { acc.PreCheckBasic(t) },
				ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
				Steps: []resource.TestStep{
					{
						Config:      configResourceWithFields(`project_id = "111111111111111111111111"` + "\n" + tc.fields),
						PlanOnly:    true,
						ExpectError: regexp.MustCompile(regexp.QuoteMeta(tc.expectedAttr)),
					},
				},
			})
		})
	}
}

// configInboundVpcPeeringConnection builds the full inbound peering flow: the Atlas cluster that
// provisions the network container (VPC), the stream workspace that makes Atlas run the scan, the
// Atlas-side account details, the customer-side AWS peering request whose account is derived from
// the AWS credentials, the resource that accepts it, and the plural data source. atlasRegion is
// the US_EAST_1-style name for the cluster and account details; workspaceRegion is the city-based
// streams name (e.g. VIRGINIA_USA) for the workspace's data_process_region. setAccepterVpcID
// toggles the optional accepter_vpc_id attribute.
func configInboundVpcPeeringConnection(clusterInfo *acc.ClusterInfo, projectID, requesterVpcID, atlasRegion, workspaceRegion, workspaceName string, setAccepterVpcID bool) string {
	accepterVpcIDAttr := ""
	if setAccepterVpcID {
		accepterVpcIDAttr = "\n\t\taccepter_vpc_id = data.mongodbatlas_stream_account_details.test.vpc_id"
	}
	return acc.ConfigAWSProviderWithTags() + clusterInfo.TerraformStr + fmt.Sprintf(`
	data "aws_caller_identity" "current" {}

	resource "mongodbatlas_stream_workspace" "test" {
		project_id     = %[1]q
		workspace_name = %[2]q
		data_process_region = {
			cloud_provider = "AWS"
			region         = %[3]q
		}
		stream_config = {
			tier = "SP10"
		}
	}

	data "mongodbatlas_stream_account_details" "test" {
		project_id     = %[1]q
		cloud_provider = "aws"
		region_name    = %[4]q

		depends_on = [%[5]s, mongodbatlas_stream_workspace.test]
	}

	resource "aws_vpc_peering_connection" "test" {
		vpc_id        = %[6]q
		peer_owner_id = data.mongodbatlas_stream_account_details.test.aws_account_id
		peer_vpc_id   = data.mongodbatlas_stream_account_details.test.vpc_id
		auto_accept   = false
	}

	resource "mongodbatlas_stream_inbound_vpc_peering_connection" "test" {
		project_id           = %[1]q
		requester_account_id = data.aws_caller_identity.current.account_id
		requester_vpc_id     = %[6]q%[7]s
		# Binding the request by ID makes discovery deterministic.
		aws_peering_connection_id = aws_vpc_peering_connection.test.id

		# Depending on the cluster also ensures the connection is deleted before the Atlas
		# network container is destroyed.
		depends_on = [aws_vpc_peering_connection.test, %[5]s]
	}

	data "mongodbatlas_stream_inbound_vpc_peering_connections" "test" {
		project_id           = %[1]q
		requester_account_id = data.aws_caller_identity.current.account_id

		depends_on = [mongodbatlas_stream_inbound_vpc_peering_connection.test]
	}
	`, projectID, workspaceName, workspaceRegion, atlasRegion, clusterInfo.ResourceName, requesterVpcID, accepterVpcIDAttr)
}

// preCheckStreamVPCAWS validates the environment variables the test needs. AWS_VPC_ID must be a
// VPC in the AWS_REGION region: VPC peering is regional and the test peers that VPC with the
// Atlas VPC of the matching Atlas region. AWS_REGION must be a region where a streams workspace
// can be created (see streamsRegions): the workspace is required for the scan.
func preCheckStreamVPCAWS(t *testing.T) {
	t.Helper()
	acc.PreCheckBasic(t)
	acc.SerialSleep(t)
	if os.Getenv("AWS_REGION") == "" || os.Getenv("AWS_VPC_ID") == "" {
		t.Fatal("`AWS_REGION` and `AWS_VPC_ID` must be set for inbound VPC peering acceptance testing")
	}
	if _, ok := streamsRegions[strings.ToLower(os.Getenv("AWS_REGION"))]; !ok {
		t.Fatalf("`AWS_REGION` %q is not supported: a streams workspace can only be created in %s in this environment, and the test requires one in the requester VPC's region", os.Getenv("AWS_REGION"), strings.Join(slices.Sorted(maps.Keys(streamsRegions)), ", "))
	}
}

func configResourceWithFields(fields string) string {
	return fmt.Sprintf(`
	resource "mongodbatlas_stream_inbound_vpc_peering_connection" "test" {
		%s
	}
	`, fields)
}

func checkExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		conn, err := findInboundVpcPeeringConnection(rs)
		if err != nil {
			return err
		}
		if conn == nil {
			return fmt.Errorf("inbound VPC peering connection (%s:%s) does not exist", rs.Primary.Attributes["project_id"], rs.Primary.Attributes["id"])
		}
		return nil
	}
}

func checkDestroy(state *terraform.State) error {
	for _, rs := range state.RootModule().Resources {
		switch rs.Type {
		case resourceType:
			conn, err := findInboundVpcPeeringConnection(rs)
			if err != nil {
				return err
			}
			if conn != nil {
				return fmt.Errorf("inbound VPC peering connection (%s:%s) still exists", rs.Primary.Attributes["project_id"], rs.Primary.Attributes["id"])
			}
		case "mongodbatlas_stream_workspace":
			_, _, err := acc.ConnV2().StreamsAPI.GetStreamWorkspace(context.Background(), rs.Primary.Attributes["project_id"], rs.Primary.Attributes["workspace_name"]).Execute()
			if err == nil {
				return fmt.Errorf("stream workspace (%s:%s) still exists", rs.Primary.Attributes["project_id"], rs.Primary.Attributes["workspace_name"])
			}
		}
	}
	return nil
}

func findInboundVpcPeeringConnection(rs *terraform.ResourceState) (*admin.VPCPeeringConnection, error) {
	projectID := rs.Primary.Attributes["project_id"]
	requesterAccountID := rs.Primary.Attributes["requester_account_id"]
	connectionID := rs.Primary.Attributes["id"]
	conn, err := streaminboundvpcpeeringconnection.FindConnection(context.Background(), acc.ConnV2().StreamsAPI, projectID, requesterAccountID, connectionID)
	if err != nil {
		return nil, fmt.Errorf("error checking inbound VPC peering connection (%s:%s): %w", projectID, connectionID, err)
	}
	return conn, nil
}

func importStateIDFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}
		return fmt.Sprintf("%s/%s/%s", rs.Primary.Attributes["project_id"], rs.Primary.Attributes["requester_account_id"], rs.Primary.Attributes["id"]), nil
	}
}
