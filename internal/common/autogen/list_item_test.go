package autogen_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen"
)

// pagedResponse answers each pageNum query param with its body; a missing pageNum is page 1.
func pagedResponse(t *testing.T, pages map[string]string) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		pageNum := r.URL.Query().Get("pageNum")
		if pageNum == "" {
			pageNum = "1"
		}
		body, ok := pages[pageNum]
		if !ok {
			t.Errorf("unexpected pageNum %s", pageNum)
		}
		jsonResponse(http.StatusOK, body)(w, r)
	}
}

func TestHandleReadListItem(t *testing.T) {
	testCases := map[string]struct {
		pages       map[string]string
		item        autogen.ListItemReq
		wantName    string
		wantRemoved bool
	}{
		"list endpoint picks the matching item": {
			pages:    map[string]string{"1": `{"results":[{"id":"a","name":"other"},{"id":"b","name":"updated"}],"totalCount":2}`},
			item:     autogen.ListItemReq{ArrayProperty: "results", KeyProperty: "id", KeyValue: "b"},
			wantName: "updated",
		},
		"list endpoint reads the next page": {
			pages: map[string]string{
				"1": `{"results":[{"id":"a","name":"other"}],"totalCount":2}`,
				"2": `{"results":[{"id":"b","name":"updated"}],"totalCount":2}`,
			},
			item:     autogen.ListItemReq{ArrayProperty: "results", KeyProperty: "id", KeyValue: "b"},
			wantName: "updated",
		},
		"list endpoint without the item removes the resource": {
			pages: map[string]string{
				"1": `{"results":[{"id":"a","name":"other"}],"totalCount":2}`,
				"2": `{"results":[{"id":"c","name":"other"}],"totalCount":2}`,
			},
			item:        autogen.ListItemReq{ArrayProperty: "results", KeyProperty: "id", KeyValue: "b"},
			wantRemoved: true,
		},
		"empty list removes the resource": {
			pages:       map[string]string{"1": `{"results":[],"totalCount":0}`},
			item:        autogen.ListItemReq{ArrayProperty: "results", KeyProperty: "id", KeyValue: "b"},
			wantRemoved: true,
		},
		"nested array in a parent object picks the matching item": {
			pages:    map[string]string{"1": `{"clientId":"parent","secrets":[{"id":"s1","name":"updated"}]}`},
			item:     autogen.ListItemReq{ArrayProperty: "secrets", KeyProperty: "id", KeyValue: "s1"},
			wantName: "updated",
		},
		"nested array without the item removes the resource": {
			pages:       map[string]string{"1": `{"clientId":"parent","secrets":[{"id":"s2","name":"other"}]}`},
			item:        autogen.ListItemReq{ArrayProperty: "secrets", KeyProperty: "id", KeyValue: "s1"},
			wantRemoved: true,
		},
		"missing array property removes the resource": {
			pages:       map[string]string{"1": `{"clientId":"parent"}`},
			item:        autogen.ListItemReq{ArrayProperty: "secrets", KeyProperty: "id", KeyValue: "s1"},
			wantRemoved: true,
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			req, state, diags := testReadRequest(t, testClient(t, pagedResponse(t, tc.pages)))
			req.ListItem = &tc.item
			autogen.HandleRead(context.Background(), req)
			assertDiagsOK(t, diags)
			assert.Equal(t, tc.wantRemoved, state.Raw.IsNull())
			if tc.wantName != "" {
				var model testReadModel
				require.False(t, state.Get(context.Background(), &model).HasError())
				assert.Equal(t, tc.wantName, model.Name.ValueString())
			}
		})
	}
}

func TestHandleReadListItemErrors(t *testing.T) {
	item := &autogen.ListItemReq{ArrayProperty: "results", KeyProperty: "id", KeyValue: "b"}

	t.Run("API error keeps the state", func(t *testing.T) {
		req, state, diags := testReadRequest(t, testClient(t, atlasError(http.StatusInternalServerError, "server error")))
		req.ListItem = item
		autogen.HandleRead(context.Background(), req)
		assertDiagError(t, diags, "", "server error")
		assert.False(t, state.Raw.IsNull())
	})

	t.Run("array property with another type reports an error", func(t *testing.T) {
		req, _, diags := testReadRequest(t, testClient(t, jsonResponse(http.StatusOK, `{"results":"not-an-array"}`)))
		req.ListItem = item
		autogen.HandleRead(context.Background(), req)
		assertDiagError(t, diags, "", "list item property results is not an array")
	})

	t.Run("data source reports resource not found", func(t *testing.T) {
		req, _, diags := testReadRequest(t, testClient(t, jsonResponse(http.StatusOK, `{"results":[],"totalCount":0}`)))
		req.ListItem = item
		autogen.HandleDataSourceRead(context.Background(), req)
		assertDiagError(t, diags, "Resource not found", "")
	})
}

func TestHandleDeleteWaitListItem(t *testing.T) {
	polls := 0
	poll := func(w http.ResponseWriter, r *http.Request) {
		polls++
		if polls == 1 {
			jsonResponse(http.StatusOK, `{"results":[{"id":"b","stateName":"DELETING"}],"totalCount":1}`)(w, r)
			return
		}
		jsonResponse(http.StatusOK, `{"results":[],"totalCount":0}`)(w, r)
	}
	req, diags := testDeleteRequest(t, deleteThenPoll(jsonResponse(http.StatusAccepted, ""), poll))
	req.Wait = deleteWaitReq()
	req.Wait.ListItem = func(_ any) *autogen.ListItemReq {
		return &autogen.ListItemReq{ArrayProperty: "results", KeyProperty: "id", KeyValue: "b"}
	}
	autogen.HandleDelete(context.Background(), req)
	assertDiagsOK(t, diags)
	assert.Equal(t, 2, polls, "the wait must poll until the item is gone")
}
