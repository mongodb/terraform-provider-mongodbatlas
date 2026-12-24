package codespec

import (
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/stringcase"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/config"
)

var commonIgnoredAttributes = []string{"total_count", "envelope", "items_per_page", "page_num", "links", "pretty", "include_count"}

const pluralResultsPrefix = "results."

const DeleteOnCreateTimeoutDescription = "Indicates whether to delete the resource being created if a timeout is reached when waiting for completion. " +
	"When set to `true` and timeout occurs, it triggers the deletion and returns immediately without waiting for " +
	"deletion to complete. When set to `false`, the timeout will not trigger resource deletion. If you suspect a " +
	"transient error when the value is `true`, wait before retrying to allow resource deletion to finish. Default is `true`."

func ApplyTransformationsToResource(resourceConfig *config.Resource, resource *Resource) error {
	if resource == nil || resource.Schema == nil {
		return nil
	}
	parentPaths := &attrPaths{schemaPath: "", apiPath: ""}
	if err := applyAttributeTransformationsList(resourceConfig.SchemaOptions, &resource.Schema.Attributes, resource.Schema.Discriminator, parentPaths, resourceTransformations); err != nil {
		return fmt.Errorf("failed to apply attribute transformations: %w", err)
	}
	applyAliasToDiscriminator(resourceConfig.SchemaOptions.Aliases, resource.Schema.Discriminator, &resource.Schema.Attributes)
	if err := pruneDiscriminatorTypes(resource.Schema.Attributes, resource.Schema.Discriminator, resourceConfig.SchemaOptions.DiscriminatorTypes, resource.Name); err != nil {
		return err
	}
	if err := applyDiscriminatorDefaults(resource.Schema.Discriminator, resource.Schema.Attributes, resourceConfig.SchemaOptions.Overrides, resource.Name); err != nil {
		return err
	}
	applyIgnoreValidatorsToDiscriminators(resource.Schema.Discriminator, resource.Schema.Attributes, resourceConfig.SchemaOptions)
	skipValidationForComputedDiscriminators(resource.Schema.Discriminator, resource.Schema.Attributes)
	applyAliasToPathParams(&resource.Operations, resourceConfig.SchemaOptions.Aliases)
	ApplyDeleteOnCreateTimeoutTransformation(resource)
	ApplyTimeoutTransformation(resource)
	EnhanceDescriptionsWithDiscriminator(resource.Schema.Attributes, resource.Schema.Discriminator, false)
	return nil
}

// ApplyTransformationsToDataSources applies schema transformations and path param aliasing to data sources.
// This mirrors ApplyTransformationsToResource for resources, without timeout-related and create-only transformations.
// Exported for testing purposes.
func ApplyTransformationsToDataSources(dsConfig *config.DataSources, ds *DataSources) error {
	if ds == nil {
		return nil
	}
	if err := rejectDiscriminatorDefaultOverrides(dsConfig.SchemaOptions.Overrides, "singular"); err != nil {
		return err
	}
	if err := applyDSSchemaTransformations(dsConfig.SchemaOptions, ds.Singular); err != nil {
		return fmt.Errorf("failed to apply transformations for singular data source: %w", err)
	}
	pluralOptions := dsConfig.SchemaOptions
	pluralOptions.Overrides = pluralOverrides(dsConfig.SchemaOptions.Overrides, dsConfig.PluralOverrides)
	if err := rejectDiscriminatorDefaultOverrides(pluralOptions.Overrides, "plural"); err != nil {
		return err
	}
	if err := applyDSSchemaTransformations(pluralOptions, ds.Plural); err != nil {
		return fmt.Errorf("failed to apply transformations for plural data source: %w", err)
	}
	applyAliasToPathParams(&ds.Operations, dsConfig.SchemaOptions.Aliases)
	return nil
}

// rejectDiscriminatorDefaultOverrides fails generation when a data source override sets
// discriminator_default: data sources emit no discriminator validation, so the option (which applies
// to resources only) would silently do nothing, and a config override that does nothing must be loud.
func rejectDiscriminatorDefaultOverrides(overrides map[string]config.Override, surface string) error {
	var paths []string
	for path := range overrides {
		if overrides[path].DiscriminatorDefault != "" {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	slices.Sort(paths)
	return fmt.Errorf("discriminator_default set on %q in the %s data source overrides: the option applies to resources only (data sources emit no discriminator validation)",
		strings.Join(paths, ", "), surface)
}

func applyDSSchemaTransformations(schemaOptions config.SchemaOptions, schema *Schema) error {
	if schema == nil {
		return nil
	}
	parentPaths := &attrPaths{schemaPath: "", apiPath: ""}
	if err := applyAttributeTransformationsList(schemaOptions, &schema.Attributes, schema.Discriminator, parentPaths, dataSourceTransformations); err != nil {
		return err
	}
	applyAliasToDiscriminator(schemaOptions.Aliases, schema.Discriminator, &schema.Attributes)
	if err := pruneDiscriminatorTypes(schema.Attributes, schema.Discriminator, schemaOptions.DiscriminatorTypes, ""); err != nil {
		return err
	}
	skipDiscriminator(schema.Discriminator)
	skipValidationForAllNestedDiscriminators(&schema.Attributes)
	EnhanceDescriptionsWithDiscriminator(schema.Attributes, schema.Discriminator, true)
	return nil
}

// pruneDiscriminatorTypes restricts the schema's discriminator(s) to allowed, so generated docs,
// description prefixes, and validation only mention supported types. See
// config.SchemaOptions.DiscriminatorTypes for when to use it and its limitations.
//
// Empty allow-list is a no-op; if no discriminator matches, it errors to catch a typo.
func pruneDiscriminatorTypes(attrs Attributes, disc *Discriminator, allowed []string, resourceName string) error {
	if len(allowed) == 0 {
		return nil
	}
	applied, err := pruneMatchingDiscriminators(attrs, disc, allowed, resourceName, "")
	if err != nil {
		return err
	}
	if !applied {
		return fmt.Errorf("discriminator_types %v matched no discriminator (check the configured type names)", allowed)
	}
	return nil
}

// pruneMatchingDiscriminators walks the schema (root discriminator + nested objects, so it also reaches
// a plural data source's discriminator under `results`) and prunes every discriminator whose mapping
// contains all allowed types. It returns whether at least one discriminator was pruned, which the
// caller uses to detect a typo'd allow-list that matched no discriminator anywhere in the schema.
func pruneMatchingDiscriminators(attrs Attributes, disc *Discriminator, allowed []string, resourceName, parentSchemaPath string) (bool, error) {
	applied := false
	if disc != nil {
		discApplied, err := pruneDiscriminatorMapping(disc, allowed, resourceName, parentSchemaPath)
		if err != nil {
			return false, err
		}
		applied = discApplied
	}
	for i := range attrs {
		if nested := attrs[i].NestedObject(); nested != nil {
			nestedApplied, err := pruneMatchingDiscriminators(nested.Attributes, nested.Discriminator, allowed, resourceName, buildPath(parentSchemaPath, attrs[i].TFSchemaName))
			if err != nil {
				return false, err
			}
			if nestedApplied {
				applied = true
			}
		}
	}
	return applied, nil
}

// pruneDiscriminatorMapping restricts disc.Mapping to allowed, but only when disc contains every allowed
// type; otherwise it leaves disc untouched. Returns whether it pruned.
func pruneDiscriminatorMapping(disc *Discriminator, allowed []string, resourceName, parentSchemaPath string) (bool, error) {
	if disc == nil {
		return false, nil
	}
	allowedSet := make(map[string]bool, len(allowed))
	for _, t := range allowed {
		if _, ok := disc.Mapping[t]; !ok {
			return false, nil // not the target discriminator; leave it untouched
		}
		allowedSet[t] = true
	}
	for key := range disc.Mapping {
		if !allowedSet[key] {
			delete(disc.Mapping, key)
		}
	}
	if disc.DefaultMapping != "" && !allowedSet[disc.DefaultMapping] {
		if resourceName != "" {
			// The spec's default is still meaningful on resources: pruning it away silently would change
			// validation, so the discriminator_types allow-list must include that variant.
			return true, fmt.Errorf("%w: %s: discriminator_types %v removed the default variant %q of discriminator %q; include that variant in discriminator_types",
				ErrInvalidDiscriminator, discriminatorErrContext(resourceName, parentSchemaPath), allowed, disc.DefaultMapping, disc.PropertyName.TFSchemaName)
		}
		// Data sources emit no discriminator validation and do not use the default anywhere
		// (descriptions skip them and their generated schema has no validators), so the stale
		// default is dropped silently.
		disc.DefaultMapping = ""
	}
	return true, nil
}

func applyAliasToDiscriminator(aliases map[string]string, rootDiscriminator *Discriminator, attributes *Attributes) {
	applyAliasesToDiscriminator(rootDiscriminator, aliases, "")
	if attributes != nil {
		applyAliasesToNestedDiscriminators(*attributes, aliases, "")
	}
}

// applyAliasToPathParams replaces path parameter placeholders with their aliased names in all operation paths.
// Works for both resources (Create, Read, Update, Delete) and data sources (Read, List).
func applyAliasToPathParams(operations *APIOperations, aliases map[string]string) {
	if operations == nil {
		return
	}

	for original, alias := range aliases {
		placeholder := fmt.Sprintf("{%s}", original)
		aliasedPlaceholder := fmt.Sprintf("{%s}", alias)

		if operations.Create != nil {
			operations.Create.Path = strings.ReplaceAll(operations.Create.Path, placeholder, aliasedPlaceholder)
		}
		if operations.Read != nil {
			operations.Read.Path = strings.ReplaceAll(operations.Read.Path, placeholder, aliasedPlaceholder)
		}
		if operations.Update != nil {
			operations.Update.Path = strings.ReplaceAll(operations.Update.Path, placeholder, aliasedPlaceholder)
		}
		if operations.Delete != nil {
			operations.Delete.Path = strings.ReplaceAll(operations.Delete.Path, placeholder, aliasedPlaceholder)
		}
		if operations.List != nil {
			operations.List.Path = strings.ReplaceAll(operations.List.Path, placeholder, aliasedPlaceholder)
		}
	}
}

// attrPaths holds both the snake_case path (for overrides) and the camelCase path (for aliases).
// This avoids the lossy conversion from snake to camel case which can cause mismatches with API properties
// that have multiple consecutive uppercase letters (e.g., MongoDBMajorVersion).
type attrPaths struct {
	schemaPath string // snake_case path for overrides (e.g., "replication_specs.region_configs")
	apiPath    string // camelCase path for aliases (e.g., "replicationSpecs.regionConfigs")
}

// AttributeTransformation represents a operation applied to an attribute during traversal.
// Implementations may mutate the attribute in-place.
type AttributeTransformation func(attr *Attribute, paths *attrPaths, schemaOptions config.SchemaOptions) error

var resourceTransformations = []AttributeTransformation{
	aliasTransformation,
	commonRSAndDSOverridesTransformation,
	immutableComputedOverrideTransformation,
	tagsAndLabelsAsMapTypeTransformation,
	createOnlyTransformation,
	requiresReplaceOverrideTransformation,
	requestOnlyRequiredOnCreateTransformation,
}

var dataSourceTransformations = []AttributeTransformation{
	aliasTransformation,
	commonRSAndDSOverridesTransformation,
	tagsAndLabelsAsMapTypeTransformation,
	// Note: resource-specific transformations (createOnly, requiresReplace, requestOnlyRequiredOnCreate, immutableComputed) are excluded for data sources
}

func applyAttributeTransformationsList(schemaOptions config.SchemaOptions, attributes *Attributes, disc *Discriminator, parentPaths *attrPaths, transformationList []AttributeTransformation) error {
	if attributes == nil {
		return nil
	}

	schemaOptions.Ignores = append(schemaOptions.Ignores, commonIgnoredAttributes...)
	ignoredAttrs := getIgnoredAttributesMap(schemaOptions.Ignores)

	var finalAttributes Attributes
	ignoredAPINames := make(map[string]bool)

	for i := range *attributes {
		attr := &(*attributes)[i]
		paths := attrPaths{
			schemaPath: buildPath(parentPaths.schemaPath, attr.TFSchemaName),
			apiPath:    buildPath(parentPaths.apiPath, attr.APIName),
		}

		if shouldIgnoreAttribute(paths.schemaPath, ignoredAttrs) {
			ignoredAPINames[attr.APIName] = true
			continue
		}

		for _, t := range transformationList {
			if err := t(attr, &paths, schemaOptions); err != nil {
				return err
			}
		}

		if nested := attr.NestedObject(); nested != nil {
			if err := applyAttributeTransformationsList(schemaOptions, &nested.Attributes, nested.Discriminator, &paths, transformationList); err != nil {
				return err
			}
		}

		finalAttributes = append(finalAttributes, *attr)
	}

	*attributes = finalAttributes
	pruneIgnoredFromDiscriminator(disc, ignoredAPINames)
	return nil
}

// pruneIgnoredFromDiscriminator removes attributes dropped by `ignores` from the variants of the discriminator
// at the same object level, so the generated validator never references an attribute that is not in the schema.
// Matches on API names, which aliases do not change.
func pruneIgnoredFromDiscriminator(disc *Discriminator, ignoredAPINames map[string]bool) {
	if disc == nil || len(ignoredAPINames) == 0 {
		return
	}
	wasIgnored := func(name DiscriminatorAttrName) bool {
		return ignoredAPINames[name.APIName]
	}
	for key, variant := range disc.Mapping {
		variant.Allowed = slices.DeleteFunc(variant.Allowed, wasIgnored)
		variant.Required = slices.DeleteFunc(variant.Required, wasIgnored)
		// A variant-scoped nested discriminator discriminates a sibling attribute of the same object, so
		// the same ignored attributes can appear in its variants and must be pruned there too: the
		// validator would otherwise require an attribute that is not in the schema.
		pruneIgnoredFromDiscriminator(variant.Discriminator, ignoredAPINames)
		disc.Mapping[key] = variant
	}
}

func buildPath(parentPath, attrName string) string {
	if parentPath == "" {
		return attrName
	}
	return parentPath + "." + attrName
}

func getIgnoredAttributesMap(ignores []string) map[string]bool {
	ignoredAttrs := make(map[string]bool)
	for _, ignoredAttr := range ignores {
		ignoredAttrs[ignoredAttr] = true
	}
	return ignoredAttrs
}

func shouldIgnoreAttribute(attrPathName string, ignoredAttrs map[string]bool) bool {
	return ignoredAttrs[attrPathName]
}

func aliasTransformation(attr *Attribute, paths *attrPaths, schemaOptions config.SchemaOptions) error {
	// Config uses full camelCase for aliases (e.g., groupId: projectId, nestedObject.innerAttr: renamedAttr)
	// The apiPath is built from APIName values which preserve the original casing (e.g., "MongoDBMajorVersion")
	// This avoids the lossy conversion from snake to camel case.

	// Lookup by full apiPath only. We do not want to implicitly apply aliases to nested-level attributes.
	aliasCamel, found := schemaOptions.Aliases[paths.apiPath]

	if found {
		// Change both TFSchemaName and TFModelName to the aliased name.
		// The APIName field preserves the original API property name, and the apiname tag
		// will be generated when TFModelName doesn't derive to the correct API name.
		attr.TFSchemaName = stringcase.ToSnakeCase(aliasCamel)
		attr.TFModelName = stringcase.Capitalize(aliasCamel)
		// Update the schema path to reflect the new schema name
		parts := strings.Split(paths.schemaPath, ".")
		if len(parts) > 0 {
			parts[len(parts)-1] = attr.TFSchemaName
			paths.schemaPath = strings.Join(parts, ".")
		}
		// Note: apiPath is not updated because it's only used for alias lookup,
		// and aliases are defined using original API names
	}
	return nil
}

func commonRSAndDSOverridesTransformation(attr *Attribute, paths *attrPaths, schemaOptions config.SchemaOptions) error {
	// Overrides use the snake_case schemaPath
	override, ok := schemaOptions.Overrides[paths.schemaPath]
	if !ok {
		return nil
	}
	if override.Description != "" {
		attr.Description = &override.Description
	}
	if override.Computability != nil {
		attr.ComputedOptionalRequired = getComputabilityFromConfig(*override.Computability)
	}
	if override.Sensitive != nil {
		attr.Sensitive = *override.Sensitive
	}
	if override.RequestBodyUsage != nil {
		if err := applyReqBodyUsageOverride(*override.RequestBodyUsage, attr); err != nil {
			return err
		}
	}
	if override.Type != nil {
		if err := applyTypeOverride(&override, attr); err != nil {
			return err
		}
	}
	if override.SkipStateListMerge != nil {
		attr.SkipStateListMerge = *override.SkipStateListMerge
	}
	return nil
}

func immutableComputedOverrideTransformation(attr *Attribute, paths *attrPaths, schemaOptions config.SchemaOptions) error {
	override, ok := schemaOptions.Overrides[paths.schemaPath]
	if !ok {
		return nil
	}
	if override.ImmutableComputed != nil {
		attr.ImmutableComputed = *override.ImmutableComputed
	}
	return nil
}

func createOnlyTransformation(attr *Attribute, _ *attrPaths, _ config.SchemaOptions) error {
	setCreateOnlyValue(attr)
	return nil
}

func requiresReplaceOverrideTransformation(attr *Attribute, paths *attrPaths, schemaOptions config.SchemaOptions) error {
	override, ok := schemaOptions.Overrides[paths.schemaPath]
	if !ok || override.RequiresReplace == nil || !*override.RequiresReplace {
		return nil
	}
	// a computed-only value cannot be configured, so RequiresReplace would only replace the resource on server-side changes
	if attr.ComputedOptionalRequired == Computed {
		return fmt.Errorf("requires_replace is not allowed on computed attribute %q", paths.schemaPath)
	}
	attr.RequiresReplace = true
	attr.CreateOnly = false
	return nil
}

func requestOnlyRequiredOnCreateTransformation(attr *Attribute, _ *attrPaths, _ config.SchemaOptions) error {
	if attr.ComputedOptionalRequired == Required && attr.ReqBodyUsage == OmitInUpdateBody && !attr.PresentInAnyResponse {
		attr.RequestOnlyRequiredOnCreate = true
		attr.ComputedOptionalRequired = Optional
	}
	return nil
}

func applyTypeOverride(override *config.Override, attr *Attribute) error {
	switch *override.Type {
	case config.Set:
		if attr.Set != nil || attr.SetNested != nil { // no-op if the attribute already has the target type, for example, an override applying to both the singular and plural data sources.
			return nil
		}
		if attr.List != nil {
			if attr.CustomType != nil {
				attr.CustomType = NewCustomSetType(attr.List.ElementType)
			}
			attr.Set = &SetAttribute{ElementType: attr.List.ElementType}
			attr.List = nil
			return nil
		}
		if attr.ListNested != nil {
			if attr.CustomType != nil {
				attr.CustomType = NewCustomNestedSetType(attr.CustomType.Name)
			}
			attr.SetNested = &SetNestedAttribute{NestedObject: attr.ListNested.NestedObject}
			attr.ListNested = nil
			return nil
		}
	case config.List:
		if attr.List != nil || attr.ListNested != nil {
			return nil
		}
		if attr.Set != nil {
			if attr.CustomType != nil {
				attr.CustomType = NewCustomListType(attr.Set.ElementType)
			}
			attr.List = &ListAttribute{ElementType: attr.Set.ElementType}
			attr.Set = nil
			return nil
		}
		if attr.SetNested != nil {
			if attr.CustomType != nil {
				attr.CustomType = NewCustomNestedListType(attr.CustomType.Name)
			}
			attr.ListNested = &ListNestedAttribute{NestedObject: attr.SetNested.NestedObject}
			attr.SetNested = nil
			return nil
		}
	default:
		return fmt.Errorf("unsupported type override defined in configuration: %s for attribute %s", *override.Type, attr.TFSchemaName)
	}
	return fmt.Errorf("unsupported override from original type to %s for attribute %s", *override.Type, attr.TFSchemaName)
}

func getComputabilityFromConfig(computability config.Computability) ComputedOptionalRequired {
	if computability.Computed && computability.Optional {
		return ComputedOptional
	}
	if computability.Computed {
		return Computed
	}
	if computability.Optional {
		return Optional
	}
	return Required
}

func applyReqBodyUsageOverride(reqBodyUsage config.ReqBodyUsage, attr *Attribute) error {
	switch reqBodyUsage {
	case config.SendNullAsNullOnUpdate:
		attr.ReqBodyUsage = SendNullAsNullOnUpdate
		return nil
	case config.SendNullAsEmptyOnUpdate:
		attr.ReqBodyUsage = SendNullAsEmptyOnUpdate
		return nil
	}
	return fmt.Errorf("unsupported request body usage defined in configuration: %s for attribute %s", reqBodyUsage, attr.TFSchemaName)
}

// ApplyTimeoutTransformation adds a timeout attribute to the resource schema if any operation has wait blocks.
func ApplyTimeoutTransformation(resource *Resource) {
	ops := &resource.Operations
	var configurableTimeouts []Operation

	if ops.Create.Wait != nil {
		configurableTimeouts = append(configurableTimeouts, Create)
	}
	// Update operation is optional
	if ops.Update != nil && ops.Update.Wait != nil {
		configurableTimeouts = append(configurableTimeouts, Update)
	}
	if ops.Read.Wait != nil {
		configurableTimeouts = append(configurableTimeouts, Read)
	}
	// Delete operation is optional
	if ops.Delete != nil && ops.Delete.Wait != nil {
		configurableTimeouts = append(configurableTimeouts, Delete)
	}

	if len(configurableTimeouts) > 0 {
		resource.Schema.Attributes = append(resource.Schema.Attributes, Attribute{
			TFSchemaName: "timeouts",
			TFModelName:  "Timeouts",
			Timeouts:     &TimeoutsAttribute{ConfigurableTimeouts: configurableTimeouts},
			ReqBodyUsage: OmitAlways,
		})
	}
}

// ApplyDeleteOnCreateTimeoutTransformation adds a delete_on_create_timeout attribute to the resource schema
// if the Create operation has a wait block and the Delete operation exists.
func ApplyDeleteOnCreateTimeoutTransformation(resource *Resource) {
	if ops := &resource.Operations; ops.Create.Wait == nil || ops.Delete == nil {
		return
	}
	resource.Schema.Attributes = append(resource.Schema.Attributes, Attribute{
		TFSchemaName:             "delete_on_create_timeout",
		TFModelName:              "DeleteOnCreateTimeout",
		Bool:                     &BoolAttribute{Default: new(true)},
		Description:              conversion.StringPtr(DeleteOnCreateTimeoutDescription),
		ReqBodyUsage:             OmitAlways,
		CreateOnly:               true,
		ComputedOptionalRequired: ComputedOptional,
	})
}

func setCreateOnlyValue(attr *Attribute) {
	// CreateOnly plan modifier will not be applied for computed attributes
	if attr.ComputedOptionalRequired == Computed || attr.ComputedOptionalRequired == ComputedOptional {
		return
	}

	// captures case of path param attributes (no present in request body) and properties which are only present in post request
	if attr.ReqBodyUsage == OmitAlways || attr.ReqBodyUsage == OmitInUpdateBody {
		attr.CreateOnly = true
	}
}

// pluralOverrides builds the exact-path override map for a plural data source. A shared key also covers the same
// path under `results`, so one key describes a singular attribute and its plural list-item counterpart. An explicit
// shared `results.` key takes precedence over that copy, and scoped plural keys take precedence over both.
func pluralOverrides(shared, scoped map[string]config.Override) map[string]config.Override {
	result := make(map[string]config.Override, 2*len(shared)+len(scoped))
	maps.Copy(result, shared)
	for path := range shared {
		if strings.HasPrefix(path, pluralResultsPrefix) {
			continue
		}
		if _, explicit := shared[pluralResultsPrefix+path]; !explicit {
			result[pluralResultsPrefix+path] = shared[path]
		}
	}
	maps.Copy(result, scoped)
	return result
}

// applyAliasesToNestedDiscriminators recursively walks attributes and applies alias renames
// to discriminators found on nested attribute objects.
func applyAliasesToNestedDiscriminators(attributes Attributes, aliases map[string]string, parentAPIPath string) {
	for i := range attributes {
		attr := &attributes[i]
		apiPath := buildPath(parentAPIPath, attr.APIName)

		if nested := attr.NestedObject(); nested != nil {
			applyAliasesToDiscriminator(nested.Discriminator, aliases, apiPath)
			applyAliasesToNestedDiscriminators(nested.Attributes, aliases, apiPath)
		}
	}
}

// applyAliasesToDiscriminator reconciles discriminator property names and variant attribute names
// when aliases have been applied. It looks up each DiscriminatorAttrName.APIName in the aliases map
// and updates the corresponding TFSchemaName when a match is found.
func applyAliasesToDiscriminator(disc *Discriminator, aliases map[string]string, parentAPIPath string) {
	if disc == nil || len(aliases) == 0 {
		return
	}

	applyAliasToDiscriminatorAttrName(&disc.PropertyName, aliases, parentAPIPath)

	for key, variant := range disc.Mapping {
		applyAliasToDiscriminatorAttrNames(variant.Allowed, aliases, parentAPIPath)
		applyAliasToDiscriminatorAttrNames(variant.Required, aliases, parentAPIPath)
		// A nested discriminator discriminates a sibling attribute, so it lives at the same object path as its parent.
		applyAliasesToDiscriminator(variant.Discriminator, aliases, parentAPIPath)
		disc.Mapping[key] = variant
	}
}

func applyAliasToDiscriminatorAttrName(name *DiscriminatorAttrName, aliases map[string]string, parentAPIPath string) {
	fullPath := name.APIName
	if parentAPIPath != "" {
		fullPath = parentAPIPath + "." + name.APIName
	}
	if alias, ok := aliases[fullPath]; ok {
		name.TFSchemaName = stringcase.ToSnakeCase(alias)
	}
}

func applyAliasToDiscriminatorAttrNames(names []DiscriminatorAttrName, aliases map[string]string, parentAPIPath string) {
	for i := range names {
		applyAliasToDiscriminatorAttrName(&names[i], aliases, parentAPIPath)
	}
	sortDiscriminatorAttrNames(names)
}

func applyIgnoreValidatorsToDiscriminators(rootDisc *Discriminator, attrs Attributes, schemaOptions config.SchemaOptions) {
	applyIgnoreValidatorsToDiscriminator(rootDisc, schemaOptions, "")
	applyIgnoreValidatorsToNestedDiscriminators(attrs, schemaOptions, "")
}

func applyIgnoreValidatorsToDiscriminator(disc *Discriminator, schemaOptions config.SchemaOptions, parentSchemaPath string) {
	if disc == nil {
		return
	}
	for _, variant := range disc.Mapping {
		applyIgnoreValidatorsToDiscriminator(variant.Discriminator, schemaOptions, parentSchemaPath)
	}
	override, ok := schemaOptions.Overrides[buildPath(parentSchemaPath, disc.PropertyName.TFSchemaName)]
	if !ok {
		return
	}
	for _, v := range override.IgnoreValidators {
		if v == "discriminator" {
			disc.SkipValidation = true
		}
	}
}

func applyIgnoreValidatorsToNestedDiscriminators(attributes Attributes, schemaOptions config.SchemaOptions, parentSchemaPath string) {
	for i := range attributes {
		attr := &attributes[i]
		schemaPath := buildPath(parentSchemaPath, attr.TFSchemaName)

		if nested := attr.NestedObject(); nested != nil {
			applyIgnoreValidatorsToDiscriminator(nested.Discriminator, schemaOptions, schemaPath)
			applyIgnoreValidatorsToNestedDiscriminators(nested.Attributes, schemaOptions, schemaPath)
		}
	}
}

// applyDiscriminatorDefaults applies the config-only discriminator_default override (see
// config.Override.DiscriminatorDefault) to every discriminator in the schema: the root one, the ones
// scoped to a variant of another discriminator, and the ones on nested objects. The config value wins
// over a spec-declared defaultMapping so an override is always possible; when the two differ a warning
// is logged during generation naming the resource and the selector's schema path (e.g.
// "log_integration: auth_type") to keep the override visible and attributable.
// Call after pruneDiscriminatorTypes so the override is validated against the pruned mapping.
func applyDiscriminatorDefaults(rootDisc *Discriminator, attrs Attributes, overrides map[string]config.Override, resourceName string) error {
	matched := map[string]bool{}
	if err := applyDiscriminatorDefault(rootDisc, overrides, "", resourceName, matched); err != nil {
		return err
	}
	if err := applyDiscriminatorDefaultsToNestedObjects(attrs, overrides, "", resourceName, matched); err != nil {
		return err
	}
	// An override path matching no discriminator selector fails generation: it is either a typo or a
	// discriminator that was dropped entirely (skipped or pruned),
	// and a stale override should be loud instead of silently doing nothing.
	var unmatched []string
	for path := range overrides {
		if overrides[path].DiscriminatorDefault != "" && !matched[path] {
			unmatched = append(unmatched, path)
		}
	}
	if len(unmatched) == 0 {
		return nil
	}
	slices.Sort(unmatched)
	prefix := ""
	if resourceName != "" {
		prefix = resourceName + ": "
	}
	return fmt.Errorf("%sdiscriminator_default set on %q, which is not a discriminator selector (the discriminator may have been dropped, e.g. skipped or pruned)",
		prefix, strings.Join(unmatched, ", "))
}

func applyDiscriminatorDefault(disc *Discriminator, overrides map[string]config.Override, parentSchemaPath, resourceName string, matched map[string]bool) error {
	if disc == nil {
		return nil
	}
	for _, variant := range disc.Mapping {
		if err := applyDiscriminatorDefault(variant.Discriminator, overrides, parentSchemaPath, resourceName, matched); err != nil {
			return err
		}
	}
	selector := buildPath(parentSchemaPath, disc.PropertyName.TFSchemaName)
	override, ok := overrides[selector]
	if !ok || override.DiscriminatorDefault == "" {
		return nil
	}
	matched[selector] = true
	defaultValue := override.DiscriminatorDefault
	qualifiedSelector := selector
	if resourceName != "" {
		qualifiedSelector = resourceName + ": " + selector
	}
	if _, ok := disc.Mapping[defaultValue]; !ok {
		return fmt.Errorf("discriminator_default %q on %q is not a mapping key (known: %s)", defaultValue, qualifiedSelector, strings.Join(slices.Sorted(maps.Keys(disc.Mapping)), ", "))
	}
	if disc.DefaultMapping != "" && disc.DefaultMapping != defaultValue {
		// Kept as a WARN, not an error: config overrides exist to correct the spec, and the warning
		// makes the divergence visible while the override still applies.
		log.Printf("[WARN] discriminator_default %q on %q overrides the defaultMapping %q declared in the spec; the config value wins",
			defaultValue, qualifiedSelector, disc.DefaultMapping)
	}
	disc.DefaultMapping = defaultValue
	return nil
}

func applyDiscriminatorDefaultsToNestedObjects(attributes Attributes, overrides map[string]config.Override, parentSchemaPath, resourceName string, matched map[string]bool) error {
	for i := range attributes {
		attr := &attributes[i]
		schemaPath := buildPath(parentSchemaPath, attr.TFSchemaName)
		if nested := attr.NestedObject(); nested != nil {
			if err := applyDiscriminatorDefault(nested.Discriminator, overrides, schemaPath, resourceName, matched); err != nil {
				return err
			}
			if err := applyDiscriminatorDefaultsToNestedObjects(nested.Attributes, overrides, schemaPath, resourceName, matched); err != nil {
				return err
			}
		}
	}
	return nil
}

func skipValidationForComputedDiscriminators(disc *Discriminator, attrs Attributes) {
	skipValidationIfComputed(disc, attrs)
	for i := range attrs {
		if nested := attrs[i].NestedObject(); nested != nil {
			skipValidationForComputedDiscriminators(nested.Discriminator, nested.Attributes)
		}
	}
}

func skipValidationIfComputed(disc *Discriminator, attrs Attributes) {
	if disc == nil {
		return
	}
	for _, variant := range disc.Mapping {
		skipValidationIfComputed(variant.Discriminator, attrs)
	}
	for i := range attrs {
		if attrs[i].TFSchemaName == disc.PropertyName.TFSchemaName && attrs[i].ComputedOptionalRequired == Computed {
			disc.SkipValidation = true
			return
		}
	}
}

// skipValidationForAllNestedDiscriminators unconditionally sets SkipValidation on every
// discriminator found in the attribute tree. Used for data sources where validators are never emitted.
func skipValidationForAllNestedDiscriminators(attributes *Attributes) {
	if attributes == nil {
		return
	}
	for i := range *attributes {
		attr := &(*attributes)[i]
		if nested := attr.NestedObject(); nested != nil {
			skipDiscriminator(nested.Discriminator)
			skipValidationForAllNestedDiscriminators(&nested.Attributes)
		}
	}
}

func skipDiscriminator(disc *Discriminator) {
	if disc != nil {
		disc.SkipValidation = true
		for _, variant := range disc.Mapping {
			skipDiscriminator(variant.Discriminator)
		}
	}
}

// tagsAndLabelsAsMapTypeTransformation transforms attributes that represent collections of key/value pairs (tags and labels) from a nested list of objects into a Map type.
// This makes the Terraform schema expose a Map type while the underlying Atlas API still uses the array of {key, value} objects.
func tagsAndLabelsAsMapTypeTransformation(attr *Attribute, _ *attrPaths, _ config.SchemaOptions) error {
	if attr.TFSchemaName != "tags" && attr.TFSchemaName != "labels" {
		return nil
	}

	// We only transform attributes that are currently modeled as list_nested with a nested object that has exactly "key" and "value" string attributes.
	if attr.ListNested == nil || attr.Map != nil || attr.MapNested != nil {
		return nil
	}
	nestedAttrs := attr.ListNested.NestedObject.Attributes
	if len(nestedAttrs) != 2 {
		return nil
	}
	for i := range nestedAttrs {
		nested := nestedAttrs[i]
		if nested.TFSchemaName != "key" && nested.TFSchemaName != "value" {
			return nil
		}
		if nested.String == nil {
			return nil
		}
	}

	// Rewrite the attribute as a Map of strings with the standard custom map type.
	attr.ListNested = nil
	attr.CustomType = NewCustomMapType(String)
	attr.Map = &MapAttribute{
		ElementType: String,
	}
	attr.ListTypeAsMap = true
	// Send an empty map on updates if the tags/labels attribute is null
	attr.ReqBodyUsage = SendNullAsEmptyOnUpdate
	return nil
}
