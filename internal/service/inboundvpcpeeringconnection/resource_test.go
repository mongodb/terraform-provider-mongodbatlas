package inboundvpcpeeringconnection_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/inboundvpcpeeringconnection"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

const (
	resourceType         = "mongodbatlas_inbound_vpc_peering_connection"
	resourceName         = resourceType + ".test"
	pluralDataSourceName = "data.mongodbatlas_inbound_vpc_peering_connections.test"
)

func TestAccStreamRSInboundVpcPeeringConnection_basic(t *testing.T) {
	var (
		// The shared stream instance created once per test execution provides the Stream
		// Processing infrastructure the test needs: it provisions the Atlas cloud
		// container and VPC the peering request targets (required by
		// mongodbatlas_stream_account_details) and runs the periodic scan that discovers
		// the AWS peering request. It is created in VIRGINIA_USA (us-east-1), so the AWS
		// side must be in the same region.
		projectID, _   = acc.ProjectIDExecutionWithStreamInstance(t)
		requesterVpcID = os.Getenv("AWS_VPC_ID")
		atlasRegion    = "US_EAST_1"
	)

	// Tests include testing of the plural data source and so cannot be run in parallel.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheckStreamVPCAWS(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		ExternalProviders:        acc.ExternalProvidersOnlyAWS(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configInboundVpcPeeringConnection(projectID, requesterVpcID, atlasRegion),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttrPair(resourceName, "requester_account_id", "data.aws_caller_identity.current", "account_id"),
					resource.TestCheckResourceAttr(resourceName, "requester_vpc_id", requesterVpcID),
					resource.TestCheckResourceAttr(resourceName, "cloud_status", inboundvpcpeeringconnection.CloudStatusActive),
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
						"cloud_status":         knownvalue.StringExact(inboundvpcpeeringconnection.CloudStatusActive),
						"accepter_vpc_id":      knownvalue.NotNull(),
					}),
				},
			},
			acc.TestStepCheckEmptyPlan(configInboundVpcPeeringConnection(projectID, requesterVpcID, atlasRegion)),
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

// configInboundVpcPeeringConnection builds the full inbound peering flow: the Atlas-side
// account details (backed by the shared stream instance created via
// acc.ProjectIDExecutionWithStreamInstance), the customer-side AWS peering request whose
// account is derived from the AWS credentials, the resource that accepts it, and the
// plural data source.
func configInboundVpcPeeringConnection(projectID, requesterVpcID, atlasRegion string) string {
	return acc.ConfigAWSProviderWithTags() + fmt.Sprintf(`
	data "aws_caller_identity" "current" {}

	data "mongodbatlas_stream_account_details" "test" {
		project_id     = %[1]q
		cloud_provider = "aws"
		region_name    = %[3]q
	}

	resource "aws_vpc_peering_connection" "test" {
		vpc_id        = %[2]q
		peer_owner_id = data.mongodbatlas_stream_account_details.test.aws_account_id
		peer_vpc_id   = data.mongodbatlas_stream_account_details.test.vpc_id
		auto_accept   = false
	}

	resource "mongodbatlas_inbound_vpc_peering_connection" "test" {
		project_id           = %[1]q
		requester_account_id = data.aws_caller_identity.current.account_id
		requester_vpc_id     = %[2]q

		depends_on = [aws_vpc_peering_connection.test]
	}

	data "mongodbatlas_inbound_vpc_peering_connections" "test" {
		project_id           = %[1]q
		requester_account_id = data.aws_caller_identity.current.account_id

		depends_on = [mongodbatlas_inbound_vpc_peering_connection.test]
	}
	`, projectID, requesterVpcID, atlasRegion)
}

// preCheckStreamVPCAWS validates the environment variables the test needs. The shared
// stream instance is created in us-east-1, so the AWS region must match: VPC peering is
// regional and the test VPC must peer with the Atlas VPC of that region.
func preCheckStreamVPCAWS(t *testing.T) {
	t.Helper()
	if os.Getenv("AWS_VPC_ID") == "" || os.Getenv("AWS_REGION") == "" {
		t.Fatal("`AWS_VPC_ID` and `AWS_REGION` must be set for inbound VPC peering acceptance testing")
	}
	if region := os.Getenv("AWS_REGION"); region != "us-east-1" {
		t.Skipf("`AWS_REGION` must be \"us-east-1\" to match the shared stream instance region, got %q", region)
	}
	acc.PreCheckBasic(t)
}

func configResourceWithFields(fields string) string {
	return fmt.Sprintf(`
	resource "mongodbatlas_inbound_vpc_peering_connection" "test" {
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
		projectID := rs.Primary.Attributes["project_id"]
		requesterAccountID := rs.Primary.Attributes["requester_account_id"]
		connectionID := rs.Primary.Attributes["id"]
		conn, err := inboundvpcpeeringconnection.FindConnection(context.Background(), acc.ConnV2().StreamsAPI, projectID, requesterAccountID, connectionID)
		if err != nil {
			return fmt.Errorf("error checking inbound VPC peering connection (%s:%s): %w", projectID, connectionID, err)
		}
		if conn == nil {
			return fmt.Errorf("inbound VPC peering connection (%s:%s) does not exist", projectID, connectionID)
		}
		return nil
	}
}

func checkDestroy(state *terraform.State) error {
	for _, rs := range state.RootModule().Resources {
		if rs.Type != resourceType {
			continue
		}
		projectID := rs.Primary.Attributes["project_id"]
		requesterAccountID := rs.Primary.Attributes["requester_account_id"]
		connectionID := rs.Primary.Attributes["id"]
		conn, err := inboundvpcpeeringconnection.FindConnection(context.Background(), acc.ConnV2().StreamsAPI, projectID, requesterAccountID, connectionID)
		if err != nil {
			return fmt.Errorf("error checking inbound VPC peering connection (%s:%s): %w", projectID, connectionID, err)
		}
		if conn != nil {
			return fmt.Errorf("inbound VPC peering connection (%s:%s) still exists", projectID, connectionID)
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
		return fmt.Sprintf("%s/%s/%s", rs.Primary.Attributes["project_id"], rs.Primary.Attributes["requester_account_id"], rs.Primary.Attributes["id"]), nil
	}
}
