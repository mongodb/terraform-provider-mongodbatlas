package resource_test

import (
	"strings"
	"testing"

	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/gofilegen/resource"
	"github.com/sebdah/goldie/v2"
)

type resourceGenerationTestCase struct {
	goldenFileName string
	inputModel     codespec.Resource
}

func TestResourceGenerationFromCodeSpec(t *testing.T) {
	testCases := map[string]resourceGenerationTestCase{
		"Defining different operation URLs with different path params": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName: "project_id",
							TFModelName:  "ProjectId",
						},
						{
							TFSchemaName: "role_name",
							TFModelName:  "RoleName",
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/testname/{projectId}",
					},
					Update: &codespec.APIOperation{
						HTTPMethod: "PATCH",
						Path:       "/api/v1/testname/{projectId}/{roleName}",
					},
					Read: &codespec.APIOperation{
						HTTPMethod: "GET",
						Path:       "/api/v1/testname/{projectId}/{roleName}",
					},
					Delete: &codespec.APIOperation{
						HTTPMethod: "DELETE",
						Path:       "/api/v1/testname/{projectId}/{roleName}",
					},
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "different-urls-with-path-params",
		},
		"Update operation using PUT": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName: "project_id",
							TFModelName:  "ProjectId",
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/testname/{projectId}",
					},
					Update: &codespec.APIOperation{
						HTTPMethod: "PUT",
						Path:       "/api/v1/testname/{projectId}",
					},
					Read: &codespec.APIOperation{
						HTTPMethod: "GET",
						Path:       "/api/v1/testname/{projectId}",
					},
					Delete: &codespec.APIOperation{
						HTTPMethod: "DELETE",
						Path:       "/api/v1/testname/{projectId}",
					},
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "update-with-put",
		},
		"Defining wait configuration in create update and delete": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName: "project_id",
							TFModelName:  "ProjectId",
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/testname/{projectId}",
						Wait: &codespec.Wait{
							StateProperty:     "state",
							PendingStates:     []string{"INITIATING"},
							TargetStates:      []string{"IDLE"},
							TimeoutSeconds:    300,
							MinTimeoutSeconds: 60,
							DelaySeconds:      10,
						},
					},
					Update: &codespec.APIOperation{
						HTTPMethod: "PUT",
						Path:       "/api/v1/testname/{projectId}",
						Wait: &codespec.Wait{
							StateProperty:     "state",
							PendingStates:     []string{"UPDATING"},
							TargetStates:      []string{"IDLE"},
							TimeoutSeconds:    300,
							MinTimeoutSeconds: 60,
							DelaySeconds:      10,
						},
					},
					Read: &codespec.APIOperation{
						HTTPMethod: "GET",
						Path:       "/api/v1/testname/{projectId}",
					},
					Delete: &codespec.APIOperation{
						HTTPMethod: "DELETE",
						Path:       "/api/v1/testname/{projectId}",
						Wait: &codespec.Wait{
							StateProperty:     "state",
							PendingStates:     []string{"PENDING"},
							TargetStates:      []string{"UNCONFIGURED", "DELETED"},
							TimeoutSeconds:    300,
							MinTimeoutSeconds: 60,
							DelaySeconds:      10,
						},
					},
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "wait-configuration",
		},
		"Defining static request body in delete operation with resets to defaults": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName: "project_id",
							TFModelName:  "ProjectId",
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/testname/{projectId}",
					},
					Update: &codespec.APIOperation{
						HTTPMethod: "PATCH",
						Path:       "/api/v1/testname/{projectId}",
					},
					Read: &codespec.APIOperation{
						HTTPMethod: "GET",
						Path:       "/api/v1/testname/{projectId}",
					},
					Delete: &codespec.APIOperation{
						HTTPMethod:        "PATCH",
						Path:              "/api/v1/testname/{projectId}",
						StaticRequestBody: `{"enabled": false}`,
						ResetsToDefaults:  true,
					},
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "static-request-body-delete",
		},
		"Defining a resource with no DELETE operation": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName: "project_id",
							TFModelName:  "ProjectId",
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/testname/{projectId}",
					},
					Update: &codespec.APIOperation{
						HTTPMethod: "PATCH",
						Path:       "/api/v1/testname/{projectId}",
					},
					Read: &codespec.APIOperation{
						HTTPMethod: "GET",
						Path:       "/api/v1/testname/{projectId}",
					},
					Delete:        nil,
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "no-op-delete-operation",
		},
		"Defining a resource with no UPDATE operation": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName: "project_id",
							TFModelName:  "ProjectId",
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/testname/{projectId}",
					},
					Update: nil,
					Read: &codespec.APIOperation{
						HTTPMethod: "GET",
						Path:       "/api/v1/testname/{projectId}",
					},
					Delete: &codespec.APIOperation{
						HTTPMethod:        "PATCH",
						Path:              "/api/v1/testname/{projectId}",
						StaticRequestBody: `{"enabled": false}`,
					},
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "unsupported-update-operation",
		},
		"Defining a resource with move state": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				MoveState:   &codespec.MoveState{SourceResources: []string{"test_name_old"}},
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName: "project_id",
							TFModelName:  "ProjectId",
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/testname/{projectId}",
					},
					Update: &codespec.APIOperation{
						HTTPMethod: "PATCH",
						Path:       "/api/v1/testname/{projectId}",
					},
					Read: &codespec.APIOperation{
						HTTPMethod: "GET",
						Path:       "/api/v1/testname/{projectId}",
					},
					Delete: &codespec.APIOperation{
						HTTPMethod: "DELETE",
						Path:       "/api/v1/testname/{projectId}",
					},
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "move-state",
		},
		"Path params with aliased schema names": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "project_id",
							TFModelName:              "ProjectId",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
						{
							TFSchemaName:             "integration_id",
							TFModelName:              "IntegrationId",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/groups/{projectId}/integrations",
					},
					Update: &codespec.APIOperation{
						HTTPMethod: "PATCH",
						Path:       "/api/v1/groups/{projectId}/integrations/{integrationId}",
					},
					Read: &codespec.APIOperation{
						HTTPMethod: "GET",
						Path:       "/api/v1/groups/{projectId}/integrations/{integrationId}",
					},
					Delete: &codespec.APIOperation{
						HTTPMethod: "DELETE",
						Path:       "/api/v1/groups/{projectId}/integrations/{integrationId}",
					},
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "path-params-with-aliases",
		},
		"Defining id attributes": {
			inputModel: codespec.Resource{
				Name:         "test_name",
				PackageName:  "testname",
				IDAttributes: []string{"client_id", "id"}, // without this config only client_id is used as ID attribute due to path param
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName: "client_id",
							TFModelName:  "ClientId",
							String:       &codespec.StringAttribute{},
						},
						{
							TFSchemaName: "id",
							TFModelName:  "Id",
							String:       &codespec.StringAttribute{},
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/{clientId}/secrets",
					},
					Read: &codespec.APIOperation{
						HTTPMethod: "GET",
						Path:       "/api/v1/{clientId}",
					},
					Delete: &codespec.APIOperation{
						HTTPMethod: "DELETE",
						Path:       "/api/v1/{clientId}/secrets/{id}",
					},
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "id-attributes",
		},
	}

	for testName, tc := range testCases {
		t.Run(testName, func(t *testing.T) {
			result, err := resource.GenerateGoCode(&tc.inputModel)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			g := goldie.New(t, goldie.WithNameSuffix(".golden.go"))
			g.Assert(t, tc.goldenFileName, result)
		})
	}
}

func TestResourceGenerationWaitErrorDescription(t *testing.T) {
	wait := func(pending []string, target []string) *codespec.Wait {
		return &codespec.Wait{
			StateProperty:            "state",
			ErrorDescriptionProperty: "errorMessage",
			PendingStates:            pending,
			TargetStates:             target,
			TimeoutSeconds:           300,
			MinTimeoutSeconds:        60,
			DelaySeconds:             10,
		}
	}
	input := codespec.Resource{
		Name:        "test_name",
		PackageName: "testname",
		Schema: &codespec.Schema{
			Attributes: codespec.Attributes{
				{
					TFSchemaName: "project_id",
					TFModelName:  "ProjectId",
				},
			},
		},
		Operations: codespec.APIOperations{
			Create: &codespec.APIOperation{
				HTTPMethod: "POST",
				Path:       "/api/v1/testname/{projectId}",
				Wait:       wait([]string{"INITIATING"}, []string{"IDLE"}),
			},
			Update: &codespec.APIOperation{
				HTTPMethod: "PUT",
				Path:       "/api/v1/testname/{projectId}",
				Wait:       wait([]string{"UPDATING"}, []string{"IDLE"}),
			},
			Read: &codespec.APIOperation{
				HTTPMethod: "GET",
				Path:       "/api/v1/testname/{projectId}",
			},
			Delete: &codespec.APIOperation{
				HTTPMethod: "DELETE",
				Path:       "/api/v1/testname/{projectId}",
				Wait:       wait([]string{"PENDING"}, []string{"UNCONFIGURED", "DELETED"}),
			},
			VersionHeader: "application/vnd.atlas.2024-05-30+json",
		},
	}

	result, err := resource.GenerateGoCode(&input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	g := goldie.New(t, goldie.WithNameSuffix(".golden.go"))
	g.Assert(t, "wait-error-description", result)
}

func TestResourceGenerationListItem(t *testing.T) {
	stringAttr := func(schemaName, modelName string) codespec.Attribute {
		return codespec.Attribute{TFSchemaName: schemaName, TFModelName: modelName, String: &codespec.StringAttribute{}}
	}
	testCases := map[string]resourceGenerationTestCase{
		"List endpoint read with waits": {
			inputModel: codespec.Resource{
				Name:         "test_name",
				PackageName:  "testname",
				IDAttributes: []string{"project_id", "item_id"},
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						stringAttr("project_id", "ProjectId"),
						stringAttr("item_id", "ItemId"),
						stringAttr("status", "Status"),
						{TFSchemaName: "requester_id", TFModelName: "RequesterId", APIName: "requesterId", String: &codespec.StringAttribute{}},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/groups/{projectId}/items/{itemId}:accept",
						Wait: &codespec.Wait{
							StateProperty:  "status",
							PendingStates:  []string{"pending"},
							TargetStates:   []string{"active"},
							TimeoutSeconds: 300,
						},
					},
					Read: &codespec.APIOperation{
						HTTPMethod:  "GET",
						Path:        "/api/v1/groups/{projectId}/items",
						ListItem:    &codespec.ListItem{ArrayProperty: "results", KeyProperty: "name", KeyAttribute: "item_id"},
						QueryParams: []string{"requesterId"},
					},
					Delete: &codespec.APIOperation{
						HTTPMethod: "DELETE",
						Path:       "/api/v1/groups/{projectId}/items/{itemId}",
						Wait: &codespec.Wait{
							StateProperty:  "status",
							PendingStates:  []string{"deleting"},
							TargetStates:   []string{"DELETED"},
							TimeoutSeconds: 300,
						},
					},
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "list-item-read",
		},
		"Nested array in parent read": {
			inputModel: codespec.Resource{
				Name:         "test_name",
				PackageName:  "testname",
				IDAttributes: []string{"client_id", "secret_id"},
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						stringAttr("client_id", "ClientId"),
						stringAttr("secret_id", "SecretId"),
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{
						HTTPMethod: "POST",
						Path:       "/api/v1/{clientId}/secrets",
					},
					Read: &codespec.APIOperation{
						HTTPMethod: "GET",
						Path:       "/api/v1/{clientId}",
						ListItem:   &codespec.ListItem{ArrayProperty: "secrets", KeyProperty: "id", KeyAttribute: "secret_id"},
					},
					Delete: &codespec.APIOperation{
						HTTPMethod: "DELETE",
						Path:       "/api/v1/{clientId}/secrets/{secretId}",
					},
					VersionHeader: "application/vnd.atlas.2024-05-30+json",
				},
			},
			goldenFileName: "list-item-nested-array",
		},
	}
	for testName, tc := range testCases {
		t.Run(testName, func(t *testing.T) {
			result, err := resource.GenerateGoCode(&tc.inputModel)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			g := goldie.New(t, goldie.WithNameSuffix(".golden.go"))
			g.Assert(t, tc.goldenFileName, result)
		})
	}

	t.Run("Unknown read query param fails", func(t *testing.T) {
		input := testCases["Nested array in parent read"].inputModel
		input.Operations.Read = &codespec.APIOperation{
			HTTPMethod:  "GET",
			Path:        "/api/v1/{clientId}",
			QueryParams: []string{"missingParam"},
		}
		_, err := resource.GenerateGoCode(&input)
		if err == nil || !strings.Contains(err.Error(), `read query param "missingParam" has no matching schema attribute`) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("Unknown key attribute fails", func(t *testing.T) {
		input := testCases["Nested array in parent read"].inputModel
		input.Operations.Read = &codespec.APIOperation{
			HTTPMethod: "GET",
			Path:       "/api/v1/{clientId}",
			ListItem:   &codespec.ListItem{ArrayProperty: "secrets", KeyProperty: "id", KeyAttribute: "missing_id"},
		}
		_, err := resource.GenerateGoCode(&input)
		if err == nil || !strings.Contains(err.Error(), `list_item key_attribute "missing_id" has no matching schema attribute`) {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestResourceGenerationCreatePreWait(t *testing.T) {
	input := codespec.Resource{
		Name:         "test_name",
		PackageName:  "testname",
		IDAttributes: []string{"project_id", "item_id"},
		Schema: &codespec.Schema{
			Attributes: codespec.Attributes{
				{TFSchemaName: "project_id", TFModelName: "ProjectId", String: &codespec.StringAttribute{}},
				{TFSchemaName: "item_id", TFModelName: "ItemId", String: &codespec.StringAttribute{}},
			},
		},
		Operations: codespec.APIOperations{
			Create: &codespec.APIOperation{
				HTTPMethod: "POST",
				Path:       "/api/v1/groups/{projectId}/items/{itemId}:accept",
				PreWait: &codespec.Wait{
					StateProperty:  "status",
					PendingStates:  []string{"DELETED"},
					TargetStates:   []string{"pending-acceptance"},
					TimeoutSeconds: 3600, // ignored, the create timeout comes from wait
				},
				Wait: &codespec.Wait{
					StateProperty:  "status",
					PendingStates:  []string{"pending-acceptance"},
					TargetStates:   []string{"active"},
					TimeoutSeconds: 1800,
				},
			},
			Read: &codespec.APIOperation{
				HTTPMethod: "GET",
				Path:       "/api/v1/groups/{projectId}/items/{itemId}",
			},
			Delete: &codespec.APIOperation{
				HTTPMethod: "DELETE",
				Path:       "/api/v1/groups/{projectId}/items/{itemId}",
			},
			VersionHeader: "application/vnd.atlas.2024-05-30+json",
		},
	}
	result, err := resource.GenerateGoCode(&input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	g := goldie.New(t, goldie.WithNameSuffix(".golden.go"))
	g.Assert(t, "create-pre-wait", result)
}

func TestResourceGenerationWaitFailureConditions(t *testing.T) {
	input := codespec.Resource{
		Name:        "test_name",
		PackageName: "testname",
		Schema: &codespec.Schema{
			Attributes: codespec.Attributes{
				{TFSchemaName: "project_id", TFModelName: "ProjectId", String: &codespec.StringAttribute{}},
			},
		},
		Operations: codespec.APIOperations{
			Create: &codespec.APIOperation{
				HTTPMethod: "POST",
				Path:       "/api/v1/testname/{projectId}",
				Wait: &codespec.Wait{
					StateProperty:            "cloudStatus",
					ErrorDescriptionProperty: "statusMessage",
					FailureConditions: map[string][]string{
						"localStatus": {"SCAN_FAILED", "UPDATE_FAILED"},
						"aStatus":     {"FAILED"}, // generated before localStatus: keys are sorted
					},
					PendingStates:  []string{"provisioning"},
					TargetStates:   []string{"active"},
					TimeoutSeconds: 300,
				},
			},
			Read: &codespec.APIOperation{
				HTTPMethod: "GET",
				Path:       "/api/v1/testname/{projectId}",
			},
			VersionHeader: "application/vnd.atlas.2024-05-30+json",
		},
	}
	result, err := resource.GenerateGoCode(&input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	g := goldie.New(t, goldie.WithNameSuffix(".golden.go"))
	g.Assert(t, "wait-failure-conditions", result)
}
