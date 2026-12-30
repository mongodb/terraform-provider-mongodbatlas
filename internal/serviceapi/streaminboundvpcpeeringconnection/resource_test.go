package streaminboundvpcpeeringconnection_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/constant"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

const (
	resourceType         = "mongodbatlas_stream_inbound_vpc_peering_connection"
	resourceName         = resourceType + ".test"
	pluralDataSourceName = "data.mongodbatlas_stream_inbound_vpc_peering_connections.test"
	cloudStatusActive    = "active"
)

// The test pins one region for the cluster, the stream workspace and the requester VPC: VPC peering is
// regional and Atlas only scans for peering requests in regions with a stream workspace. The workspace
// uses the city-based streams region name for the same AWS region.
const (
	awsRegion       = "us-east-1"
	atlasRegion     = constant.UsEast1
	workspaceRegion = "VIRGINIA_USA"
)

// TestAccStreamRSInboundVpcPeeringConnection_basic creates the AWS peering request and the Atlas
// resource in one apply, so create covers the pre-wait for the Atlas scan that discovers the request.
func TestAccStreamRSInboundVpcPeeringConnection_basic(t *testing.T) {
	var (
		// The cluster provisions the Atlas network container (VPC) that the peering request
		// targets; creating a stream workspace does not create it. The workspace is still
		// required because Atlas only runs the periodic scan that discovers the AWS peering
		// request in regions where a workspace exists.
		clusterInfo = acc.GetClusterInfo(t, &acc.ClusterRequest{
			ReplicationSpecs: []acc.ReplicationSpecRequest{{Region: atlasRegion}},
		})
		projectID     = clusterInfo.ProjectID
		workspaceName = acc.RandomStreamInstanceName()
		config        = configInboundVpcPeeringConnection(&clusterInfo, projectID, workspaceName)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		ExternalProviders:        acc.ExternalProvidersOnlyAWS(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttrPair(resourceName, "aws_peering_connection_id", "aws_vpc_peering_connection.test", "id"),
					resource.TestCheckResourceAttr(resourceName, "project_id", projectID),
					resource.TestCheckResourceAttrPair(resourceName, "requester_account_id", "data.aws_caller_identity.current", "account_id"),
					resource.TestCheckResourceAttrPair(resourceName, "requester_vpc_id", "aws_vpc.requester", "id"),
					resource.TestCheckResourceAttr(resourceName, "cloud_status", cloudStatusActive),
					resource.TestCheckResourceAttr(resourceName, "local_status", "ACTIVE"),
					resource.TestCheckResourceAttrPair(resourceName, "accepter_vpc_id", "data.mongodbatlas_stream_account_details.test", "vpc_id"),
					resource.TestCheckResourceAttrSet(resourceName, "accepter_account_id"),
					resource.TestCheckResourceAttrSet(resourceName, "accepter_cidr"),
					resource.TestCheckResourceAttrPair(resourceName, "requester_cidr", "aws_vpc.requester", "cidr_block"),
					resource.TestCheckTypeSetElemAttrPair(pluralDataSourceName, "results.*.aws_peering_connection_id", resourceName, "aws_peering_connection_id"),
					resource.TestCheckTypeSetElemAttrPair(pluralDataSourceName, "results.*.requester_vpc_id", "aws_vpc.requester", "id"),
				),
			},
			acc.TestStepCheckEmptyPlan(config),
			{
				ResourceName:                         resourceName,
				ImportStateIdFunc:                    importStateIDFunc(resourceName),
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "aws_peering_connection_id",
				ImportStateVerifyIgnore:              []string{"delete_on_create_timeout"},
			},
		},
	})
}

// configInboundVpcPeeringConnection builds the full inbound peering flow: the Atlas cluster that
// provisions the network container (VPC), the stream workspace that makes Atlas run the scan, the
// Atlas-side account details, the requester AWS VPC and its peering request (the account is derived
// from the AWS credentials), the resource that accepts it, and the plural data source.
func configInboundVpcPeeringConnection(clusterInfo *acc.ClusterInfo, projectID, workspaceName string) string {
	return clusterInfo.TerraformStr + fmt.Sprintf(`
	provider "aws" {
		region = %[6]q
		%[7]s
	}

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

	# The CIDR must not overlap the Atlas VPC of the cluster (192.168.248.0/21 by default).
	resource "aws_vpc" "requester" {
		cidr_block = "10.0.0.0/16"
	}

	resource "aws_vpc_peering_connection" "test" {
		vpc_id        = aws_vpc.requester.id
		peer_owner_id = data.mongodbatlas_stream_account_details.test.aws_account_id
		peer_vpc_id   = data.mongodbatlas_stream_account_details.test.vpc_id
		auto_accept   = false
	}

	resource "mongodbatlas_stream_inbound_vpc_peering_connection" "test" {
		project_id                = %[1]q
		requester_account_id      = data.aws_caller_identity.current.account_id
		requester_vpc_id          = aws_vpc.requester.id
		aws_peering_connection_id = aws_vpc_peering_connection.test.id

		# Depending on the cluster ensures the connection is deleted before the Atlas
		# network container is destroyed.
		depends_on = [%[5]s]
	}

	data "mongodbatlas_stream_inbound_vpc_peering_connections" "test" {
		project_id           = %[1]q
		requester_account_id = data.aws_caller_identity.current.account_id

		depends_on = [mongodbatlas_stream_inbound_vpc_peering_connection.test]
	}
	`, projectID, workspaceName, workspaceRegion, atlasRegion, clusterInfo.ResourceName, awsRegion, acc.ConfigDefaultTags())
}

func checkExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		conn, err := findConnection(rs)
		if err != nil {
			return err
		}
		if conn == nil {
			return fmt.Errorf("inbound VPC peering connection (%s) does not exist", idAttributes(rs))
		}
		return nil
	}
}

func checkDestroy(state *terraform.State) error {
	for _, rs := range state.RootModule().Resources {
		switch rs.Type {
		case resourceType:
			conn, err := findConnection(rs)
			if err != nil {
				return err
			}
			if conn != nil {
				return fmt.Errorf("inbound VPC peering connection (%s) still exists", idAttributes(rs))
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

// findConnection lists the connections of the requester account and returns the one whose name is the
// AWS peering connection ID, or nil when it is absent. A 404 means the project is gone, so the connection is too.
func findConnection(rs *terraform.ResourceState) (*admin.VPCPeeringConnection, error) {
	attrs := rs.Primary.Attributes
	const itemsPerPage = 100
	for pageNum := 1; ; pageNum++ {
		page, resp, err := acc.ConnV2().StreamsAPI.ListVpcPeeringConnections(context.Background(), attrs["project_id"]).
			RequesterAccountId(attrs["requester_account_id"]).ItemsPerPage(itemsPerPage).PageNum(pageNum).Execute()
		if err != nil {
			if resp != nil && resp.StatusCode == http.StatusNotFound {
				return nil, nil
			}
			return nil, fmt.Errorf("error listing inbound VPC peering connections (%s): %w", idAttributes(rs), err)
		}
		results := page.GetResults()
		for i := range results {
			if results[i].GetName() == attrs["aws_peering_connection_id"] {
				return &results[i], nil
			}
		}
		if len(results) < itemsPerPage {
			return nil, nil
		}
	}
}

func idAttributes(rs *terraform.ResourceState) string {
	attrs := rs.Primary.Attributes
	return fmt.Sprintf("%s/%s/%s", attrs["project_id"], attrs["requester_account_id"], attrs["aws_peering_connection_id"])
}

func importStateIDFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}
		return idAttributes(rs), nil
	}
}
