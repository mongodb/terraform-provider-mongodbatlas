package privatelinkendpoint_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/mig"
)

func TestMigPrivateLinkEndpoint_basicAWS(t *testing.T) {
	// Different region to avoid project conflicts.
	// Imports with the local provider in both ID formats and compares with the state written by the last released version.
	mig.CreateAndRunTestWithImportVerify(t, basicAWSTestCase(t, "us-west-2", false), resourceName,
		importStateIDFunc(resourceName), legacyImportStateIDFunc(resourceName))
}

func legacyImportStateIDFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}
		ids := conversion.DecodeStateID(rs.Primary.ID)
		return fmt.Sprintf("%s-%s-%s-%s", ids["project_id"], ids["private_link_id"], ids["provider_name"], ids["region"]), nil
	}
}
