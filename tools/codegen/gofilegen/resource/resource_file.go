package resource

import (
	"fmt"
	"go/format"
	"regexp"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/stringcase"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/gofilegen/codetemplate"
)

func GenerateGoCode(input *codespec.Resource) ([]byte, error) {
	// Resources require Create and Read operations - fail fast if missing
	if input.Operations.Create == nil {
		return nil, fmt.Errorf("resource %s is missing required Create operation", input.Name)
	}
	if input.Operations.Read == nil {
		return nil, fmt.Errorf("resource %s is missing required Read operation", input.Name)
	}

	idAttrs := input.IDAttributes
	if len(idAttrs) == 0 {
		idAttrs = GetIDAttributes(input.Operations.Read.Path)
	}
	idAttributeFields, err := toIDAttributeFields(idAttrs, input.Schema, input.Operations.Read.Path)
	if err != nil {
		return nil, err
	}

	readOp := toCodeTemplateOpModel(input.Operations.Read)
	readOp.ListItem, err = ToListItem(input.Operations.Read.ListItem, input.Schema)
	if err != nil {
		return nil, fmt.Errorf("resource %s: %w", input.Name, err)
	}
	readOp.QueryParams, err = toQueryParams(input.Operations.Read.QueryParams, input.Schema)
	if err != nil {
		return nil, fmt.Errorf("resource %s: %w", input.Name, err)
	}

	createOp := toCodeTemplateOpModel(input.Operations.Create)
	updateOp := toCodeTemplateOpModel(input.Operations.Update)
	deleteOp := toCodeTemplateOpModel(input.Operations.Delete)
	for _, op := range []*codetemplate.Operation{createOp, updateOp, deleteOp} {
		if op == nil {
			continue
		}
		for _, wait := range []*codetemplate.Wait{op.Wait, op.PreWait} {
			if wait != nil {
				wait.ListItem = readOp.ListItem != nil
				wait.FormatID = len(idAttributeFields) > 0
			}
		}
	}

	tmplInputs := codetemplate.ResourceFileInputs{
		CreateTimeoutSeconds: createTimeoutSeconds(input.Operations.Create),
		PackageName:          input.PackageName,
		ResourceName:         input.Name,
		APIOperations: codetemplate.APIOperations{
			VersionHeader: input.Operations.VersionHeader,
			Create:        *createOp,
			Update:        updateOp,
			Read:          *readOp,
			Delete:        deleteOp,
		},
		MoveState:    toCodeTemplateMoveStateModel(input.MoveState),
		IDAttributes: idAttributeFields,
		HasWait:      hasWait(input.Operations),
	}
	result := codetemplate.ApplyResourceFileTemplate(&tmplInputs)

	formattedResult, err := format.Source(result.Bytes())
	if err != nil {
		return nil, fmt.Errorf("failed to format generated Go code (resource): %w", err)
	}
	return formattedResult, nil
}

func toCodeTemplateMoveStateModel(moveState *codespec.MoveState) *codetemplate.MoveState {
	if moveState == nil {
		return nil
	}
	return &codetemplate.MoveState{SourceResources: moveState.SourceResources}
}

func toCodeTemplateOpModel(op *codespec.APIOperation) *codetemplate.Operation {
	if op == nil {
		return nil
	}
	return &codetemplate.Operation{
		Path:              op.Path,
		HTTPMethod:        op.HTTPMethod,
		PathParams:        GetPathParams(op.Path),
		Wait:              getWaitValues(op.Wait),
		PreWait:           getWaitValues(op.PreWait),
		StaticRequestBody: op.StaticRequestBody,
		ResetsToDefaults:  op.ResetsToDefaults,
	}
}

func getWaitValues(wait *codespec.Wait) *codetemplate.Wait {
	if wait == nil {
		return nil
	}
	return &codetemplate.Wait{
		StateProperty:            wait.StateProperty,
		ErrorDescriptionProperty: wait.ErrorDescriptionProperty,
		FailureConditions:        wait.FailureConditions,
		PendingStates:            wait.PendingStates,
		TargetStates:             wait.TargetStates,
		TimeoutSeconds:           wait.TimeoutSeconds,
		MinTimeoutSeconds:        wait.MinTimeoutSeconds,
		DelaySeconds:             wait.DelaySeconds,
	}
}

// ToListItem resolves the model field of the list item key attribute.
func ToListItem(listItem *codespec.ListItem, schema *codespec.Schema) (*codetemplate.ListItem, error) {
	if listItem == nil {
		return nil, nil
	}
	if schema != nil {
		for i := range schema.Attributes {
			attr := &schema.Attributes[i]
			if attr.TFSchemaName == listItem.KeyAttribute {
				return &codetemplate.ListItem{
					ArrayProperty:     listItem.ArrayProperty,
					KeyProperty:       listItem.KeyProperty,
					KeyPascalCaseName: attr.TFModelName,
				}, nil
			}
		}
	}
	return nil, fmt.Errorf("list_item key_attribute %q has no matching schema attribute", listItem.KeyAttribute)
}

// toQueryParams resolves the model field of each read query param from the attribute with the same API name.
func toQueryParams(apiNames []string, schema *codespec.Schema) ([]codetemplate.Param, error) {
	if len(apiNames) == 0 {
		return nil, nil
	}
	params := make([]codetemplate.Param, 0, len(apiNames))
	for _, apiName := range apiNames {
		var found *codespec.Attribute
		if schema != nil {
			for i := range schema.Attributes {
				if schema.Attributes[i].APIName == apiName {
					found = &schema.Attributes[i]
					break
				}
			}
		}
		if found == nil {
			return nil, fmt.Errorf("read query param %q has no matching schema attribute", apiName)
		}
		params = append(params, codetemplate.Param{CamelCaseName: apiName, PascalCaseName: found.TFModelName})
	}
	return params, nil
}

// GetPathParams extracts path parameters from a URL path and returns them as Param structs.
// This can eventually be explicitly defined in the intermediate model if additional information is required.
func GetPathParams(s string) []codetemplate.Param {
	params := []codetemplate.Param{}

	// Use regex to find all {paramName} patterns
	re := regexp.MustCompile(`\{([^}]+)\}`)
	matches := re.FindAllStringSubmatch(s, -1)

	for _, match := range matches {
		paramName := match[1]
		params = append(params, codetemplate.Param{
			CamelCaseName:  paramName,
			PascalCaseName: stringcase.Capitalize(paramName),
		})
	}
	return params
}

// GetIDAttributes converts path params to snake_case attribute names.
// Used for both resource ID attributes and data source required fields.
func GetIDAttributes(readPath string) []string {
	params := GetPathParams(readPath)
	result := make([]string, len(params))
	for i, param := range params {
		result[i] = stringcase.ToSnakeCase(param.PascalCaseName)
	}
	return result
}

// createTimeoutSeconds is the default create timeout: the wait timeout, or the pre-wait timeout when there is no wait.
func createTimeoutSeconds(create *codespec.APIOperation) int {
	switch {
	case create.Wait != nil:
		return create.Wait.TimeoutSeconds
	case create.PreWait != nil:
		return create.PreWait.TimeoutSeconds
	default:
		return 0
	}
}

func hasWait(ops codespec.APIOperations) bool {
	if ops.Create != nil && (ops.Create.Wait != nil || ops.Create.PreWait != nil) {
		return true
	}
	if ops.Update != nil && ops.Update.Wait != nil {
		return true
	}
	if ops.Delete != nil && ops.Delete.Wait != nil {
		return true
	}
	return false
}

func toIDAttributeFields(idAttrs []string, schema *codespec.Schema, readPath string) ([]codetemplate.IDAttribute, error) {
	byName := make(map[string]string, len(idAttrs))
	for _, param := range GetPathParams(readPath) {
		byName[stringcase.ToSnakeCase(param.PascalCaseName)] = param.PascalCaseName
	}
	if schema != nil {
		for i := range schema.Attributes {
			attr := &schema.Attributes[i]
			if attr.TFModelName != "" {
				byName[attr.TFSchemaName] = attr.TFModelName
			}
		}
	}

	result := make([]codetemplate.IDAttribute, 0, len(idAttrs))
	for _, name := range idAttrs {
		pascal, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("id attribute %q has no matching schema field or read path param", name)
		}
		result = append(result, codetemplate.IDAttribute{
			SchemaName:     name,
			PascalCaseName: pascal,
		})
	}
	return result, nil
}
