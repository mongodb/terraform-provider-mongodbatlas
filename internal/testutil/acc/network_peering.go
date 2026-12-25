package acc

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
)

func CheckDestroyNetworkPeering(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "mongodbatlas_network_peering" {
			continue
		}
		ids := conversion.DecodeStateID(rs.Primary.ID)
		_, _, err := ConnV2().NetworkPeeringAPI.GetGroupPeer(context.Background(), ids["project_id"], ids["peer_id"]).Execute()
		if err == nil {
			return fmt.Errorf("peer (%s) still exists", ids["peer_id"])
		}
	}
	return nil
}
