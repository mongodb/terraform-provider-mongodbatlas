package codespec

import (
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/pb33f/go-yaml"
	high "github.com/pb33f/libopenapi/datamodel/high/v3"
	low "github.com/pb33f/libopenapi/datamodel/low/v3"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/config"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/openapi"
)

const InternalResourceSuffix = "_api"

// conversionOptions carries the settings threaded through the spec-to-codespec conversion.
type conversionOptions struct {
	ResourceName string
	// TargetEnv is the environment generation targets for x-xgen-hidden-env filtering.
	// Defaults to "prod"; any other value is an escape hatch for early development.
	TargetEnv string
}

// Option customizes the behavior of ToCodeSpecModel.
type Option func(*conversionOptions)

// WithTargetEnv sets the environment generation targets for the x-xgen-hidden-env filter, instead
// of the default "prod". A non-prod value (e.g. `dev` for early development against the cloud-dev
// spec or unfiltered MMS branch/PR specs) keeps elements hidden for prod; elements hidden for the
// target environment are still dropped. Never use for released resources.
func WithTargetEnv(env string) Option {
	return func(o *conversionOptions) {
		o.TargetEnv = env
	}
}

func ToCodeSpecModel(atlasAdminAPISpecFilePath, configPath string, resourceName *string, resourceTier *ResourceTier, opts ...Option) (*Model, error) {
	conversionOpts := &conversionOptions{}
	for _, opt := range opts {
		opt(conversionOpts)
	}
	// the single defaulting point for the target environment: an empty value (unset or set
	// explicitly) means the default "prod" behavior, never a partial silent hide.
	if conversionOpts.TargetEnv == "" {
		conversionOpts.TargetEnv = DefaultTargetEnv
	}
	if resourceName != nil {
		conversionOpts.ResourceName = *resourceName
	}
	if conversionOpts.TargetEnv != DefaultTargetEnv {
		log.Printf("[WARN] Target environment is %q: elements hidden in prod are included in the generated models; never use these models for released resources", conversionOpts.TargetEnv)
	}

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
		// per-resource copy of the conversion options, so logs and messages name this resource
		resourceOpts := *conversionOpts
		resourceOpts.ResourceName = name
		// find resource operations, schemas, etc from OAS
		oasResource, err := getAPISpecResource(&apiSpec.Model, &resourceConfig, &resourceOpts)
		if err != nil {
			return nil, fmt.Errorf("unable to get APISpecResource schema: %v", err)
		}
		// map OAS resource model to CodeSpecModel
		resource, err := apiSpecResourceToCodeSpecModel(oasResource, &resourceConfig, &resourceOpts)
		if err != nil {
			return nil, fmt.Errorf("unable to map to code spec model for %s: %w", name, err)
		}

		// Generate DataSources only when datasources block is defined in config
		if resourceConfig.DataSources != nil {
			dataSources, err := apiSpecToDataSourcesModel(&apiSpec.Model, &resourceConfig, &resourceOpts)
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

func apiSpecResourceToCodeSpecModel(oasResource APISpecResource, resourceConfig *config.Resource, opts *conversionOptions) (*Resource, error) {
	name := opts.ResourceName // set per-resource by ToCodeSpecModel
	createOp := oasResource.CreateOp
	updateOp := oasResource.UpdateOp
	readOp := oasResource.ReadOp

	var createPathParams Attributes
	if createOp != nil {
		var err error
		createPathParams, err = pathParamsToAttributes(createOp, opts)
		if err != nil {
			return nil, err
		}
	}

	var configuredVersion *string
	if resourceConfig.VersionHeader != "" {
		configuredVersion = &resourceConfig.VersionHeader
	}

	var createRequestAttributes, updateRequestAttributes, createResponseAttributes, readResponseAttributes Attributes
	var requestDisc, responseDisc *Discriminator
	var err error

	if resourceConfig.Create != nil && !resourceConfig.Create.SchemaIgnore && createOp != nil {
		createRequestAttributes, requestDisc, err = opRequestToAttributes(createOp, configuredVersion, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to process create request attributes for %s: %w", name, err)
		}
		createResponseAttributes, _, err = opResponseToAttributes(createOp, configuredVersion, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to process create response attributes for %s: %w", name, err)
		}
	}

	if resourceConfig.Update != nil && !resourceConfig.Update.SchemaIgnore {
		updateRequestAttributes, _, err = opRequestToAttributes(updateOp, configuredVersion, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to process update request attributes for %s: %w", name, err)
		}
	}
	if resourceConfig.Read != nil && !resourceConfig.Read.SchemaIgnore && readOp != nil {
		readResponseAttributes, responseDisc, err = opResponseToAttributes(readOp, configuredVersion, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to process read response attributes for %s: %w", name, err)
		}
	}

	attributes := mergeAttributes(&attributeDefinitionSources{
		createPathParams: createPathParams,
		createRequest:    createRequestAttributes,
		updateRequest:    updateRequestAttributes,
		createResponse:   createResponseAttributes,
		readResponse:     readResponseAttributes,
	}, name)
	rootDiscriminator := MergeDiscriminators(requestDisc, responseDisc, true, name)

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

// pathParamsToAttributes converts path parameters to attributes. With the default target env
// (prod), a path parameter hidden in prod cannot be dropped (the URL keeps `{param}`), so it fails
// generation instead of being skipped. With a non-prod target env, the parameter is kept and logged.
func pathParamsToAttributes(createOp *high.Operation, opts *conversionOptions) (Attributes, error) {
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

		// skips parameters hidden in the target environment by the upstream x-xgen-hidden-env
		// environment filter, same rule as properties: both prod and internal resources are
		// generated from the public prod spec.
		if s.IsHiddenForEnv(opts.TargetEnv) {
			return nil, fmt.Errorf("path parameter %q of resource %s is hidden in %q environment per %s extension and cannot be dropped from the URL", param.Name, opts.ResourceName, opts.TargetEnv, hiddenEnvExtensionKey)
		}
		// with a non-prod target environment, elements hidden in prod are included on purpose;
		// log each one so it stays visible what is being generated beyond the public spec.
		if opts.TargetEnv != DefaultTargetEnv && s.IsHiddenForEnv(DefaultTargetEnv) {
			log.Printf("[INFO] Including path parameter %q of resource %s: hidden in prod environment but target environment is %q", param.Name, opts.ResourceName, opts.TargetEnv)
		}

		paramName := param.Name
		s.Schema.Description = param.Description
		parameterAttribute, err := s.buildResourceAttr(opts, paramName, "", Required, false)
		if err != nil {
			log.Printf("[WARN] Path param %s could not be mapped: %s", paramName, err)
			continue
		}
		pathAttributes = append(pathAttributes, *parameterAttribute)
	}
	return pathAttributes, nil
}

func queryParamsToAttributes(op *high.Operation, opts *conversionOptions) (Attributes, error) {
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

		// skips parameters hidden in the target environment by the upstream x-xgen-hidden-env
		// environment filter, same rule as properties: both prod and internal resources are
		// generated from the public prod spec.
		if s.IsHiddenForEnv(opts.TargetEnv) {
			log.Printf("[WARN] Ignoring query parameter %q of resource %s: hidden in %q environment per %s extension", param.Name, opts.ResourceName, opts.TargetEnv, hiddenEnvExtensionKey)
			continue
		}
		// with a non-prod target environment, elements hidden in prod are included on purpose;
		// log each one so it stays visible what is being generated beyond the public spec.
		if opts.TargetEnv != DefaultTargetEnv && s.IsHiddenForEnv(DefaultTargetEnv) {
			log.Printf("[INFO] Including query parameter %q of resource %s: hidden in prod environment but target environment is %q", param.Name, opts.ResourceName, opts.TargetEnv)
		}

		paramName := param.Name
		s.Schema.Description = param.Description
		parameterAttribute, err := s.buildResourceAttr(opts, paramName, "", Optional, false)
		if err != nil {
			// Hard-fail generation on malformed extensions; other mapping failures stay tolerant.
			if errors.Is(err, ErrInvalidArraySemantic) {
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

func opRequestToAttributes(op *high.Operation, configuredVersion *string, opts *conversionOptions) (Attributes, *Discriminator, error) {
	if op == nil {
		return nil, nil, nil
	}
	requestSchema, err := buildSchemaFromRequest(op, configuredVersion)
	if err != nil {
		return nil, nil, fmt.Errorf("request schema could not be mapped (OperationId: %s): %w", op.OperationId, err)
	}

	requestAttributes, err := buildResourceAttrs(requestSchema, opts, "", true)
	if err != nil {
		return nil, nil, fmt.Errorf("request attributes could not be mapped (OperationId: %s): %w", op.OperationId, err)
	}

	return requestAttributes, extractDiscriminator(opts, requestSchema), nil
}

func opResponseToAttributes(op *high.Operation, configuredVersion *string, opts *conversionOptions) (Attributes, *Discriminator, error) {
	responseSchema, err := buildSchemaFromResponse(op, configuredVersion)
	if err != nil {
		if errors.Is(err, errSchemaNotFound) {
			log.Printf("[INFO] Operation response body schema not found (OperationId: %s)", op.OperationId)
		} else {
			log.Printf("[WARN] Operation response body schema could not be mapped (OperationId: %s): %s", op.OperationId, err)
		}
		return nil, nil, nil
	}
	responseAttributes, err := buildResourceAttrs(responseSchema, opts, "", false)
	if err != nil {
		// Hard-fail generation on malformed extensions; other mapping failures stay tolerant.
		if errors.Is(err, ErrInvalidArraySemantic) {
			return nil, nil, fmt.Errorf("response attributes could not be mapped (OperationId: %s): %w", op.OperationId, err)
		}
		log.Printf("[WARN] Operation response body schema could not be mapped (OperationId: %s): %s", op.OperationId, err)
		return nil, nil, nil
	}
	return responseAttributes, extractDiscriminator(opts, responseSchema), nil
}

func getAPISpecResource(spec *high.Document, resourceConfig *config.Resource, opts *conversionOptions) (APISpecResource, error) {
	var errResult error
	var resourceDeprecationMsg *string

	createOp, err := extractOp(spec.Paths, resourceConfig.Create, opts)
	if err != nil {
		errResult = errors.Join(errResult, fmt.Errorf("unable to extract '%s.create' operation: %w", opts.ResourceName, err))
	}
	readOp, err := extractOp(spec.Paths, resourceConfig.Read, opts)
	if err != nil {
		errResult = errors.Join(errResult, fmt.Errorf("unable to extract '%s.read' operation: %w", opts.ResourceName, err))
	}
	updateOp, err := extractOp(spec.Paths, resourceConfig.Update, opts)
	if err != nil {
		errResult = errors.Join(errResult, fmt.Errorf("unable to extract '%s.update' operation: %w", opts.ResourceName, err))
	}
	deleteOp, err := extractOp(spec.Paths, resourceConfig.Delete, opts)
	if err != nil {
		errResult = errors.Join(errResult, fmt.Errorf("unable to extract '%s.delete' operation: %w", opts.ResourceName, err))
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

func extractOp(paths *high.Paths, apiOp *config.APIOperation, opts *conversionOptions) (*high.Operation, error) {
	if apiOp == nil {
		return nil, nil
	}

	if paths == nil || paths.PathItems == nil || paths.PathItems.GetOrZero(apiOp.Path) == nil {
		return nil, fmt.Errorf("path '%s' not found in OpenAPI spec", apiOp.Path)
	}

	pathItem, _ := paths.PathItems.Get(apiOp.Path)

	op, err := extractOpFromPathItem(pathItem, apiOp)
	if err != nil {
		return nil, err
	}

	// an operation hidden in the target environment by the upstream x-xgen-hidden-env environment
	// filter cannot be dropped (the resource needs it), so generation fails loudly instead of
	// generating a resource that calls a non-public endpoint. Same rule for every resource tier:
	// both prod and internal resources are generated from the public prod spec. With a non-prod
	// target environment (early development against dev or MMS specs), operations hidden in prod
	// are kept and logged instead.
	if op != nil && operationIsHiddenInEnv(op, opts.TargetEnv) {
		return nil, fmt.Errorf("operation %q of resource %s is hidden in %q environment per %s extension", op.OperationId, opts.ResourceName, opts.TargetEnv, hiddenEnvExtensionKey)
	}
	if op != nil && opts.TargetEnv != DefaultTargetEnv && operationIsHiddenInEnv(op, DefaultTargetEnv) {
		log.Printf("[INFO] Including operation %q of resource %s: hidden in prod environment but target environment is %q", op.OperationId, opts.ResourceName, opts.TargetEnv)
	}

	return op, nil
}

// operationIsHiddenInEnv reports whether the operation is annotated with the
// x-xgen-hidden-env extension hiding it in the given environment, using the same `{envs: ...}`
// shape as the schema-level extension. Only operation-level markers are checked: path-item-level
// markers are not inspected (no such markers exist in the upstream spec today).
func operationIsHiddenInEnv(op *high.Operation, env string) bool {
	if op.Extensions == nil {
		return false
	}
	node, ok := op.Extensions.Get(hiddenEnvExtensionKey)
	if !ok || node == nil {
		return false
	}
	tokens, decodeOK := envTokensFromOperationNode(node)
	if !decodeOK {
		log.Printf("[WARN] Malformed %s extension on operation %q, treating it as hidden in %q (fail closed)", hiddenEnvExtensionKey, op.OperationId, env)
		return true
	}
	return hiddenEnvTokensMatch(tokens, env)
}

// envTokensFromOperationNode decodes the x-xgen-hidden-env extension value on an operation.
func envTokensFromOperationNode(node *yaml.Node) ([]string, bool) {
	var ext struct {
		Envs yaml.Node `yaml:"envs"`
	}
	if err := node.Decode(&ext); err != nil {
		log.Printf("[WARN] Failed to decode %s extension: %s", hiddenEnvExtensionKey, err)
		return nil, false
	}
	return envTokensFromNode(&ext.Envs)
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
func apiSpecToDataSourcesModel(spec *high.Document, resourceConfig *config.Resource, opts *conversionOptions) (*DataSources, error) {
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
		oasReadOp, err := extractOp(spec.Paths, dsConfig.Read, opts)
		if err != nil {
			return nil, fmt.Errorf("unable to extract data source read operation: %w", err)
		}

		readResponseAttributes, singularDisc, err := opResponseToAttributes(oasReadOp, configuredVersion, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to process data source read response attributes: %w", err)
		}
		pathParams, err := pathParamsToAttributes(oasReadOp, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to process data source read path params: %w", err)
		}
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
		oasListOp, err := extractOp(spec.Paths, dsConfig.List, opts)
		if err != nil {
			return nil, fmt.Errorf("unable to extract data source read operation: %w", err)
		}

		readResponseAttributes, pluralDisc, err := opResponseToAttributes(oasListOp, configuredVersion, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to process data source list response attributes: %w", err)
		}
		params, err := pathParamsToAttributes(oasListOp, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to process data source list path params: %w", err)
		}
		queryParams, err := queryParamsToAttributes(oasListOp, opts)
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
