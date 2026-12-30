package autogen_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/retrystrategy"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
)

type testCreateModel struct {
	Name      types.String `tfsdk:"name" apiname:"name"`
	StateName types.String `tfsdk:"state_name" apiname:"stateName" autogen:"omitjson"`
}

// sequenceAPI answers each GET with the next response of gets (repeating the last one) and records the call order.
type sequenceAPI struct {
	gets  []http.HandlerFunc
	calls []string
	mu    sync.Mutex
}

func (s *sequenceAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.calls = append(s.calls, r.Method)
	getCount := 0
	for _, call := range s.calls {
		if call == http.MethodGet {
			getCount++
		}
	}
	s.mu.Unlock()
	if r.Method != http.MethodGet {
		jsonResponse(http.StatusAccepted, "")(w, r)
		return
	}
	s.gets[min(getCount, len(s.gets))-1](w, r)
}

func testCreateRequest(t *testing.T, handler http.Handler) (autogen.HandleCreateReq, *resource.CreateResponse) {
	t.Helper()
	testSchema := schema.Schema{Attributes: map[string]schema.Attribute{
		"name":       schema.StringAttribute{Required: true},
		"state_name": schema.StringAttribute{Computed: true},
	}}
	resp := &resource.CreateResponse{
		State: tfsdk.State{
			Raw:    tftypes.NewValue(testSchema.Type().TerraformType(context.Background()), nil),
			Schema: testSchema,
		},
		Diagnostics: diag.Diagnostics{},
	}
	readParams := func(_ any) *config.APICallParams {
		return &config.APICallParams{RelativePath: "/api/test", Method: http.MethodGet}
	}
	return autogen.HandleCreateReq{
		Resp:       resp,
		Client:     testClient(t, handler),
		Plan:       &testCreateModel{Name: types.StringValue("item"), StateName: types.StringUnknown()},
		CallParams: &config.APICallParams{RelativePath: "/api/test:accept", Method: http.MethodPost},
		PreWait: &autogen.WaitReq{
			StateProperty: "stateName",
			PendingStates: []string{retrystrategy.RetryStrategyDeletedState, "DISCOVERING"},
			TargetStates:  []string{"READY"},
			Timeout:       10 * time.Second,
			CallParams:    readParams,
		},
		Wait: &autogen.WaitReq{
			StateProperty: "stateName",
			PendingStates: []string{"READY", "PROVISIONING"},
			TargetStates:  []string{"ACTIVE"},
			Timeout:       10 * time.Second,
			CallParams:    readParams,
		},
	}, resp
}

func TestHandleCreatePreWait(t *testing.T) {
	api := &sequenceAPI{gets: []http.HandlerFunc{
		atlasError(http.StatusNotFound, "not discovered yet"),
		jsonResponse(http.StatusOK, `{"name":"item","stateName":"DISCOVERING"}`),
		jsonResponse(http.StatusOK, `{"name":"item","stateName":"READY"}`),
		jsonResponse(http.StatusOK, `{"name":"item","stateName":"ACTIVE"}`),
	}}
	req, resp := testCreateRequest(t, api)
	autogen.HandleCreate(context.Background(), req)
	assertDiagsOK(t, &resp.Diagnostics)
	assert.Equal(t, []string{http.MethodGet, http.MethodGet, http.MethodGet, http.MethodPost, http.MethodGet}, api.calls,
		"create must be called once the pre-wait reaches the target state, then the wait polls")
	var model testCreateModel
	require.False(t, resp.State.Get(context.Background(), &model).HasError())
	assert.Equal(t, "ACTIVE", model.StateName.ValueString())
}

func TestHandleCreatePreWaitFailure(t *testing.T) {
	testCases := map[string]struct {
		get                 http.HandlerFunc
		expectedErrContains string
		timeout             time.Duration
	}{
		"timeout": {
			get:                 atlasError(http.StatusNotFound, "not discovered yet"),
			timeout:             time.Second,
			expectedErrContains: "timeout while waiting for state to become 'READY'",
		},
		"unexpected state": {
			get:                 jsonResponse(http.StatusOK, `{"name":"item","stateName":"REJECTED"}`),
			timeout:             10 * time.Second,
			expectedErrContains: `Operation failed with state "REJECTED"`,
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			api := &sequenceAPI{gets: []http.HandlerFunc{tc.get}}
			req, resp := testCreateRequest(t, api)
			req.PreWait.Timeout = tc.timeout
			autogen.HandleCreate(context.Background(), req)
			assertDiagError(t, &resp.Diagnostics, "Error waiting before create in Create", tc.expectedErrContains)
			assert.NotContains(t, api.calls, http.MethodPost, "create must not be called when the pre-wait fails")
		})
	}
}
