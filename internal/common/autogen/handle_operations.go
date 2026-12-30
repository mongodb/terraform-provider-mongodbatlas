package autogen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/cleanup"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/dsschema"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/retrystrategy"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/validate"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
)

const (
	errBuildingAPIRequest    = "building API request"
	errCallingAPI            = "calling API"
	errUnmarshallingResponse = "unmarshalling API response"
	errResolvingResponse     = "resolving API response"
	errWaitingForChanges     = "waiting for changes"
	errWaitingBeforeCreate   = "waiting before create"
	opCreate                 = "Create"
	opRead                   = "Read"
	opUpdate                 = "Update"
	opDelete                 = "Delete"
)

type WaitReq struct {
	CallParams               func(model any) *config.APICallParams
	ListItem                 func(model any) *ListItemReq // set when the read selects an item of an array in the response
	FormatID                 func(model any) string
	StateProperty            string
	ErrorDescriptionProperty string              // camelCase JSON key in the API response body, e.g. "errorMessage"
	FailureConditions        map[string][]string // camelCase JSON key to values that fail the wait immediately, checked before StateProperty
	PendingStates            []string
	TargetStates             []string
	Timeout                  time.Duration
	MinTimeoutSeconds        int
	DelaySeconds             int
}
type HandleCreateReq struct {
	Hooks                 any
	Resp                  *resource.CreateResponse
	Client                *config.MongoDBClient
	Plan                  any
	CallParams            *config.APICallParams
	DeleteReq             func(model any) *HandleDeleteReq
	Wait                  *WaitReq
	PreWait               *WaitReq // waits with the read operation before the create call; shares the create timeout with Wait
	DeleteOnCreateTimeout bool
}

func HandleCreate(ctx context.Context, req HandleCreateReq) {
	d := &req.Resp.Diagnostics
	bodyReq, err := Marshal(req.Plan, false)
	if err != nil {
		addError(d, opCreate, errBuildingAPIRequest, err)
		return
	}
	if req.PreWait != nil {
		start := time.Now()
		if _, err := waitForChanges(ctx, req.PreWait, req.Client, req.Plan, req.Hooks); err != nil {
			addError(d, opCreate, errWaitingBeforeCreate, err)
			return
		}
		req.Wait = withRemainingTimeout(req.Wait, time.Since(start))
	}

	callResult := callCreateWithHooks(ctx, req.Client, *req.CallParams, bodyReq, req.Hooks)
	if callResult.Err != nil {
		addError(d, opCreate, errCallingAPI, callResult.Err)
		return
	}

	// Use the plan as the base model to set the response state
	if err := Unmarshal(callResult.Body, req.Plan); err != nil {
		addError(d, opCreate, errUnmarshallingResponse, err)
		return
	}
	if err := ResolveUnknowns(req.Plan); err != nil {
		addError(d, opCreate, errResolvingResponse, err)
		return
	}

	errWait := handleWaitCreateUpdate(ctx, req.Wait, req.Client, req.Plan, req.Hooks)
	if req.DeleteReq != nil {
		// Handle timeout with cleanup if delete_on_create_timeout is enabled.
		errWait = cleanup.HandleCreateTimeout(req.DeleteOnCreateTimeout, errWait, func(ctxCleanup context.Context) error {
			deleteReq := req.DeleteReq(req.Plan)
			return callDelete(ctxCleanup, deleteReq)
		})
	}
	if errWait != nil {
		addError(d, opCreate, errWaitingForChanges, errWait)
		return
	}
	req.Resp.Diagnostics.Append(req.Resp.State.Set(ctx, req.Plan)...)
}

type HandleReadReq struct {
	Hooks      any
	State      any // either req.State or req.Config is passed depending on whether the read is for a resource or a data source
	RespState  *tfsdk.State
	Client     *config.MongoDBClient
	CallParams *config.APICallParams
	RespDiags  *diag.Diagnostics
	ListItem   *ListItemReq // set when the read selects an item of an array in the response
}

// HandleRead handles the read operation for a resource.
func HandleRead(ctx context.Context, req HandleReadReq) {
	handleReadCore(
		ctx,
		req,
		func() { req.RespState.RemoveResource(ctx) }, // Resource: silently remove from state
	)
}

// HandleDataSourceRead handles the read operation for a data source.
func HandleDataSourceRead(ctx context.Context, req HandleReadReq) {
	handleReadCore(
		ctx,
		req,
		func() { req.RespDiags.AddError("Resource not found", "The requested resource does not exist") }, // Data source: return error
	)
}

// handleReadCore contains the shared read logic for both resources and data sources.
// The onNotFound callback handles the not-found scenario differently:
//   - Resource: silently removes from state (standard Terraform refresh behavior)
//   - Data source: returns an error (resource must exist)
func handleReadCore(
	ctx context.Context,
	req HandleReadReq,
	onNotFound func(),
) {
	callResult := callReadWithHooks(ctx, req.Client, *req.CallParams, req, req.Hooks)
	if notFound(callResult) {
		onNotFound()
		return
	}
	if callResult.Err != nil {
		addError(req.RespDiags, opRead, errCallingAPI, callResult.Err)
		return
	}

	// Use the current state as the base model to set the response state
	if err := Unmarshal(callResult.Body, req.State); err != nil {
		addError(req.RespDiags, opRead, errUnmarshallingResponse, err)
		return
	}
	if err := ResolveUnknowns(req.State); err != nil {
		addError(req.RespDiags, opRead, errResolvingResponse, err)
		return
	}
	req.RespDiags.Append(req.RespState.Set(ctx, req.State)...)
}

// HandleDataSourceReadList handles the read operation for a plural data source (list) with automatic pagination.
func HandleDataSourceReadList(ctx context.Context, req HandleReadReq) {
	var lastResp *http.Response
	// Fetch all pages using dsschema.AllPages
	allResults, err := dsschema.AllPages(ctx, func(ctx context.Context, pageNum int) (dsschema.PaginateResponse[json.RawMessage], *http.Response, error) {
		// Build API call params with pagination query parameters
		paginatedParams := config.APICallParams{
			VersionHeader: req.CallParams.VersionHeader,
			RelativePath:  req.CallParams.RelativePath,
			PathParams:    req.CallParams.PathParams,
			QueryParams:   WithPageNum(req.CallParams.QueryParams, pageNum),
			Method:        req.CallParams.Method,
		}
		callResult := callReadWithHooksWithOptions(ctx, req.Client, paginatedParams, req, req.Hooks)
		// Err covers every failure including not-found, as UntypedAPICall returns an error for any status >= 300.
		// An ok response with an empty body is parsed below as a page without results.
		if callResult.Err != nil {
			return nil, callResult.Resp, callResult.Err
		}
		lastResp = callResult.Resp

		// Parse response to extract results and pagination info
		var pageResp paginatedAPIResponse
		if err := json.Unmarshal(callResult.Body, &pageResp); err != nil {
			return nil, callResult.Resp, err
		}

		return &pageResp, callResult.Resp, nil
	})

	if err != nil {
		addError(req.RespDiags, opRead, errCallingAPI, err)
		return
	}

	// Reconstruct full response with all results
	fullResponse := map[string]any{
		"results": allResults,
	}
	fullResponseBytes, err := json.Marshal(fullResponse)
	if err != nil {
		addError(req.RespDiags, opRead, errUnmarshallingResponse, err)
		return
	}
	if postReadListHook, ok := req.Hooks.(PostReadAggregatedListAPICallHook); ok {
		callResult := postReadListHook.PostReadAggregatedListAPICall(req, APICallResult{
			Body: fullResponseBytes,
			Resp: lastResp,
		})
		if callResult.Err != nil {
			addError(req.RespDiags, opRead, errCallingAPI, callResult.Err)
			return
		}
		fullResponseBytes = callResult.Body
	}

	// Unmarshal into the model
	if err := Unmarshal(fullResponseBytes, req.State); err != nil {
		addError(req.RespDiags, opRead, errUnmarshallingResponse, err)
		return
	}
	if err := ResolveUnknowns(req.State); err != nil {
		addError(req.RespDiags, opRead, errResolvingResponse, err)
		return
	}

	req.RespDiags.Append(req.RespState.Set(ctx, req.State)...)
}

// paginatedAPIResponse wraps raw API response to implement dsschema.PaginateResponse interface
type paginatedAPIResponse struct {
	Results    []json.RawMessage `json:"results"`
	TotalCount int               `json:"totalCount"`
}

func (p *paginatedAPIResponse) GetResults() []json.RawMessage {
	return p.Results
}

func (p *paginatedAPIResponse) GetTotalCount() int {
	return p.TotalCount
}

type HandleUpdateReq struct {
	Hooks      any
	Resp       *resource.UpdateResponse
	Client     *config.MongoDBClient
	Plan       any
	CallParams *config.APICallParams
	Wait       *WaitReq
}

func HandleUpdate(ctx context.Context, req HandleUpdateReq) {
	d := &req.Resp.Diagnostics
	bodyReq, err := Marshal(req.Plan, true)
	if err != nil {
		addError(d, opUpdate, errBuildingAPIRequest, err)
		return
	}
	callResult := callUpdateWithHooks(ctx, req.Client, *req.CallParams, bodyReq, req.Hooks)
	if callResult.Err != nil {
		addError(d, opUpdate, errCallingAPI, callResult.Err)
		return
	}

	// Use the plan as the base model to set the response state
	if err := Unmarshal(callResult.Body, req.Plan); err != nil {
		addError(d, opUpdate, errUnmarshallingResponse, err)
		return
	}
	if err := ResolveUnknowns(req.Plan); err != nil {
		addError(d, opUpdate, errResolvingResponse, err)
		return
	}
	if err := handleWaitCreateUpdate(ctx, req.Wait, req.Client, req.Plan, req.Hooks); err != nil {
		addError(d, opUpdate, errWaitingForChanges, err)
		return
	}
	req.Resp.Diagnostics.Append(req.Resp.State.Set(ctx, req.Plan)...)
}

type HandleDeleteReq struct {
	Hooks             any
	Diags             *diag.Diagnostics
	Client            *config.MongoDBClient
	State             any
	CallParams        *config.APICallParams
	Wait              *WaitReq
	StaticRequestBody string
	ResetsToDefaults  bool
}

func HandleDelete(ctx context.Context, req HandleDeleteReq) {
	if err := callDelete(ctx, &req); err != nil {
		addError(req.Diags, opDelete, errCallingAPI, err)
		return
	}
	if errWait := handleWaitDelete(ctx, req.Wait, req.Client, req.State, req.Hooks); errWait != nil {
		addError(req.Diags, opDelete, errWaitingForChanges, errWait)
		return
	}
	if req.ResetsToDefaults {
		req.Diags.AddWarning("Delete resets resource to default settings", "This resource does not perform a true delete. Instead, the delete operation resets the resource configuration to its default values.")
	}
}

// withRemainingTimeout returns a copy of wait with elapsed subtracted from its timeout, so a pre-wait and wait
// share one timeout. The remaining timeout is at least one second so the wait still polls once.
func withRemainingTimeout(wait *WaitReq, elapsed time.Duration) *WaitReq {
	if wait == nil {
		return nil
	}
	remaining := *wait
	remaining.Timeout = max(wait.Timeout-elapsed, time.Second)
	return &remaining
}

// handleWaitCreateUpdate waits until a long-running operation is done if needed.
// It also updates the model with the latest JSON response from the API.
func handleWaitCreateUpdate(ctx context.Context, wait *WaitReq, client *config.MongoDBClient, model, hooks any) error {
	if wait == nil {
		return nil
	}
	bodyResp, err := waitForChanges(ctx, wait, client, model, hooks)
	if err != nil || IsEmptyJSON(bodyResp) {
		return err
	}
	if err := Unmarshal(bodyResp, model); err != nil {
		return err
	}
	return ResolveUnknowns(model)
}

// handleWaitDelete waits until a long-running operation to delete a resource if neeed.
func handleWaitDelete(ctx context.Context, wait *WaitReq, client *config.MongoDBClient, model, hooks any) error {
	if wait == nil {
		return nil
	}
	if _, err := waitForChanges(ctx, wait, client, model, hooks); err != nil {
		return err
	}
	return nil
}

func addError(d *diag.Diagnostics, opName, errSummary string, err error) {
	d.AddError(fmt.Sprintf("Error %s in %s", errSummary, opName), err.Error())
}

type APICallResult struct {
	Err  error
	Resp *http.Response
	Body []byte
}

// callAPI makes a request to the API with the given request body and returns the response body.
// It is used for POST, PUT, PATCH and DELETE with static content.
func callAPI(ctx context.Context, client *config.MongoDBClient, callParams config.APICallParams, bodyReq []byte) APICallResult {
	apiResp, err := client.UntypedAPICall(ctx, callParams, bodyReq)
	if err != nil {
		return APICallResult{Body: nil, Resp: apiResp, Err: err}
	}
	bodyResp, err := io.ReadAll(apiResp.Body)
	apiResp.Body.Close()
	if err != nil {
		return APICallResult{Body: nil, Resp: apiResp, Err: err}
	}
	return APICallResult{Body: bodyResp, Resp: apiResp}
}

// callAPIWithoutBody makes a request to the API without a request body and returns the response body.
// It is used for GET or DELETE requests where no request body is required.
func callAPIWithoutBody(ctx context.Context, client *config.MongoDBClient, callParams config.APICallParams) APICallResult {
	return callAPI(ctx, client, callParams, nil)
}

// callDelete makes a DELETE request to the API, supporting both requests with and without a body.
// Returns nil if the resource is not found (already deleted).
func callDelete(ctx context.Context, req *HandleDeleteReq) error {
	callResult := callDeleteWithHooks(ctx, req.Client, *req.CallParams, req, req.Hooks)
	if notFound(callResult) { // Resource is already deleted, don't fail.
		return nil
	}
	return callResult.Err
}

// waitForChanges waits until a long-running operation is done.
// It returns the latest JSON response from the API so it can be used to update the response state.
func waitForChanges(ctx context.Context, wait *WaitReq, client *config.MongoDBClient, model, hooks any) ([]byte, error) {
	if len(wait.TargetStates) == 0 {
		return nil, fmt.Errorf("wait must have at least one target state, pending states: %v", wait.PendingStates)
	}
	stateConf := retry.StateChangeConf{
		Target:     wait.TargetStates,
		Pending:    wait.PendingStates,
		Timeout:    wait.Timeout,
		MinTimeout: time.Duration(wait.MinTimeoutSeconds) * time.Second,
		Delay:      time.Duration(wait.DelaySeconds) * time.Second,
		Refresh:    refreshFunc(ctx, wait, client, model, hooks),
	}
	bodyResp, err := stateConf.WaitForStateContext(ctx)
	if err != nil {
		if _, ok := errors.AsType[*retry.TimeoutError](err); ok {
			// WaitForStateContext returns a bare *retry.TimeoutError on timeout.
			// refreshFunc never sees that: a pending poll must return err == nil.
			// Wrap here for the id prefix; keep TimeoutError in the chain (delete_on_create_timeout).
			return nil, DefaultFormatWaitFailure(wait, WaitFailure{
				Model:      model,
				TimeoutErr: err,
			})
		}
		return nil, err
	}
	if bodyResp == nil {
		return nil, nil
	}
	return bodyResp.([]byte), nil
}

// refreshFunc retries until a target state or error happens.
// It uses a special state value of "DELETED" when the API returns 404 or a hook signals ErrNotFound.
func refreshFunc(ctx context.Context, wait *WaitReq, client *config.MongoDBClient, model, hooks any) retry.StateRefreshFunc {
	return func() (result any, state string, err error) {
		callParams := wait.CallParams(model)
		var listItem *ListItemReq
		if wait.ListItem != nil {
			listItem = wait.ListItem(model)
		}
		callResult := callReadWithHooks(ctx, client, *callParams, HandleReadReq{
			Client:     client,
			State:      model,
			CallParams: callParams,
			ListItem:   listItem,
		}, hooks)
		if notFound(callResult) {
			// if "artificial" states continue to grow we can evaluate using a prefix to clearly separate states coming from API and those defined by refreshFunc
			return waitRefreshResult(wait, model, emptyJSON, retrystrategy.RetryStrategyDeletedState, nil)
		}
		if callResult.Err != nil {
			return nil, "", callResult.Err
		}
		var objJSON map[string]any
		if err := Decode(callResult.Body, &objJSON); err != nil {
			return nil, "", err
		}
		if err := checkFailureConditions(wait, model, objJSON); err != nil {
			return nil, "", err
		}
		stateValAny, found := objJSON[wait.StateProperty]
		if !found {
			return nil, "", fmt.Errorf("wait state attribute not found: %s", wait.StateProperty)
		}
		stateValStr, ok := stateValAny.(string)
		if !ok {
			return nil, "", fmt.Errorf("wait state attribute value is not a string, attribute name: %s, value: %s", wait.StateProperty, stateValAny)
		}
		return waitRefreshResult(wait, model, callResult.Body, stateValStr, objJSON)
	}
}

// waitRefreshResult continues on pending/target states (including not-found mapped to DELETED).
// Any other state returns DefaultFormatWaitFailure: named id, state/target, then API errorMessage when present. Avoids SDK UnexpectedStateError (`%!s(<nil>)`).
func waitRefreshResult(wait *WaitReq, model any, body []byte, stateValStr string, objJSON map[string]any) (result any, state string, err error) {
	if IsWaitContinueState(wait.PendingStates, wait.TargetStates, stateValStr) {
		return body, stateValStr, nil
	}
	return nil, "", DefaultFormatWaitFailure(wait, WaitFailure{
		LastJSON:  objJSON,
		Model:     model,
		LastState: stateValStr,
	})
}

// ErrNotFound can be returned (wrapped) by custom hooks to signal that the resource does not exist
// when the API cannot express it as an HTTP 404. Examples: reads implemented as a LIST call where
// the hook searches for the element (service account secrets), or APIs that return an ok status code
// with an empty JSON body for missing resources (search deployment).
var ErrNotFound = errors.New("resource not found")

// notFound returns true if the API result indicates the resource does not exist, either because
// the API responded with an HTTP 404 or because a hook signaled it via ErrNotFound.
func notFound(callResult APICallResult) bool {
	return validate.StatusNotFound(callResult.Resp) || errors.Is(callResult.Err, ErrNotFound)
}

// IsEmptyJSON returns true if the response body is empty or an empty JSON object.
func IsEmptyJSON(raw []byte) bool {
	return len(raw) == 0 || bytes.Equal(raw, emptyJSON)
}

var emptyJSON = []byte("{}")

func callCreateWithHooks(ctx context.Context, client *config.MongoDBClient, callParams config.APICallParams, bodyReq []byte, hooks any) APICallResult {
	var modifiedParams = callParams
	var modifiedBody = bodyReq
	if preCreateHook, ok := hooks.(PreCreateAPICallHook); ok {
		modifiedParams, modifiedBody = preCreateHook.PreCreateAPICall(callParams, bodyReq)
	}
	callResult := callAPI(ctx, client, modifiedParams, modifiedBody)
	if postCreateHook, ok := hooks.(PostCreateAPICallHook); ok {
		return postCreateHook.PostCreateAPICall(callResult)
	}
	return callResult
}

// callReadWithHooks reads the resource. With req.ListItem set, it returns the matching array item as the body.
func callReadWithHooks(ctx context.Context, client *config.MongoDBClient, callParams config.APICallParams, req HandleReadReq, hooks any) APICallResult {
	if req.ListItem == nil {
		return callReadWithHooksWithOptions(ctx, client, callParams, req, hooks)
	}
	return callReadListItem(func(params config.APICallParams) APICallResult {
		return callReadWithHooksWithOptions(ctx, client, params, req, hooks)
	}, callParams, req.ListItem)
}

func callReadWithHooksWithOptions(ctx context.Context, client *config.MongoDBClient, callParams config.APICallParams, req HandleReadReq, hooks any) APICallResult {
	var modifiedParams = callParams
	if preReadHook, ok := hooks.(PreReadAPICallHook); ok {
		modifiedParams = preReadHook.PreReadAPICall(callParams)
	}
	callResult := callAPIWithoutBody(ctx, client, modifiedParams)
	if postReadHook, ok := hooks.(PostReadAPICallHook); ok {
		return postReadHook.PostReadAPICall(req, callResult)
	}
	return callResult
}

func callDeleteWithHooks(ctx context.Context, client *config.MongoDBClient, callParams config.APICallParams, req *HandleDeleteReq, hooks any) APICallResult {
	var modifiedParams = callParams
	if preDeleteHook, ok := hooks.(PreDeleteAPICallHook); ok {
		modifiedParams = preDeleteHook.PreDeleteAPICall(callParams)
	}
	var callResult APICallResult
	if req.StaticRequestBody == "" {
		callResult = callAPIWithoutBody(ctx, req.Client, modifiedParams)
	} else {
		callResult = callAPI(ctx, req.Client, modifiedParams, []byte(req.StaticRequestBody))
	}
	if postDeleteHook, ok := hooks.(PostDeleteAPICallHook); ok {
		return postDeleteHook.PostDeleteAPICall(callResult)
	}
	return callResult
}

func callUpdateWithHooks(ctx context.Context, client *config.MongoDBClient, callParams config.APICallParams, bodyReq []byte, hooks any) APICallResult {
	var modifiedParams = callParams
	var modifiedBody = bodyReq
	if preUpdateHook, ok := hooks.(PreUpdateAPICallHook); ok {
		modifiedParams, modifiedBody = preUpdateHook.PreUpdateAPICall(callParams, bodyReq)
	}
	callResult := callAPI(ctx, client, modifiedParams, modifiedBody)
	if postUpdateHook, ok := hooks.(PostUpdateAPICallHook); ok {
		return postUpdateHook.PostUpdateAPICall(callResult)
	}
	return callResult
}
