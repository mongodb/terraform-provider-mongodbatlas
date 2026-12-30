package streaminboundvpcpeeringconnection

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
)

var _ autogen.ResourceSchemaHook = (*rs)(nil)

// AWS issues VPC and peering connection IDs with either 8 or 17 hexadecimal characters.
var formatValidators = map[string]struct {
	regex   *regexp.Regexp
	message string
}{
	"requester_account_id":      {regexp.MustCompile(`^\d{12}$`), "must be a 12-digit AWS account ID"},
	"requester_vpc_id":          {regexp.MustCompile(`^vpc-(?:[0-9a-f]{8}|[0-9a-f]{17})$`), "must be an AWS VPC ID in the format `vpc-...`"},
	"aws_peering_connection_id": {regexp.MustCompile(`^pcx-(?:[0-9a-f]{8}|[0-9a-f]{17})$`), "must be an AWS peering connection ID in the format `pcx-...`"},
}

// ResourceSchema validates the AWS ID formats at plan time. Without it a malformed value is only detected when
// create times out waiting for Atlas to discover a peering request that can never match.
func (r *rs) ResourceSchema(ctx context.Context, s schema.Schema) schema.Schema {
	for name, v := range formatValidators {
		attr, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			continue
		}
		attr.Validators = append(attr.Validators, stringvalidator.RegexMatches(v.regex, v.message))
		s.Attributes[name] = attr
	}
	return s
}
