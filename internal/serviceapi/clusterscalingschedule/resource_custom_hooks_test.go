package clusterscalingschedule_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customtypes"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/clusterscalingschedule"
)

// TestResourceSchemaImmutableFields guards the ResourceSchema hook: schedules are immutable, so
// project_id, cluster_name, schedule, and targets must all force replacement. The hook's type
// assertions fail silently if generation renames or retypes an attribute, so this asserts the
// RequiresReplace plan modifiers survive schema generation.
func TestResourceSchemaImmutableFields(t *testing.T) {
	var resp resource.SchemaResponse
	clusterscalingschedule.Resource().Schema(context.Background(), resource.SchemaRequest{}, &resp)

	attrs := resp.Schema.Attributes
	projectID, ok := attrs["project_id"].(schema.StringAttribute)
	require.True(t, ok, "project_id not found or not a StringAttribute")
	assertRequiresReplace(t, "project_id", projectID.PlanModifiers)

	clusterName, ok := attrs["cluster_name"].(schema.StringAttribute)
	require.True(t, ok, "cluster_name not found or not a StringAttribute")
	assertRequiresReplace(t, "cluster_name", clusterName.PlanModifiers)

	schedule, ok := attrs["schedule"].(schema.SingleNestedAttribute)
	require.True(t, ok, "schedule not found or not a SingleNestedAttribute")
	assertRequiresReplace(t, "schedule", schedule.PlanModifiers)

	targets, ok := attrs["targets"].(schema.ListNestedAttribute)
	require.True(t, ok, "targets not found or not a ListNestedAttribute")
	assertRequiresReplace(t, "targets", targets.PlanModifiers)
}

// assertRequiresReplace fails when no plan modifier of the attribute is RequiresReplace, whose
// description mentions destroy-and-recreate.
func assertRequiresReplace[T interface {
	Description(ctx context.Context) string
}](t *testing.T, name string, mods []T) {
	t.Helper()
	for _, mod := range mods {
		if strings.Contains(mod.Description(context.Background()), "destroy and recreate") {
			return
		}
	}
	t.Errorf("attribute %q must have a RequiresReplace plan modifier (schedules are immutable)", name)
}

func TestPostReadAPICallClearsStaleServerFields(t *testing.T) {
	ctx := context.Background()
	hook, ok := clusterscalingschedule.Resource().(autogen.PostReadAPICallHook)
	require.True(t, ok, "resource must implement autogen.PostReadAPICallHook")

	newModelWithStaleValues := func() *clusterscalingschedule.TFModel {
		return &clusterscalingschedule.TFModel{
			NextScheduledTime: types.StringValue("2026-12-20T20:00:00Z"),
			StatusReason: customtypes.NewObjectValue[clusterscalingschedule.TFStatusReasonModel](ctx, &clusterscalingschedule.TFStatusReasonModel{
				Detail:    types.StringValue("some detail"),
				ErrorCode: types.StringValue("TARGET_OUTSIDE_AUTO_SCALING_BOUNDS"),
			}),
		}
	}

	t.Run("clears stale server fields on successful read", func(t *testing.T) {
		model := newModelWithStaleValues()
		hook.PostReadAPICall(autogen.HandleReadReq{State: model}, autogen.APICallResult{})
		assert.True(t, model.StatusReason.IsNull())
		assert.True(t, model.NextScheduledTime.IsNull())
	})

	t.Run("keeps server fields when the read failed", func(t *testing.T) {
		model := newModelWithStaleValues()
		hook.PostReadAPICall(autogen.HandleReadReq{State: model}, autogen.APICallResult{Err: fmt.Errorf("read error")})
		assert.False(t, model.StatusReason.IsNull())
		assert.False(t, model.NextScheduledTime.IsNull())
	})
}
