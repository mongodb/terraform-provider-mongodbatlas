package autogen_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customtypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type woHeader struct {
	Name      types.String `tfsdk:"name"`
	Value     types.String `tfsdk:"value" autogen:"sensitive"`
	ValueWo   types.String `tfsdk:"value_wo" apiname:"value" autogen:"writeonly"`
	WoVersion types.Int64  `tfsdk:"wo_version" autogen:"omitjson"`
}

type woModel struct {
	Headers customtypes.NestedListValue[woHeader] `tfsdk:"headers"`
}

func woModelOf(ctx context.Context, headers ...woHeader) *woModel {
	return &woModel{Headers: customtypes.NewNestedListValue[woHeader](ctx, headers)}
}

func woHeaderOf(name, valueWo string, version int64) woHeader {
	wo := types.StringNull()
	if valueWo != "" {
		wo = types.StringValue(valueWo)
	}
	return woHeader{Name: types.StringValue(name), Value: types.StringNull(), ValueWo: wo, WoVersion: types.Int64Value(version)}
}

// TestWriteOnlyListLifecycle covers a secret inside a list element: config -> request body -> response -> state.
func TestWriteOnlyListLifecycle(t *testing.T) {
	ctx := context.Background()
	// Terraform nulls write-only values in the plan; config keeps them. Element 0 was inserted at the front.
	plan := woModelOf(ctx, woHeaderOf("new", "", 1), woHeaderOf("old", "", 3))
	cfg := woModelOf(ctx, woHeaderOf("new", "secret-new", 1), woHeaderOf("old", "secret-old", 3))

	require.NoError(t, autogen.CopyWriteOnlyFromConfig(plan, cfg))
	body, err := autogen.Marshal(plan, true)
	require.NoError(t, err)
	assert.JSONEq(t, `{"headers":[{"name":"new","value":"secret-new"},{"name":"old","value":"secret-old"}]}`, string(body))

	// The API returns header names only, in request order.
	require.NoError(t, autogen.Unmarshal([]byte(`{"headers":[{"name":"new"},{"name":"old"}]}`), plan))
	require.NoError(t, autogen.NullWriteOnly(plan))

	got := headersOf(t, plan)
	want := []woHeader{woHeaderOf("new", "", 1), woHeaderOf("old", "", 3)}
	assert.Equal(t, want, got, "versions survive by index and no secret reaches state")
}

// TestWriteOnlyUnmarshalSkipsRedacted covers an API that returns a redacted value under the same key.
func TestWriteOnlyUnmarshalSkipsRedacted(t *testing.T) {
	ctx := context.Background()
	model := woModelOf(ctx, woHeaderOf("h", "", 1))
	require.NoError(t, autogen.Unmarshal([]byte(`{"headers":[{"name":"h","value":"****cret"}]}`), model))
	got := headersOf(t, model)
	assert.True(t, got[0].ValueWo.IsNull(), "write-only field must stay null")
}

func headersOf(t *testing.T, model *woModel) []woHeader {
	t.Helper()
	ptr, diags := model.Headers.SlicePtrAsAny(context.Background())
	require.False(t, diags.HasError())
	return *ptr.(*[]woHeader)
}
