package clusterscalingschedule

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customtypes"
)

var (
	_ autogen.ResourceSchemaHook  = (*rs)(nil)
	_ autogen.PostReadAPICallHook = (*rs)(nil)
)

// ResourceSchema replaces the generated CreateOnly plan modifiers with RequiresReplace so that
// changing any descriptive attribute plans a replacement (delete and recreate), the documented
// lifecycle for immutable schedules, instead of a plan error.
func (r *rs) ResourceSchema(ctx context.Context, s schema.Schema) schema.Schema {
	if attr, ok := s.Attributes["project_id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = []planmodifier.String{stringplanmodifier.RequiresReplace()}
		s.Attributes["project_id"] = attr
	}
	if attr, ok := s.Attributes["cluster_name"].(schema.StringAttribute); ok {
		attr.PlanModifiers = []planmodifier.String{stringplanmodifier.RequiresReplace()}
		s.Attributes["cluster_name"] = attr
	}
	if attr, ok := s.Attributes["schedule"].(schema.SingleNestedAttribute); ok {
		attr.PlanModifiers = []planmodifier.Object{objectplanmodifier.RequiresReplace()}
		s.Attributes["schedule"] = attr
	}
	if attr, ok := s.Attributes["targets"].(schema.ListNestedAttribute); ok {
		attr.PlanModifiers = []planmodifier.List{listplanmodifier.RequiresReplace()}
		s.Attributes["targets"] = attr
	}
	return s
}

// PostReadAPICall clears server-owned fields the response omits: statusReason is only set for
// INVALID schedules and nextScheduledTime for pending ones, and the shared decoder would
// otherwise keep stale values across status transitions.
func (r *rs) PostReadAPICall(req autogen.HandleReadReq, result autogen.APICallResult) autogen.APICallResult {
	if result.Err != nil {
		return result
	}
	model, ok := req.State.(*TFModel)
	if !ok {
		return result
	}
	// The hook interface carries no ctx; the constructor needs one only for reflection.
	model.StatusReason = customtypes.NewObjectValueNull[TFStatusReasonModel](context.TODO())
	model.NextScheduledTime = types.StringNull()
	return result
}
