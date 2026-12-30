package datasource

import (
	"fmt"
	"go/format"
	"strings"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/stringcase"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/gofilegen/codetemplate"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/gofilegen/resource"
)

func GenerateGoCode(input *codespec.Resource) ([]byte, error) {
	if input.DataSources == nil || input.DataSources.Operations.Read == nil {
		return nil, fmt.Errorf("data source read operation is required for %s", input.Name)
	}

	readOp := input.DataSources.Operations.Read
	pathParams := resource.GetPathParams(readOp.Path)
	listItem, err := resource.ToListItem(readOp.ListItem, input.DataSources.Singular)
	if err != nil {
		return nil, fmt.Errorf("data source %s: %w", input.Name, err)
	}

	tmplInputs := codetemplate.DataSourceFileInputs{
		ListItem:       listItem,
		PackageName:    input.PackageName,
		DataSourceName: input.Name,
		VersionHeader:  input.DataSources.Operations.VersionHeader,
		ReadPath:       readOp.Path,
		ReadMethod:     readOp.HTTPMethod,
		PathParams:     pathParams,
	}
	result := codetemplate.ApplyDataSourceFileTemplate(&tmplInputs)

	formattedResult, err := format.Source(result.Bytes())
	if err != nil {
		return nil, fmt.Errorf("failed to format generated Go code (data source): %w", err)
	}
	return formattedResult, nil
}

// GeneratePluralGoCode generates the plural_data_source.go file for list-based data sources
func GeneratePluralGoCode(input *codespec.Resource) ([]byte, error) {
	if input.DataSources == nil || input.DataSources.Operations.List == nil {
		return nil, fmt.Errorf("data source list operation is required for plural data source %s", input.Name)
	}

	listOp := input.DataSources.Operations.List
	pathParams := resource.GetPathParams(listOp.Path)
	queryParams := getQueryParams(input.DataSources.Plural.Attributes, pathParams)

	tmplInputs := codetemplate.PluralDataSourceFileInputs{
		PackageName:    input.PackageName,
		DataSourceName: pluralizeName(input.Name),
		VersionHeader:  input.DataSources.Operations.VersionHeader,
		ReadPath:       listOp.Path,
		ReadMethod:     listOp.HTTPMethod,
		PathParams:     pathParams,
		QueryParams:    queryParams,
	}
	result := codetemplate.ApplyPluralDataSourceFileTemplate(&tmplInputs)

	formattedResult, err := format.Source(result.Bytes())
	if err != nil {
		return nil, fmt.Errorf("failed to format generated Go code (plural data source): %w", err)
	}
	return formattedResult, nil
}

// pluralizeName converts a resource name to its plural form for data sources.
// For names ending with "_api", it inserts "s" before "_api".
// E.g., "stream_instance_api" becomes "stream_instances_api"
// This approach may not always be correct & should be improved in the future, for example,
// "resource_policy_api" becomes "resource_policys_api" instead of "resource_policies_api"
func pluralizeName(name string) string {
	const apiSuffix = "_api"

	if strings.HasSuffix(name, apiSuffix) {
		return name[:len(name)-len(apiSuffix)] + "s" + apiSuffix
	}
	return name + "s"
}

// getQueryParams extracts query parameters from plural data source attributes.
// Assumption: query parameters are the optional top-level attributes, and the required ones that are not path params
// (a required query param keeps the optional computability from codegen unless overridden as required).
func getQueryParams(attributes codespec.Attributes, pathParams []codetemplate.Param) []codetemplate.Param {
	var queryParams []codetemplate.Param
	isPathParam := make(map[string]bool, len(pathParams))
	for _, param := range pathParams {
		isPathParam[param.PascalCaseName] = true
	}

	for i := range attributes {
		computability := attributes[i].ComputedOptionalRequired
		requiredQueryParam := computability == codespec.Required && !isPathParam[attributes[i].TFModelName]
		if computability == codespec.Optional || requiredQueryParam {
			param := codetemplate.Param{
				PascalCaseName: stringcase.Capitalize(attributes[i].TFModelName),
				CamelCaseName:  attributes[i].APIName,
			}
			queryParams = append(queryParams, param)
		}
	}

	return queryParams
}
