package clusterscalingschedule

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customtypes"
)

var _ autogen.PostReadAPICallHook = (*rs)(nil)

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
