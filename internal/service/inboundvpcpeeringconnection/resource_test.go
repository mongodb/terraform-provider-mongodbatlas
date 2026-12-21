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
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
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
		projectID          = acc.ProjectIDExecution(t)
		requesterAccountID = os.Getenv("AWS_ACCOUNT_ID")
		requesterVpcID     = os.Getenv("AWS_VPC_ID")
		atlasRegion        = conversion.AWSRegionToMongoDBRegion(os.Getenv("AWS_REGION"))
	)

	// Tests include testing of the plural data source and so cannot be run in parallel.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckPeeringEnvAWS(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		ExternalProviders:        acc.ExternalProvidersOnlyAWS(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configInboundVpcPeeringConnection(projectID, requesterAccountID, requesterVpcID, atlasRegion),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttr(resourceName, "requester_account_id", requesterAccountID),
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
						"requester_account_id": knownvalue.StringExact(requesterAccountID),
						"cloud_status":         knownvalue.StringExact(inboundvpcpeeringconnection.CloudStatusActive),
						"accepter_vpc_id":      knownvalue.NotNull(),
					}),
				},
			},
			acc.TestStepCheckEmptyPlan(configInboundVpcPeeringConnection(projectID, requesterAccountID, requesterVpcID, atlasRegion)),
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
// account details, the customer-side AWS peering request, the resource that accepts it,
// and the plural data source.
func configInboundVpcPeeringConnection(projectID, requesterAccountID, requesterVpcID, atlasRegion string) string {
	return acc.ConfigAWSProviderWithTags() + fmt.Sprintf(`
	data "mongodbatlas_stream_account_details" "test" {
		project_id     = %[1]q
		cloud_provider = "aws"
		region_name    = %[4]q
	}

	resource "aws_vpc_peering_connection" "test" {
		vpc_id        = %[3]q
		peer_owner_id = data.mongodbatlas_stream_account_details.test.aws_account_id
		peer_vpc_id   = data.mongodbatlas_stream_account_details.test.vpc_id
		auto_accept   = false
	}

	resource "mongodbatlas_inbound_vpc_peering_connection" "test" {
		project_id           = %[1]q
		requester_account_id = %[2]q
		requester_vpc_id     = %[3]q

		depends_on = [aws_vpc_peering_connection.test]
	}

	data "mongodbatlas_inbound_vpc_peering_connections" "test" {
		project_id           = %[1]q
		requester_account_id = %[2]q

		depends_on = [mongodbatlas_inbound_vpc_peering_connection.test]
	}
	`, projectID, requesterAccountID, requesterVpcID, atlasRegion)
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
