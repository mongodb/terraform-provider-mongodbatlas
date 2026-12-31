package codespec

import (
	"errors"
	"fmt"
	"log"
	"strings"

	high "github.com/pb33f/libopenapi/datamodel/high/v3"
	low "github.com/pb33f/libopenapi/datamodel/low/v3"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/config"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/openapi"
)

const InternalResourceSuffix = "_api"

func ToCodeSpecModel(atlasAdminAPISpecFilePath, configPath string, resourceName *string, resourceTier *ResourceTier) (*Model, error) {
	apiSpec, err := openapi.ParseAtlasAdminAPI(atlasAdminAPISpecFilePath)
	if err != nil {
		return nil, fmt.Errorf("unable to parse Atlas Admin API: %v", err)
	}

	configModel, err := config.ParseGenConfigYAML(configPath)
	if err != nil {
		return nil, fmt.Errorf("unable to parse config file: %v", err)
	}

	resourceConfigsToIterate := configModel.Resources
	if resourceName != nil { // only generate a specific resource
		resource, ok := configModel.Resources[*resourceName]
		if !ok {
			log.Printf("[INFO] Resource %s not found in config file, skipping model generation", *resourceName)
			return &Model{}, nil
		}
		resourceConfigsToIterate = map[string]config.Resource{
			*resourceName: resource,
		}
	}
	resourceConfigsToIterate = filterResourceConfigsByTier(resourceConfigsToIterate, resourceTier)

	if err := validateRequiredOperations(resourceConfigsToIterate); err != nil {
		return nil, err
	}

	var resources []Resource
	for name := range resourceConfigsToIterate {
		resourceConfig := resourceConfigsToIterate[name]
		log.Printf("[INFO] Generating resource model: %s", name)
		// find resource operations, schemas, etc from OAS
		oasResource, err := getAPISpecResource(&apiSpec.Model, &resourceConfig, name)
		if err != nil {
			return nil, fmt.Errorf("unable to get APISpecResource schema: %v", err)
		}
		// map OAS resource model to CodeSpecModel
		resource, err := apiSpecResourceToCodeSpecModel(oasResource, &resourceConfig, name)
		if err != nil {
			return nil, fmt.Errorf("unable to map to code spec model for %s: %w", name, err)
		}

		// Generate DataSources only when datasources block is defined in config
		if resourceConfig.DataSources != nil {
			dataSources, err := apiSpecToDataSourcesModel(&apiSpec.Model, &resourceConfig, name)
			if err != nil {
				return nil, fmt.Errorf("unable to map to data sources model for %s: %w", name, err)
			}
			resource.DataSources = dataSources
			log.Printf("[INFO] Generated data sources model for: %s", name)
		}

		resources = append(resources, *resource)
	}

	return &Model{Resources: resources}, nil
}

func filterResourceConfigsByTier(resourceConfigs map[string]config.Resource, resourceTier *ResourceTier) map[string]config.Resource {
	if resourceTier == nil {
		return resourceConfigs // no tier filter, return all resource configs
	}
	filteredResourceConfigs := map[string]config.Resource{}
	for name := range resourceConfigs {
		resourceConfig := resourceConfigs[name]
		isInternal := strings.HasSuffix(name, InternalResourceSuffix)
		switch *resourceTier {
		case ResourceTierInternal:
			if isInternal {
				filteredResourceConfigs[name] = resourceConfig
			}
		case ResourceTierProd:
			if !isInternal {
				filteredResourceConfigs[name] = resourceConfig
			}
		}
	}
	return filteredResourceConfigs
}

func validateRequiredOperations(resourceConfigs map[string]config.Resource) error {
	var validationErrors []error
	for name := range resourceConfigs {
		resourceConfig := resourceConfigs[name]
		dataSourceOnly := resourceConfig.Create == nil && resourceConfig.Read == nil && resourceConfig.DataSources != nil

		if !dataSourceOnly {
			if resourceConfig.Create == nil {
				validationErrors = append(validationErrors, fmt.Errorf("resource %s missing Create operation in config file", name))
			}
			if resourceConfig.Read == nil {
				validationErrors = append(validationErrors, fmt.Errorf("resource %s missing Read operation in config file", name))
			}
		}

		// Validate that if datasources block is configured, at least one of Read or List operation must be present
		if resourceConfig.DataSources != nil {
			if resourceConfig.DataSources.Read == nil && resourceConfig.DataSources.List == nil {
				validationErrors = append(validationErrors, fmt.Errorf("resource %s missing datasources Read or List operation in config file", name))
			}
		}
	}
	if len(validationErrors) > 0 {
		return errors.Join(validationErrors...)
	}
	return nil
}

func apiSpecResourceToCodeSpecModel(oasResource APISpecResource, resourceConfig *config.Resource, name string) (*Resource, error) {
	createOp := oasResource.CreateOp
	updateOp := oasResource.UpdateOp
	readOp := oasResource.ReadOp

	var createPathParams Attributes
	if createOp != nil {
		createPathParams = pathParamsToAttributes(createOp)
	}

	var configuredVersion *string
	if resourceConfig.VersionHeader != "" {
		configuredVersion = &resourceConfig.VersionHeader
	}

	var createRequestAttributes, updateRequestAttributes, createResponseAttributes, readResponseAttributes Attributes
	var createRequestDisc, updateRequestDisc, createResponseDisc, readResponseDisc *Discriminator
	var err error

	if resourceConfig.Create != nil && !resourceConfig.Create.SchemaIgnore && createOp != nil {
		createRequestAttributes, createRequestDisc, err = opRequestToAttributes(createOp, configuredVersion, name)
		if err != nil {
			return nil, fmt.Errorf("failed to process create request attributes for %s: %w", name, err)
		}
		createResponseAttributes, createResponseDisc, err = opResponseToAttributes(createOp, configuredVersion, name)
		if err != nil {
			return nil, fmt.Errorf("failed to process create response attributes for %s: %w", name, err)
		}
	}

	if resourceConfig.Update != nil && !resourceConfig.Update.SchemaIgnore {
		updateRequestAttributes, updateRequestDisc, err = opRequestToAttributes(updateOp, configuredVersion, name)
		if err != nil {
			return nil, fmt.Errorf("failed to process update request attributes for %s: %w", name, err)
		}
	}
	if resourceConfig.Read != nil && !resourceConfig.Read.SchemaIgnore && readOp != nil {
		readResponseAttributes, readResponseDisc, err = opResponseToAttributes(readOp, configuredVersion, name)
		if err != nil {
			return nil, fmt.Errorf("failed to process read response attributes for %s: %w", name, err)
		}
	}

	attributes, err := mergeAttributes(&attributeDefinitionSources{
		createPathParams: createPathParams,
		createRequest:    createRequestAttributes,
		updateRequest:    updateRequestAttributes,
		createResponse:   createResponseAttributes,
		readResponse:     readResponseAttributes,
	}, name)
	if err != nil {
		return nil, fmt.Errorf("failed to merge attributes for %s: %w", name, err)
	}
	// The root discriminator merges the same sources in the same order as the attributes: request
	// sources contribute required attributes, response sources only allowed ones.
	setFromRequest(createRequestDisc, true)
	rootDiscriminator, err := MergeDiscriminators(createRequestDisc, updateRequestDisc, false, name, "")
	if err == nil {
		rootDiscriminator, err = MergeDiscriminators(rootDiscriminator, createResponseDisc, true, name, "")
	}
	if err == nil {
		rootDiscriminator, err = MergeDiscriminators(rootDiscriminator, readResponseDisc, true, name, "")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to merge discriminators for %s: %w", name, err)
	}
	// Request provenance is merge-time state only; reset it so the model doesn't carry it.
	setFromRequest(rootDiscriminator, false)
	for i := range attributes {
		setAttrDiscriminatorsFromRequest(&attributes[i], false)
	}

	var schema *Schema
	if createOp != nil || readOp != nil || updateOp != nil {
		schema = &Schema{
			ExpandedModel:      resourceConfig.SchemaOptions.ExpandedModel,
			Description:        oasResource.Description,
			DeprecationMessage: resourceConfig.DeprecationMessage,
			Discriminator:      rootDiscriminator,
			Attributes:         attributes,
		}
	}

	operations := getOperationsFromConfig(resourceConfig)
	if operations.VersionHeader == "" && readOp != nil { // version was not defined in config file
		operations.VersionHeader = newestResponseVersionHeader(readOp)
	}

	var moveState *MoveState
	if resourceConfig.MoveState != nil {
		if len(resourceConfig.MoveState.SourceResources) == 0 {
			return nil, fmt.Errorf("resource %s missing source_resources for move_state in config file", name)
		}
		moveState = &MoveState{SourceResources: resourceConfig.MoveState.SourceResources}
	}

	resource := &Resource{
		Name:         name,
		PackageName:  strings.ReplaceAll(name, "_", ""),
		Schema:       schema,
		MoveState:    moveState,
		Operations:   operations,
		IDAttributes: resourceConfig.IDAttributes,
	}

	if err := ApplyTransformationsToResource(resourceConfig, resource); err != nil {
		return nil, err
	}

	return resource, nil
}

// newestResponseVersionHeader returns the media type of the newest version of the operation's 200 response (read and list operations).
// It uses the same newest-version selection as the schema generated when version_header is not configured,
// so the request header is for the version the schema was derived from. Returns "" if there is no 200 response content.
func newestResponseVersionHeader(op *high.Operation) string {
	okResponse, ok := op.Responses.Codes.Get(OASResponseCodeOK)
	if !ok {
		return ""
	}
	key, _ := newestMediaType(okResponse.Content)
	return key
}

func getOperationsFromConfig(resourceConfig *config.Resource) APIOperations {
	return APIOperations{
		Create:        operationConfigToModel(resourceConfig.Create),
		Read:          operationConfigToModel(resourceConfig.Read),
		Update:        operationConfigToModel(resourceConfig.Update),
		Delete:        operationConfigToModel(resourceConfig.Delete),
		VersionHeader: resourceConfig.VersionHeader,
	}
}

func operationConfigToModel(opConfig *config.APIOperation) *APIOperation {
	if opConfig == nil {
		return nil
	}
	return &APIOperation{
		HTTPMethod:        opConfig.Method,
		Path:              opConfig.Path,
		Wait:              waitConfigToModel(opConfig.Wait),
		StaticRequestBody: opConfig.StaticRequestBody,
		ResetsToDefaults:  opConfig.ResetsToDefaults,
	}
}

func waitConfigToModel(waitConfig *config.Wait) *Wait {
	if waitConfig == nil {
		return nil
	}
	return &Wait{
		StateProperty:            waitConfig.StateProperty,
		ErrorDescriptionProperty: waitConfig.ErrorDescriptionProperty,
		PendingStates:            waitConfig.PendingStates,
		TargetStates:             waitConfig.TargetStates,
		TimeoutSeconds:           waitConfig.TimeoutSeconds,
		MinTimeoutSeconds:        waitConfig.MinTimeoutSeconds,
		DelaySeconds:             waitConfig.DelaySeconds,
	}
}

func pathParamsToAttributes(createOp *high.Operation) Attributes {
	pathParams := createOp.Parameters

	pathAttributes := Attributes{}
	for _, param := range pathParams {
		if param.In != OASPathParam {
			continue
		}

		s, err := BuildSchema(param.Schema)
		if err != nil {
			continue
		}

		paramName := param.Name
		s.Schema.Description = param.Description
		parameterAttribute, err := s.buildResourceAttr(paramName, "", Required, false, "", "")
		if err != nil {
			log.Printf("[WARN] Path param %s could not be mapped: %s", paramName, err)
			continue
		}
		pathAttributes = append(pathAttributes, *parameterAttribute)
	}
	return pathAttributes
}

func queryParamsToAttributes(op *high.Operation) (Attributes, error) {
	if op == nil {
		return Attributes{}, nil
	}

	queryParams := op.Parameters

	queryAttributes := Attributes{}
	for _, param := range queryParams {
		if param.In != OASQueryParam {
			continue
		}

		s, err := BuildSchema(param.Schema)
		if err != nil {
			continue
		}

		paramName := param.Name
		s.Schema.Description = param.Description
		parameterAttribute, err := s.buildResourceAttr(paramName, "", Optional, false, "", "")
		if err != nil {
			// Hard-fail generation on malformed extensions; other mapping failures stay tolerant.
			if errors.Is(err, ErrInvalidArraySemantic) || errors.Is(err, ErrInvalidDiscriminator) {
				return nil, fmt.Errorf("query param %s could not be mapped: %w", paramName, err)
			}
			log.Printf("[WARN] Query param %s could not be mapped: %s", paramName, err)
			continue
		}

		// Query params are never returned in API responses.
		// When the spec defines a default, these are promoted to ComputedOptional.
		// Roll them back to Optional only.
		if parameterAttribute.ComputedOptionalRequired == ComputedOptional {
			parameterAttribute.ComputedOptionalRequired = Optional
		}

		queryAttributes = append(queryAttributes, *parameterAttribute)
	}
	return queryAttributes, nil
}

func opRequestToAttributes(op *high.Operation, configuredVersion *string, resourceName string) (Attributes, *Discriminator, error) {
	if op == nil {
		return nil, nil, nil
	}
	requestSchema, err := buildSchemaFromRequest(op, configuredVersion)
	if err != nil {
		return nil, nil, fmt.Errorf("request schema could not be mapped (OperationId: %s): %w", op.OperationId, err)
	}

	requestAttributes, err := buildResourceAttrs(requestSchema, "", true, resourceName, "")
	if err != nil {
		return nil, nil, fmt.Errorf("request attributes could not be mapped (OperationId: %s): %w", op.OperationId, err)
	}

	requestDisc, err := extractDiscriminator(requestSchema, resourceName, "")
	if err != nil {
		return nil, nil, fmt.Errorf("request discriminator could not be mapped (OperationId: %s): %w", op.OperationId, err)
	}
	return requestAttributes, requestDisc, nil
}

func opResponseToAttributes(op *high.Operation, configuredVersion *string, resourceName string) (Attributes, *Discriminator, error) {
	responseSchema, err := buildSchemaFromResponse(op, configuredVersion)
	if err != nil {
		if errors.Is(err, errSchemaNotFound) {
			log.Printf("[INFO] Operation response body schema not found (OperationId: %s)", op.OperationId)
		} else {
			log.Printf("[WARN] Operation response body schema could not be mapped (OperationId: %s): %s", op.OperationId, err)
		}
		return nil, nil, nil
	}
	responseAttributes, err := buildResourceAttrs(responseSchema, "", false, resourceName, "")
	if err != nil {
		// Hard-fail generation on malformed extensions; other mapping failures stay tolerant.
		if errors.Is(err, ErrInvalidArraySemantic) || errors.Is(err, ErrInvalidDiscriminator) {
			return nil, nil, fmt.Errorf("response attributes could not be mapped (OperationId: %s): %w", op.OperationId, err)
		}
		log.Printf("[WARN] Operation response body schema could not be mapped (OperationId: %s): %s", op.OperationId, err)
		return nil, nil, nil
	}
	responseDisc, err := extractDiscriminator(responseSchema, resourceName, "")
	if err != nil {
		// A misconfigured discriminator must fail generation, not fall back to a tolerant model.
		return nil, nil, fmt.Errorf("response discriminator could not be mapped (OperationId: %s): %w", op.OperationId, err)
	}
	return responseAttributes, responseDisc, nil
}

func getAPISpecResource(spec *high.Document, resourceConfig *config.Resource, name string) (APISpecResource, error) {
	var errResult error
	var resourceDeprecationMsg *string

	createOp, err := extractOp(spec.Paths, resourceConfig.Create)
	if err != nil {
		errResult = errors.Join(errResult, fmt.Errorf("unable to extract '%s.create' operation: %w", name, err))
	}
	readOp, err := extractOp(spec.Paths, resourceConfig.Read)
	if err != nil {
		errResult = errors.Join(errResult, fmt.Errorf("unable to extract '%s.read' operation: %w", name, err))
	}
	updateOp, err := extractOp(spec.Paths, resourceConfig.Update)
	if err != nil {
		errResult = errors.Join(errResult, fmt.Errorf("unable to extract '%s.update' operation: %w", name, err))
	}
	deleteOp, err := extractOp(spec.Paths, resourceConfig.Delete)
	if err != nil {
		errResult = errors.Join(errResult, fmt.Errorf("unable to extract '%s.delete' operation: %w", name, err))
	}

	if readOp != nil && readOp.Deprecated != nil && *readOp.Deprecated {
		resourceDeprecationMsg = conversion.StringPtr(DefaultDeprecationMsg)
	}

	description := getDescription(createOp)

	return APISpecResource{
		Description:        &description,
		DeprecationMessage: resourceDeprecationMsg,
		CreateOp:           createOp,
		ReadOp:             readOp,
		UpdateOp:           updateOp,
		DeleteOp:           deleteOp,
	}, errResult
}

func extractOp(paths *high.Paths, apiOp *config.APIOperation) (*high.Operation, error) {
	if apiOp == nil {
		return nil, nil
	}

	if paths == nil || paths.PathItems == nil || paths.PathItems.GetOrZero(apiOp.Path) == nil {
		return nil, fmt.Errorf("path '%s' not found in OpenAPI spec", apiOp.Path)
	}

	pathItem, _ := paths.PathItems.Get(apiOp.Path)

	return extractOpFromPathItem(pathItem, apiOp)
}

func extractOpFromPathItem(pathItem *high.PathItem, apiOp *config.APIOperation) (*high.Operation, error) {
	if pathItem == nil || apiOp == nil {
		return nil, fmt.Errorf("pathItem or apiOp cannot be nil")
	}

	switch strings.ToLower(apiOp.Method) {
	case low.PostLabel:
		return pathItem.Post, nil
	case low.GetLabel:
		return pathItem.Get, nil
	case low.PutLabel:
		return pathItem.Put, nil
	case low.DeleteLabel:
		return pathItem.Delete, nil
	case low.PatchLabel:
		return pathItem.Patch, nil
	default:
		return nil, fmt.Errorf("method '%s' not found at OpenAPI path '%s'", apiOp.Method, apiOp.Path)
	}
}

func getDescription(createOp *high.Operation) string {
	if createOp != nil {
		return createOp.Description
	}
	return ""
}

// apiSpecToDataSourcesModel creates a DataSources model from the API spec using the datasources config.
// The data source has its own schema options (aliases, overrides, ignores) independent from the resource.
func apiSpecToDataSourcesModel(spec *high.Document, resourceConfig *config.Resource, resourceName string) (*DataSources, error) {
	dsConfig := resourceConfig.DataSources
	if dsConfig == nil {
		return nil, nil // no data source to generate
	}

	// Use resource's version header
	versionHeader := resourceConfig.VersionHeader
	var configuredVersion *string
	if versionHeader != "" {
		configuredVersion = &versionHeader
	}

	var readOp *APIOperation
	var listOp *APIOperation

	ds := &DataSources{
		Operations: APIOperations{
			VersionHeader: versionHeader,
		},
	}

	if dsConfig.Read != nil {
		oasReadOp, err := extractOp(spec.Paths, dsConfig.Read)
		if err != nil {
			return nil, fmt.Errorf("unable to extract data source read operation: %w", err)
		}

		readResponseAttributes, singularDisc, err := opResponseToAttributes(oasReadOp, configuredVersion, resourceName)
		if err != nil {
			return nil, fmt.Errorf("failed to process data source read response attributes: %w", err)
		}
		pathParams := pathParamsToAttributes(oasReadOp)
		singularAttributes := mergeDataSourceAttributes(pathParams, readResponseAttributes, dsConfig.SchemaOptions.Aliases)

		readOp = &APIOperation{
			HTTPMethod: dsConfig.Read.Method,
			Path:       dsConfig.Read.Path,
		}

		ds.Singular = &Schema{
			ExpandedModel:      dsConfig.SchemaOptions.ExpandedModel,
			Description:        &oasReadOp.Description,
			DeprecationMessage: resourceConfig.DeprecationMessage,
			Discriminator:      singularDisc,
			Attributes:         singularAttributes,
		}

		if conversion.IsEmpty(configuredVersion) {
			versionHeader = newestResponseVersionHeader(oasReadOp)
		}
	}

	if dsConfig.List != nil {
		oasListOp, err := extractOp(spec.Paths, dsConfig.List)
		if err != nil {
			return nil, fmt.Errorf("unable to extract data source read operation: %w", err)
		}

		readResponseAttributes, pluralDisc, err := opResponseToAttributes(oasListOp, configuredVersion, resourceName)
		if err != nil {
			return nil, fmt.Errorf("failed to process data source list response attributes: %w", err)
		}
		params := pathParamsToAttributes(oasListOp)
		queryParams, err := queryParamsToAttributes(oasListOp)
		if err != nil {
			return nil, fmt.Errorf("failed to process data source list query params: %w", err)
		}
		params = append(params, queryParams...)
		pluralAttributes := mergeDataSourceAttributes(params, readResponseAttributes, dsConfig.SchemaOptions.Aliases)

		listOp = &APIOperation{
			HTTPMethod: dsConfig.List.Method,
			Path:       dsConfig.List.Path,
		}

		ds.Plural = &Schema{
			ExpandedModel:      dsConfig.SchemaOptions.ExpandedModel,
			Description:        &oasListOp.Description,
			DeprecationMessage: resourceConfig.DeprecationMessage,
			Discriminator:      pluralDisc,
			Attributes:         pluralAttributes,
		}

		if conversion.IsEmpty(configuredVersion) {
			versionHeader = newestResponseVersionHeader(oasListOp)
		}
	}

	ds.Operations.Read = readOp
	ds.Operations.List = listOp
	ds.Operations.VersionHeader = versionHeader

	// Apply aliasing and schema transformations post-merge
	if err := ApplyTransformationsToDataSources(dsConfig, ds); err != nil {
		return nil, fmt.Errorf("failed to apply data source transformations: %w", err)
	}

	return ds, nil
}
