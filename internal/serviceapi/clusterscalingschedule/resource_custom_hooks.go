package clusterscalingschedule

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customtypes"
)

var (
	_ autogen.ResourceSchemaHook  = (*rs)(nil)
	_ autogen.PostReadAPICallHook = (*rs)(nil)
)

// ResourceSchema adds offline validation for stable contract constraints the generator does not
// emit (enum values and collection sizes). Without it, invalid values surface only as API errors
// after the dependent cluster is provisioned.
func (r *rs) ResourceSchema(ctx context.Context, s schema.Schema) schema.Schema {
	if schedule, ok := s.Attributes["schedule"].(schema.SingleNestedAttribute); ok {
		if typeAttr, ok := schedule.Attributes["type"].(schema.StringAttribute); ok {
			typeAttr.Validators = append(typeAttr.Validators, stringvalidator.OneOf("ONE_TIME", "WEEKLY"))
			schedule.Attributes["type"] = typeAttr
		}
		if daysAttr, ok := schedule.Attributes["days_of_week"].(schema.SetAttribute); ok {
			daysAttr.Validators = append(daysAttr.Validators,
				setvalidator.SizeBetween(1, 7),
				setvalidator.ValueStringsAre(stringvalidator.OneOf(
					"MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY",
				)),
			)
			schedule.Attributes["days_of_week"] = daysAttr
		}
		s.Attributes["schedule"] = schedule
	}
	if targets, ok := s.Attributes["targets"].(schema.ListNestedAttribute); ok {
		targets.Validators = append(targets.Validators, listvalidator.SizeBetween(1, 1))
		if options, ok := targets.NestedObject.Attributes["cloud_provider_options"].(schema.ListNestedAttribute); ok {
			options.Validators = append(options.Validators, listvalidator.SizeAtMost(1))
			if providerName, ok := options.NestedObject.Attributes["provider_name"].(schema.StringAttribute); ok {
				providerName.Validators = append(providerName.Validators, stringvalidator.OneOf("AWS", "GCP", "AZURE"))
				options.NestedObject.Attributes["provider_name"] = providerName
			}
			if ebsVolumeType, ok := options.NestedObject.Attributes["ebs_volume_type"].(schema.StringAttribute); ok {
				ebsVolumeType.Validators = append(ebsVolumeType.Validators, stringvalidator.OneOf("STANDARD", "PROVISIONED", "HIGH_PERFORMANCE"))
				options.NestedObject.Attributes["ebs_volume_type"] = ebsVolumeType
			}
			targets.NestedObject.Attributes["cloud_provider_options"] = options
		}
		s.Attributes["targets"] = targets
	}
	return s
}

// PostReadAPICall clears server-owned fields when the response omits them. statusReason is only
// populated for INVALID schedules and nextScheduledTime has no meaning once a schedule is
// EXPIRED or INVALID, while the shared decoder skips absent fields, so without this hook a
// transition (ACTIVE -> INVALID/EXPIRED) would keep stale values in state.
// The hook interface carries no ctx and the value constructor needs one only for reflection,
// so context.TODO() is used instead of the handler's request context.
func (r *rs) PostReadAPICall(req autogen.HandleReadReq, result autogen.APICallResult) autogen.APICallResult {
	if result.Err != nil {
		return result
	}
	model, ok := req.State.(*TFModel)
	if !ok {
		return result
	}
	model.StatusReason = customtypes.NewObjectValueNull[TFStatusReasonModel](context.TODO())
	model.NextScheduledTime = types.StringNull()
	return result
}
