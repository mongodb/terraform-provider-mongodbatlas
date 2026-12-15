package clusterscalingschedule

import (
	"context"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customtypes"
)

var _ autogen.PostReadAPICallHook = &rs{}

// PostReadAPICall clears statusReason when the response omits it. statusReason is only
// populated for INVALID schedules, and the shared decoder skips absent fields, so without
// this hook a recovered schedule (INVALID -> ACTIVE) would keep stale validation details in state.
// The hook interface carries no ctx and the value constructor needs one only for reflection,
// so context.TODO() is used instead of the handler's request context.
func (r *rs) PostReadAPICall(req autogen.HandleReadReq, result autogen.APICallResult) autogen.APICallResult {
	if result.Err == nil {
		req.State.(*TFModel).StatusReason = customtypes.NewObjectValueNull[TFStatusReasonModel](context.TODO())
	}
	return result
}
