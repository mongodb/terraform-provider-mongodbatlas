package autogen

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
)

// ListItemReq selects one item of an array in the read response, for APIs without a GET-by-id operation.
// The read reads the parent object or list, and the item whose KeyProperty equals KeyValue becomes the response body.
type ListItemReq struct {
	ArrayProperty string // camelCase array property in the read response, e.g. "results" or "secrets"
	KeyProperty   string // camelCase item property compared with KeyValue, e.g. "name" or "id"
	KeyValue      string
}

// callReadListItem reads pages until it finds the item, and returns it as the response body.
// A response with a numeric totalCount is paginated: the next page is read while items remain.
// Returns ErrNotFound when no item matches.
func callReadListItem(read func(params config.APICallParams) APICallResult, callParams config.APICallParams, item *ListItemReq) APICallResult {
	seen := 0
	for pageNum := 1; ; pageNum++ {
		params := callParams
		if pageNum > 1 {
			params.QueryParams = WithPageNum(callParams.QueryParams, pageNum)
		}
		callResult := read(params)
		if callResult.Err != nil {
			return callResult
		}
		page, err := decodeListItemPage(callResult.Body, item.ArrayProperty)
		if err != nil {
			return APICallResult{Resp: callResult.Resp, Err: err}
		}
		for _, raw := range page.items {
			var obj map[string]any
			if err := Decode(raw, &obj); err != nil {
				return APICallResult{Resp: callResult.Resp, Err: err}
			}
			if keyValue, ok := obj[item.KeyProperty].(string); ok && keyValue == item.KeyValue {
				return APICallResult{Resp: callResult.Resp, Body: raw}
			}
		}
		seen += len(page.items)
		if page.totalCount == nil || len(page.items) == 0 || seen >= *page.totalCount {
			return APICallResult{Resp: callResult.Resp, Err: fmt.Errorf("no item with %s %q in %s: %w", item.KeyProperty, item.KeyValue, item.ArrayProperty, ErrNotFound)}
		}
	}
}

type listItemPage struct {
	totalCount *int
	items      []json.RawMessage
}

func decodeListItemPage(body []byte, arrayProperty string) (listItemPage, error) {
	var page listItemPage
	if IsEmptyJSON(body) {
		return page, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return page, err
	}
	if rawItems, ok := obj[arrayProperty]; ok && string(rawItems) != "null" {
		if err := json.Unmarshal(rawItems, &page.items); err != nil {
			return page, fmt.Errorf("list item property %s is not an array: %w", arrayProperty, err)
		}
	}
	if rawTotal, ok := obj["totalCount"]; ok {
		if total, err := strconv.Atoi(string(rawTotal)); err == nil {
			page.totalCount = &total
		}
	}
	return page, nil
}
