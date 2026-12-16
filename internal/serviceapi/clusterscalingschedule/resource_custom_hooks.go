package clusterscalingschedule

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customtypes"
)

var _ autogen.PostReadAPICallHook = (*rs)(nil)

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
