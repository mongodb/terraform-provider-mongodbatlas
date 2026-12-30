package autogen_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
)

func TestHandleCreateWaitFailureConditions(t *testing.T) {
	failureConditions := map[string][]string{"localStatus": {"SCAN_FAILED", "UPDATE_FAILED"}}
	testCases := map[string]struct {
		expectedSummary     string
		expectedErrContains string
		gets                []http.HandlerFunc
		expectedCalls       []string
		onPreWait           bool
	}{
		"wait fails on the second property with the error description": {
			gets: []http.HandlerFunc{
				jsonResponse(http.StatusOK, `{"stateName":"READY","localStatus":"NONE"}`),
				jsonResponse(http.StatusOK, `{"stateName":"PROVISIONING","localStatus":"UPDATE_FAILED","statusMessage":"accept was rejected"}`),
			},
			expectedSummary:     "Error waiting for changes in Create",
			expectedErrContains: `Operation failed with localStatus "UPDATE_FAILED". accept was rejected`,
			expectedCalls:       []string{http.MethodGet, http.MethodPost, http.MethodGet},
		},
		"wait continues when the second property has another value": {
			gets: []http.HandlerFunc{
				jsonResponse(http.StatusOK, `{"stateName":"READY","localStatus":"NONE"}`),
				jsonResponse(http.StatusOK, `{"stateName":"ACTIVE","localStatus":"ACTIVE"}`),
			},
			expectedCalls: []string{http.MethodGet, http.MethodPost, http.MethodGet},
		},
		"pre-wait fails before the create call": {
			gets: []http.HandlerFunc{
				jsonResponse(http.StatusOK, `{"stateName":"DISCOVERING","localStatus":"SCAN_FAILED","statusMessage":"scan failed"}`),
			},
			onPreWait:           true,
			expectedSummary:     "Error waiting before create in Create",
			expectedErrContains: `Operation failed with localStatus "SCAN_FAILED". scan failed`,
			expectedCalls:       []string{http.MethodGet},
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			api := &sequenceAPI{gets: tc.gets}
			req, resp := testCreateRequest(t, api)
			for _, wait := range []*autogen.WaitReq{req.Wait, req.PreWait} {
				wait.ErrorDescriptionProperty = "statusMessage"
			}
			if tc.onPreWait {
				req.PreWait.FailureConditions = failureConditions
			} else {
				req.Wait.FailureConditions = failureConditions
			}
			autogen.HandleCreate(context.Background(), req)
			assert.Equal(t, tc.expectedCalls, api.calls, "a failure condition must end the wait at the first poll that matches")
			if tc.expectedErrContains == "" {
				assertDiagsOK(t, &resp.Diagnostics)
				return
			}
			assertDiagError(t, &resp.Diagnostics, tc.expectedSummary, tc.expectedErrContains)
		})
	}
}
