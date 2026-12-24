package codespec

import (
	"cmp"
	"context"
	"log"
	"slices"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/stringcase"
	"github.com/pb33f/libopenapi/orderedmap"
)

// NewDiscriminatorAttrName creates a DiscriminatorAttrName from a camelCase API property name,
// deriving the TF schema name via snake_case conversion.
func NewDiscriminatorAttrName(apiName string) DiscriminatorAttrName {
	return DiscriminatorAttrName{
		APIName:      apiName,
		TFSchemaName: stringcase.ToSnakeCase(apiName),
	}
}

// extractDiscriminator converts a raw XGenDiscriminator into an intermediate model Discriminator.
// It converts API property names (camelCase) to TF schema names (snake_case),
// excludes the discriminator property itself from variant mappings,
// filters readOnly properties from the required list (keeping them in allowed),
// and excludes properties hidden in the target environment (x-xgen-hidden-env, default prod) from both lists.
//
// Returns nil when the discriminator does not provide actionable per-variant metadata
// for Terraform. This includes cases where all variant mappings have empty allowed
// lists (polymorphism is at the value level, e.g. different enum values for a single
// property like `units`, rather than structural differences), or when the mapping has
// fewer than two variants (0 or 1 entry), so there is effectively no meaningful
// polymorphism to capture.
func extractDiscriminator(opts *conversionOptions, schema *APISpecSchema) *Discriminator {
	if schema == nil {
		return nil
	}
	return buildDiscriminator(opts, schema, schema.GetXGenDiscriminator())
}

// buildDiscriminator converts a raw extension into a model Discriminator, recursing into
// variant-scoped nested discriminators (see extractNestedDiscriminator).
func buildDiscriminator(opts *conversionOptions, schema *APISpecSchema, xGenDisc *DiscriminatorExtension) *Discriminator {
	if xGenDisc == nil {
		return nil
	}

	propertyName := NewDiscriminatorAttrName(xGenDisc.PropertyName)

	mapping := make(map[string]DiscriminatorType, len(xGenDisc.Mapping))
	for discriminatorValue, variantType := range xGenDisc.Mapping {
		var allowed []DiscriminatorAttrName
		var required []DiscriminatorAttrName

		for _, prop := range variantType.Properties {
			if prop == xGenDisc.PropertyName {
				continue
			}
			if isPropertyHiddenForEnv(opts, schema, prop) {
				continue
			}
			allowed = append(allowed, NewDiscriminatorAttrName(prop))
		}

		for _, prop := range variantType.Required {
			if prop == xGenDisc.PropertyName {
				continue
			}
			if isPropertyHiddenForEnv(opts, schema, prop) {
				continue
			}
			if isReadOnlyProperty(schema, prop) {
				continue
			}
			required = append(required, NewDiscriminatorAttrName(prop))
		}

		nested := extractNestedDiscriminator(opts, schema, xGenDisc, discriminatorValue, variantType)
		if nested != nil {
			// Attributes allowed by some but not all nested variants are conditional on the nested value,
			// so they can't be unconditionally required by the parent variant. Attributes allowed by every
			// nested variant (or by none, i.e. not nested-scoped at all) stay unconditionally required.
			nestedUnion := nestedAttrNames(nested)
			conditional := map[string]bool{}
			for _, n := range nestedUnion {
				allowedByEveryVariant := true
				for _, variant := range nested.Mapping {
					if !slices.ContainsFunc(variant.Allowed, func(a DiscriminatorAttrName) bool { return a.APIName == n.APIName }) {
						allowedByEveryVariant = false
						break
					}
				}
				if !allowedByEveryVariant {
					conditional[n.APIName] = true
				}
			}
			requiredByNestedVariant := func(apiName string) bool {
				for _, variant := range nested.Mapping {
					if slices.ContainsFunc(variant.Required, func(r DiscriminatorAttrName) bool { return r.APIName == apiName }) {
						return true
					}
				}
				return false
			}
			required = slices.DeleteFunc(required, func(n DiscriminatorAttrName) bool {
				if !conditional[n.APIName] {
					return false
				}
				if !requiredByNestedVariant(n.APIName) {
					log.Printf("[WARN] Dropping %q from the required list of variant %q of discriminator %q of resource %s: conditional on the nested %q value but required by no nested variant",
						n.APIName, discriminatorValue, xGenDisc.PropertyName, opts.ResourceName, nested.PropertyName.APIName)
				}
				return true
			})
			allowed = unionDiscriminatorAttrNames(allowed, nestedUnion)
		}

		sortDiscriminatorAttrNames(allowed)
		sortDiscriminatorAttrNames(required)

		mapping[discriminatorValue] = DiscriminatorType{
			Allowed:       allowed,
			Required:      required,
			Discriminator: nested,
		}
	}

	if ShouldSkipDiscriminator(mapping) {
		return nil
	}

	// A default that names no mapping key would silently weaken or misapply validation, so it is
	// dropped with a warning instead of failing generation (consistent with the other extension quirks).
	defaultMapping := xGenDisc.DefaultMapping
	if defaultMapping != "" {
		if _, ok := mapping[defaultMapping]; !ok {
			log.Printf("[WARN] %s of resource %s declares defaultMapping %q on discriminator %q, which is not a mapping key, ignoring it",
				discriminatorExtensionKey, opts.ResourceName, defaultMapping, propertyName.TFSchemaName)
			defaultMapping = ""
		}
	}

	return &Discriminator{
		PropertyName:   propertyName,
		Mapping:        mapping,
		DefaultMapping: defaultMapping,
	}
}

// extractNestedDiscriminator builds the discriminator scoped to one variant of a parent discriminator.
// The nested property must be one of the variant's properties (it is a sibling attribute of the same
// object) and must not be hidden in the target environment (x-xgen-hidden-env), otherwise the nested
// declaration is ignored with a warning: the validator and generated schema must never reference an
// attribute that is not generated. Returns nil when it is not actionable.
func extractNestedDiscriminator(opts *conversionOptions, schema *APISpecSchema, parent *DiscriminatorExtension, discriminatorValue string, variant DiscriminatorExtensionType) *Discriminator {
	if variant.Discriminator == nil {
		return nil
	}
	propertyName := variant.Discriminator.PropertyName
	if isPropertyHiddenForEnv(opts, schema, propertyName) {
		log.Printf("[WARN] Ignoring nested discriminator %q of resource %s: property hidden in the %q environment per %s (variant %q of discriminator %q)",
			propertyName, opts.ResourceName, opts.TargetEnv, hiddenEnvExtensionKey, discriminatorValue, parent.PropertyName)
		return nil
	}
	if !slices.Contains(variant.Properties, propertyName) {
		log.Printf("[WARN] Ignoring nested discriminator %q of resource %s: property is not among the properties of variant %q of discriminator %q",
			propertyName, opts.ResourceName, discriminatorValue, parent.PropertyName)
		return nil
	}
	return buildDiscriminator(opts, schema, variant.Discriminator)
}

// nestedAttrNames returns every attribute allowed by any variant of the discriminator, including deeper levels.
func nestedAttrNames(disc *Discriminator) []DiscriminatorAttrName {
	var result []DiscriminatorAttrName
	for _, variant := range disc.Mapping {
		result = unionDiscriminatorAttrNames(result, variant.Allowed)
	}
	return result
}

// MergeDiscriminators merges discriminator data from two sources (typically request and response schemas).
// allowed = union of both sources (captures response-only computed properties).
// required = union of request sources only; response data never contributes to required.
// The default is request-authoritative: a response-only defaultMapping is ignored with a warning,
// because a client can only omit the selector in a request and users can set discriminator_default
// in config.yml instead.
// If either argument is nil, the other is returned as-is.
func MergeDiscriminators(existing, incoming *Discriminator, incomingIsFromResponse bool, resourceName string) *Discriminator {
	if existing == nil && incoming == nil {
		return nil
	}
	if existing == nil {
		if incomingIsFromResponse {
			return clearRequired(incoming)
		}
		return incoming
	}
	if incoming == nil {
		return existing
	}

	merged := &Discriminator{
		PropertyName: existing.PropertyName,
		Mapping:      make(map[string]DiscriminatorType, len(existing.Mapping)),
	}
	// The request schema (existing) is authoritative for the default; a differing response default is a
	// spec inconsistency and is warned about rather than overriding.
	merged.DefaultMapping = existing.DefaultMapping
	if merged.DefaultMapping == "" && incoming.DefaultMapping != "" {
		log.Printf("[WARN] Ignoring defaultMapping %q declared only in the response schema of resource %s for discriminator %q: the request schema declares no default; set discriminator_default in config.yml to apply one",
			incoming.DefaultMapping, resourceName, merged.PropertyName.TFSchemaName)
	} else if merged.DefaultMapping != "" && incoming.DefaultMapping != "" && incoming.DefaultMapping != existing.DefaultMapping {
		log.Printf("[WARN] discriminator defaultMapping differs between request (%q) and response (%q) of resource %s for discriminator %q, keeping the request value",
			existing.DefaultMapping, incoming.DefaultMapping, resourceName, merged.PropertyName.TFSchemaName)
	}

	for key, variant := range existing.Mapping {
		merged.Mapping[key] = DiscriminatorType{
			Allowed:       slices.Clone(variant.Allowed),
			Required:      slices.Clone(variant.Required),
			Discriminator: cloneDiscriminator(variant.Discriminator),
		}
	}

	for key, incomingVariant := range incoming.Mapping {
		if existingVariant, found := merged.Mapping[key]; found {
			mergedAllowed := unionDiscriminatorAttrNames(existingVariant.Allowed, incomingVariant.Allowed)

			mergedRequired := existingVariant.Required
			if !incomingIsFromResponse {
				mergedRequired = unionDiscriminatorAttrNames(existingVariant.Required, incomingVariant.Required)
			}

			merged.Mapping[key] = DiscriminatorType{
				Allowed:       mergedAllowed,
				Required:      mergedRequired,
				Discriminator: MergeDiscriminators(existingVariant.Discriminator, incomingVariant.Discriminator, incomingIsFromResponse, resourceName),
			}
		} else {
			newVariant := DiscriminatorType{
				Allowed:       slices.Clone(incomingVariant.Allowed),
				Discriminator: MergeDiscriminators(nil, incomingVariant.Discriminator, incomingIsFromResponse, resourceName),
			}
			if !incomingIsFromResponse {
				newVariant.Required = slices.Clone(incomingVariant.Required)
			}
			merged.Mapping[key] = newVariant
		}
	}

	return merged
}

// cloneDiscriminator returns a deep copy of disc, so later in-place mutations of the merged model
// (e.g. applyAliasesToDiscriminator) cannot leak into the source discriminators.
func cloneDiscriminator(disc *Discriminator) *Discriminator {
	if disc == nil {
		return nil
	}
	mapping := make(map[string]DiscriminatorType, len(disc.Mapping))
	for key, variant := range disc.Mapping {
		mapping[key] = DiscriminatorType{
			Allowed:       slices.Clone(variant.Allowed),
			Required:      slices.Clone(variant.Required),
			Discriminator: cloneDiscriminator(variant.Discriminator),
		}
	}
	return &Discriminator{
		PropertyName:   disc.PropertyName,
		Mapping:        mapping,
		DefaultMapping: disc.DefaultMapping,
		SkipValidation: disc.SkipValidation,
	}
}

// isReadOnlyProperty checks whether a property (by its camelCase API name) is readOnly in the schema.
func isReadOnlyProperty(schema *APISpecSchema, apiPropertyName string) bool {
	if schema == nil || schema.Schema == nil || schema.Schema.Properties == nil {
		return false
	}

	for pair := range orderedmap.Iterate(context.Background(), schema.Schema.Properties) {
		if pair.Key() == apiPropertyName {
			propSchema, err := BuildSchema(pair.Value())
			if err != nil {
				return false
			}
			return propSchema.Schema.ReadOnly != nil && *propSchema.Schema.ReadOnly
		}
	}

	return false
}

// isPropertyHiddenForEnv checks whether a property (by its camelCase API name) is hidden in the
// environment generation targets for (default "prod") per the x-xgen-hidden-env extension, so
// discriminator mapping lists stay consistent with the attributes actually generated. Properties
// that cannot be resolved are treated as visible.
func isPropertyHiddenForEnv(opts *conversionOptions, schema *APISpecSchema, apiPropertyName string) bool {
	if schema == nil || schema.Schema == nil || schema.Schema.Properties == nil {
		return false
	}

	proxy, ok := schema.Schema.Properties.Get(apiPropertyName)
	if !ok {
		return false
	}
	return proxyIsHiddenForEnv(proxy, opts.TargetEnv)
}

// clearRequired returns a copy of the discriminator with all required lists emptied.
// Used when a discriminator is sourced exclusively from a response schema.
func clearRequired(disc *Discriminator) *Discriminator {
	if disc == nil {
		return nil
	}
	result := &Discriminator{
		PropertyName:   disc.PropertyName,
		Mapping:        make(map[string]DiscriminatorType, len(disc.Mapping)),
		DefaultMapping: disc.DefaultMapping,
	}
	for key, variant := range disc.Mapping {
		result.Mapping[key] = DiscriminatorType{
			Allowed:       slices.Clone(variant.Allowed),
			Discriminator: clearRequired(variant.Discriminator),
		}
	}
	return result
}

func ShouldSkipDiscriminator(mapping map[string]DiscriminatorType) bool {
	if len(mapping) <= 1 {
		return true
	}
	for _, variant := range mapping {
		if len(variant.Allowed) > 0 {
			return false
		}
	}
	return true
}

// unionDiscriminatorAttrNames returns the sorted union of two DiscriminatorAttrName slices, deduplicating by APIName.
func unionDiscriminatorAttrNames(a, b []DiscriminatorAttrName) []DiscriminatorAttrName {
	seen := make(map[string]DiscriminatorAttrName, len(a)+len(b))
	for _, n := range a {
		seen[n.APIName] = n
	}
	for _, n := range b {
		seen[n.APIName] = n
	}
	result := make([]DiscriminatorAttrName, 0, len(seen))
	for _, n := range seen {
		result = append(result, n)
	}
	sortDiscriminatorAttrNames(result)
	return result
}

func sortDiscriminatorAttrNames(names []DiscriminatorAttrName) {
	slices.SortFunc(names, func(a, b DiscriminatorAttrName) int {
		return cmp.Compare(a.TFSchemaName, b.TFSchemaName)
	})
}
