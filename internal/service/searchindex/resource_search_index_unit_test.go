package searchindex_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/searchindex"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
	"go.mongodb.org/atlas-sdk/v20250312029/mockadmin"
)

const (
	unitProjectID   = "664619d870c247237f4b86a6"
	unitClusterName = "my-cluster"
	unitIndexID     = "664619d870c247237f4b86a7"
)

func TestSearchIndex_sort(t *testing.T) {
	var (
		atlas = newSearchIndexMock(t)
		sort  = sortJSON
		attrs = map[string]any{"type": "search", "sort": sort}
	)

	state := atlas.apply(t, nil, attrs)
	assert.Equal(t, sort, atlas.sentDefinition(t).Sort, "create sends the field order defined by the user") // Not JSONEq because it ignores the order.
	assert.JSONEq(t, sort, state.Attributes["sort"])
	assert.Nil(t, atlas.diff(t, state, attrs))

	attrs["sort"] = `{ "number_of_reviews": -1, "last_review": { "noData": "highest", "order": 1 } }`
	assert.Nil(t, atlas.diff(t, state, attrs), "formatting changes are ignored")

	attrs["search_analyzer"] = "lucene.english"
	state = atlas.apply(t, state, attrs)
	assert.JSONEq(t, sort, atlas.sentDefinition(t).Sort, "updating other field keeps sort")

	attrs["sort"] = sortReorderedJSON
	assert.Nil(t, atlas.diff(t, state, attrs), "field order changes are ignored because Atlas doesn't apply them in an update")

	attrs["sort"] = sortUpdatedJSON
	state = atlas.apply(t, state, attrs)
	assert.JSONEq(t, sortUpdatedJSON, atlas.sentDefinition(t).Sort)
	assert.JSONEq(t, sortUpdatedJSON, state.Attributes["sort"])

	delete(attrs, "sort")
	state = atlas.apply(t, state, attrs)
	assert.Empty(t, atlas.sentDefinition(t).Sort)
	assert.Empty(t, state.Attributes["sort"])
	assert.Nil(t, atlas.diff(t, state, attrs))
}

func TestSearchIndex_nestedRoot(t *testing.T) {
	atlas := newSearchIndexMock(t)
	attrs := map[string]any{"type": "vectorSearch", "fields": nestedFieldsJSON(1536), "nested_root": "reviews"}

	state := atlas.apply(t, nil, attrs)
	assert.Equal(t, "reviews", atlas.sentDefinition(t).NestedRoot)
	assert.Equal(t, "reviews", state.Attributes["nested_root"])
	assert.Nil(t, atlas.diff(t, state, attrs))

	attrs["fields"] = nestedFieldsJSON(1024)
	state = atlas.apply(t, state, attrs)
	assert.Equal(t, "reviews", atlas.sentDefinition(t).NestedRoot, "updating other field keeps nested_root")

	delete(attrs, "nested_root")
	state = atlas.apply(t, state, attrs)
	assert.Empty(t, atlas.sentDefinition(t).NestedRoot)
	assert.Empty(t, state.Attributes["nested_root"])
	assert.Nil(t, atlas.diff(t, state, attrs))
}

func TestSearchIndex_createSendsUnsupportedAttributes(t *testing.T) {
	// Atlas returns an error if the index type doesn't support the attribute, so create must not drop it.
	atlas := newSearchIndexMock(t)
	atlas.apply(t, nil, map[string]any{"type": "search", "nested_root": "reviews"})
	assert.Equal(t, "reviews", atlas.sentDefinition(t).NestedRoot)

	atlas = newSearchIndexMock(t)
	atlas.apply(t, nil, map[string]any{"type": "vectorSearch", "fields": nestedFieldsJSON(1536), "sort": sortJSON})
	assert.JSONEq(t, sortJSON, atlas.sentDefinition(t).Sort)
}

func TestSearchIndex_statusAttributes(t *testing.T) {
	const statusJSON = `{
		"status": "BUILDING",
		"queryable": true,
		"latestDefinitionVersion": {"version": 2, "createdAt": "2026-05-04T09:42:00Z"},
		"synonymMappingStatus": "READY",
		"statusDetail": [
			{
				"hostname": "host-0",
				"queryable": true,
				"status": "BUILDING",
				"mainIndex": {
					"definition": {"numPartitions": 2, "storedSource": {"include": ["name"]}},
					"definitionVersion": {"version": 1, "createdAt": "2026-05-03T09:42:00Z"},
					"queryable": true,
					"status": "READY"
				},
				"stagedIndex": {
					"definitionVersion": {"version": 2, "createdAt": "2026-05-04T09:42:00Z"},
					"message": "building",
					"queryable": false,
					"status": "BUILDING"
				}
			},
			{"hostname": "host-1", "queryable": false, "status": "PENDING"}
		]
	}`
	expected := map[string]string{
		"status":                                 "BUILDING",
		"queryable":                              "true",
		"latest_definition_version.#":            "1",
		"latest_definition_version.0.version":    "2",
		"latest_definition_version.0.created_at": "2026-05-04T09:42:00Z",
		"synonym_mapping_status":                 "READY",
		"status_detail.#":                        "2",
		"status_detail.0.hostname":               "host-0",
		"status_detail.0.queryable":              "true",
		"status_detail.0.status":                 "BUILDING",
		"status_detail.0.main_index.0.definition.0.num_partitions":     "2",
		"status_detail.0.main_index.0.definition.0.stored_source":      `{"include":["name"]}`,
		"status_detail.0.main_index.0.definition_version.0.version":    "1",
		"status_detail.0.main_index.0.definition_version.0.created_at": "2026-05-03T09:42:00Z",
		"status_detail.0.main_index.0.queryable":                       "true",
		"status_detail.0.main_index.0.status":                          "READY",
		"status_detail.0.staged_index.0.definition.#":                  "0",
		"status_detail.0.staged_index.0.definition_version.0.version":  "2",
		"status_detail.0.staged_index.0.message":                       "building",
		"status_detail.0.staged_index.0.queryable":                     "false",
		"status_detail.0.staged_index.0.status":                        "BUILDING",
		"status_detail.1.hostname":                                     "host-1",
		"status_detail.1.main_index.#":                                 "0",
		"status_detail.1.staged_index.#":                               "0",
	}
	atlas := newSearchIndexMock(t)
	require.NoError(t, json.Unmarshal([]byte(statusJSON), &atlas.index))
	assertAttrs := func(prefix string, state *terraform.InstanceState) {
		for name, value := range expected {
			assert.Equal(t, value, state.Attributes[prefix+name], prefix+name)
		}
	}

	attrs := map[string]any{"type": "search"}
	state := atlas.apply(t, nil, attrs)
	assertAttrs("", state)
	assert.Nil(t, atlas.diff(t, state, attrs), "computed attributes don't generate a plan")

	assertAttrs("", atlas.readDataSource(t, searchindex.DataSource(), map[string]any{
		"project_id": unitProjectID, "cluster_name": unitClusterName, "index_id": unitIndexID,
	}))
	assertAttrs("results.0.", atlas.readDataSource(t, searchindex.PluralDataSource(), map[string]any{
		"project_id": unitProjectID, "cluster_name": unitClusterName, "database": database, "collection_name": collection,
	}))
}

// searchIndexMock mocks a single index in Atlas. Same as Atlas, an update replaces the whole definition.
type searchIndexMock struct {
	client     *config.MongoDBClient
	definition []byte // Definition in the last create or update request.
	index      admin.SearchIndexResponse
}

type sentDefinition struct {
	Sort       string
	NestedRoot string
}

func newSearchIndexMock(t *testing.T) *searchIndexMock {
	t.Helper()
	var (
		api = mockadmin.NewAtlasSearchAPI(t)
		m   = &searchIndexMock{client: &config.MongoDBClient{AtlasV2: &admin.APIClient{AtlasSearchAPI: api}}}
		ok  = &http.Response{StatusCode: http.StatusOK}
	)
	saveDefinition := func(definition any) {
		var err error
		m.definition, err = json.Marshal(definition)
		require.NoError(t, err)
		m.index.LatestDefinition = new(admin.BaseSearchIndexResponseLatestDefinition)
		require.NoError(t, json.Unmarshal(m.definition, m.index.LatestDefinition))
	}
	api.EXPECT().CreateClusterSearchIndex(mock.Anything, unitProjectID, unitClusterName, mock.Anything).
		RunAndReturn(func(_ context.Context, _, _ string, req *admin.SearchIndexCreateRequest) admin.CreateClusterSearchIndexApiRequest {
			m.index.IndexID = new(unitIndexID)
			m.index.Name, m.index.Database, m.index.CollectionName, m.index.Type = &req.Name, &req.Database, &req.CollectionName, req.Type
			saveDefinition(req.Definition)
			return admin.CreateClusterSearchIndexApiRequest{ApiService: api}
		}).Maybe()
	api.EXPECT().CreateClusterSearchIndexExecute(mock.Anything).Return(&m.index, ok, nil).Maybe()
	api.EXPECT().UpdateClusterSearchIndex(mock.Anything, unitProjectID, unitClusterName, unitIndexID, mock.Anything).
		RunAndReturn(func(_ context.Context, _, _, _ string, req *admin.SearchIndexUpdateRequest) admin.UpdateClusterSearchIndexApiRequest {
			saveDefinition(req.Definition)
			return admin.UpdateClusterSearchIndexApiRequest{ApiService: api}
		}).Maybe()
	api.EXPECT().UpdateClusterSearchIndexExecute(mock.Anything).Return(&m.index, ok, nil).Maybe()
	api.EXPECT().GetClusterSearchIndex(mock.Anything, unitProjectID, unitClusterName, unitIndexID).Return(admin.GetClusterSearchIndexApiRequest{ApiService: api}).Maybe()
	api.EXPECT().GetClusterSearchIndexExecute(mock.Anything).Return(&m.index, ok, nil).Maybe()
	api.EXPECT().ListSearchIndex(mock.Anything, unitProjectID, unitClusterName, collection, database).Return(admin.ListSearchIndexApiRequest{ApiService: api}).Maybe()
	api.EXPECT().ListSearchIndexExecute(mock.Anything).RunAndReturn(func(admin.ListSearchIndexApiRequest) ([]admin.SearchIndexResponse, *http.Response, error) {
		return []admin.SearchIndexResponse{m.index}, ok, nil
	}).Maybe()
	return m
}

func (m *searchIndexMock) diff(t *testing.T, state *terraform.InstanceState, attrs map[string]any) *terraform.InstanceDiff {
	t.Helper()
	raw := map[string]any{
		"project_id": unitProjectID, "cluster_name": unitClusterName, "name": "my-index", "database": database, "collection_name": collection,
	}
	maps.Copy(raw, attrs)
	diff, err := searchindex.Resource().Diff(t.Context(), state, terraform.NewResourceConfigRaw(raw), m.client)
	require.NoError(t, err)
	return diff
}

func (m *searchIndexMock) apply(t *testing.T, state *terraform.InstanceState, attrs map[string]any) *terraform.InstanceState {
	t.Helper()
	diff := m.diff(t, state, attrs)
	require.NotNil(t, diff)
	newState, diags := searchindex.Resource().Apply(t.Context(), state, diff, m.client)
	require.Empty(t, diags)
	return newState
}

func (m *searchIndexMock) readDataSource(t *testing.T, ds *schema.Resource, attrs map[string]any) *terraform.InstanceState {
	t.Helper()
	diff, err := ds.Diff(t.Context(), nil, terraform.NewResourceConfigRaw(attrs), m.client)
	require.NoError(t, err)
	state, diags := ds.ReadDataApply(t.Context(), diff, m.client)
	require.Empty(t, diags)
	return state
}

func (m *searchIndexMock) sentDefinition(t *testing.T) sentDefinition {
	t.Helper()
	var definition struct {
		NestedRoot string          `json:"nestedRoot"`
		Sort       json.RawMessage `json:"sort"`
	}
	require.NoError(t, json.Unmarshal(m.definition, &definition))
	return sentDefinition{Sort: string(definition.Sort), NestedRoot: definition.NestedRoot}
}
