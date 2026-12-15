package clusterscalingschedule_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customtypes"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/clusterscalingschedule"
)

func TestPostReadAPICallClearsStatusReason(t *testing.T) {
	ctx := context.Background()
	hook, ok := clusterscalingschedule.Resource().(autogen.PostReadAPICallHook)
	require.True(t, ok, "resource must implement autogen.PostReadAPICallHook")

	newModelWithStatusReason := func() *clusterscalingschedule.TFModel {
		return &clusterscalingschedule.TFModel{
			StatusReason: customtypes.NewObjectValue[clusterscalingschedule.TFStatusReasonModel](ctx, &clusterscalingschedule.TFStatusReasonModel{
				Detail:    types.StringValue("some detail"),
				ErrorCode: types.StringValue("TARGET_OUTSIDE_AUTO_SCALING_BOUNDS"),
			}),
		}
	}

	t.Run("clears status reason on successful read", func(t *testing.T) {
		model := newModelWithStatusReason()
		hook.PostReadAPICall(autogen.HandleReadReq{State: model}, autogen.APICallResult{})
		assert.True(t, model.StatusReason.IsNull())
	})

	t.Run("keeps status reason when the read failed", func(t *testing.T) {
		model := newModelWithStatusReason()
		hook.PostReadAPICall(autogen.HandleReadReq{State: model}, autogen.APICallResult{Err: fmt.Errorf("read error")})
		assert.False(t, model.StatusReason.IsNull())
	})
}
