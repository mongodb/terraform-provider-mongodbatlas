package acc

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
)

func CheckDestroyTeam(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "mongodbatlas_team" {
			continue
		}
		ids := conversion.DecodeStateID(rs.Primary.ID)
		orgID := ids["org_id"]
		id := ids["id"]

		// Try to find the team
		_, _, err := ConnV2().TeamsAPI.GetOrgTeam(context.Background(), orgID, id).Execute()
		if err == nil {
			return fmt.Errorf("team (%s) still exists", id)
		}
	}

	return nil
}
