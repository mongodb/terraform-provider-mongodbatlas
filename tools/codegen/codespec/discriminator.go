package codespec

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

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
// and filters readOnly properties from the required list (keeping them in allowed).
// parentSchemaPath is the schema path of the object holding the discriminator ("" for the root
// object), used in error messages.
//
// Returns nil, nil when the discriminator does not provide actionable per-variant metadata
// for Terraform. This includes cases where all variant mappings have empty allowed
// lists (polymorphism is at the value level, e.g. different enum values for a single
// property like `units`, rather than structural differences), or when the mapping has
// fewer than two variants (0 or 1 entry), so there is effectively no meaningful
// polymorphism to capture. A misconfigured discriminator is an error.
func extractDiscriminator(schema *APISpecSchema, resourceName, parentSchemaPath string) (*Discriminator, error) {
	if schema == nil {
		return nil, nil
	}
	return buildDiscriminator(schema, schema.GetXGenDiscriminator(), resourceName, parentSchemaPath)
}

// buildDiscriminator converts a raw extension into a model Discriminator, recursing into
// variant-scoped nested discriminators (see extractNestedDiscriminator).
func buildDiscriminator(schema *APISpecSchema, xGenDisc *DiscriminatorExtension, resourceName, parentSchemaPath string) (*Discriminator, error) {
	if xGenDisc == nil {
		return nil, nil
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
			allowed = append(allowed, NewDiscriminatorAttrName(prop))
		}

		for _, prop := range variantType.Required {
			if prop == xGenDisc.PropertyName {
				continue
			}
			if isReadOnlyProperty(schema, prop) {
				continue
			}
			required = append(required, NewDiscriminatorAttrName(prop))
		}

		nested, err := extractNestedDiscriminator(schema, xGenDisc, discriminatorValue, variantType, resourceName, parentSchemaPath)
		if err != nil {
			return nil, err
		}
		if nested != nil {
			// Attributes conditional on the nested value move from the parent variant's required list
			// down to the nested variants (see dropConditionalRequired); all of them stay allowed for
			// the parent value (and forbidden for the other parent values).
			required, err = dropConditionalRequired(required, nested, xGenDisc.PropertyName, discriminatorValue, resourceName, parentSchemaPath)
			if err != nil {
				return nil, err
			}
			allowed = unionDiscriminatorAttrNames(allowed, nestedAttrNames(nested))
		}

		sortDiscriminatorAttrNames(allowed)
		sortDiscriminatorAttrNames(required)

		mapping[discriminatorValue] = DiscriminatorType{
			Allowed:       allowed,
			Required:      required,
			Discriminator: nested,
		}
	}

	// A default that names no mapping key would silently weaken or misapply validation, so it fails
	// generation: a misconfigured spec must be fixed, not worked around. Checked before the skip below, so a
	// discriminator that is omitted from the model still reports it.
	defaultMapping := xGenDisc.DefaultMapping
	if defaultMapping != "" {
		if _, ok := mapping[defaultMapping]; !ok {
			return nil, fmt.Errorf("%w: %s, %s declares defaultMapping %q on the selector %q, which is not a mapping key (known: %s)",
				ErrInvalidDiscriminator, discriminatorErrContext(resourceName, parentSchemaPath), discriminatorExtensionKey, defaultMapping, propertyName.TFSchemaName, strings.Join(slices.Sorted(maps.Keys(mapping)), ", "))
		}
	}

	if ShouldSkipDiscriminator(mapping) {
		return nil, nil
	}

	return &Discriminator{
		PropertyName:   propertyName,
		Mapping:        mapping,
		DefaultMapping: defaultMapping,
	}, nil
}

// extractNestedDiscriminator builds the discriminator scoped to one variant of a parent discriminator.
// The nested property must be one of the variant's properties (it is a sibling attribute of the same
// object), otherwise the misconfigured spec fails generation.
func extractNestedDiscriminator(schema *APISpecSchema, parent *DiscriminatorExtension, discriminatorValue string, variant DiscriminatorExtensionType, resourceName, parentSchemaPath string) (*Discriminator, error) {
	if variant.Discriminator == nil {
		return nil, nil
	}
	if !slices.Contains(variant.Properties, variant.Discriminator.PropertyName) {
		return nil, fmt.Errorf("%w: %s: nested discriminator %q is not among the properties of variant %q of discriminator %q",
			ErrInvalidDiscriminator, discriminatorVariantContext(resourceName, parentSchemaPath, parent.PropertyName, discriminatorValue), variant.Discriminator.PropertyName, discriminatorValue, parent.PropertyName)
	}
	return buildDiscriminator(schema, variant.Discriminator, resourceName, parentSchemaPath)
}

// discriminatorErrContext locates a discriminator declaration for error messages: the resource and
// the schema path of the object holding the discriminator.
func discriminatorErrContext(resourceName, parentSchemaPath string) string {
	return fmt.Sprintf("resource %q, schema path %q", resourceName, parentSchemaPath)
}

// discriminatorVariantContext adds the parent discriminator's selector and variant value to
// discriminatorErrContext, locating a variant-scoped nested discriminator.
func discriminatorVariantContext(resourceName, parentSchemaPath, parentSelector, discriminatorValue string) string {
	return fmt.Sprintf("%s, discriminator %q, variant %q", discriminatorErrContext(resourceName, parentSchemaPath), parentSelector, discriminatorValue)
}

// dropConditionalRequired removes from the parent variant's required list the attributes that are
// conditional on the nested value: allowed by some but not all nested variants, so they can't be
// unconditionally required by the parent variant. Attributes allowed by every nested variant (or by
// none, i.e. not nested-scoped at all) stay unconditionally required.
// An attribute that is conditional and required by no nested variant would become entirely unenforced
// by the drop, which is a contradiction in the spec (the parent requires an attribute that some
// nested variant does not allow), so it fails generation. An attribute that is conditional and
// required by some nested variant is dropped silently: it only moves down a level.
func dropConditionalRequired(required []DiscriminatorAttrName, nested *Discriminator, parentSelector, discriminatorValue, resourceName, parentSchemaPath string) ([]DiscriminatorAttrName, error) {
	conditional := map[string]bool{}
	for _, n := range nestedAttrNames(nested) {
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
	requiredByNestedVariant := func(apiName string) bool { return requiredByAnyVariant(nested, apiName) }

	variantContext := discriminatorVariantContext(resourceName, parentSchemaPath, parentSelector, discriminatorValue)
	var err error
	required = slices.DeleteFunc(required, func(n DiscriminatorAttrName) bool {
		if !conditional[n.APIName] {
			return false
		}
		if !requiredByNestedVariant(n.APIName) && err == nil {
			err = fmt.Errorf("%w: %s: attribute %q is conditional on the nested %q value but required by no nested variant; fix the spec so the nested variants allow and require it, or drop it from the parent variant's required list",
				ErrInvalidDiscriminator, variantContext, n.APIName, nested.PropertyName.APIName)
		}
		return true
	})
	return required, err
}

// requiredByAnyVariant reports whether some variant of disc, at any depth, requires the attribute: building
// a deeper level may already have moved the requirement further down.
func requiredByAnyVariant(disc *Discriminator, apiName string) bool {
	for _, variant := range disc.Mapping {
		if slices.ContainsFunc(variant.Required, func(r DiscriminatorAttrName) bool { return r.APIName == apiName }) {
			return true
		}
		if variant.Discriminator != nil && requiredByAnyVariant(variant.Discriminator, apiName) {
			return true
		}
	}
	return false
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
// The default handling depends on the sources' provenance (existing.FromRequest / incomingIsFromResponse),
// tracked per discriminator so a nested discriminator first declared by a response keeps response
// semantics even when its parent was declared by a request:
//   - request vs response: request-authoritative. A default declared only in the response is an error,
//     because a client can only omit the selector in a request; the schemas must be reconciled (config
//     cannot override it, as this error is raised before config is applied). Differing defaults are a
//     spec inconsistency and an error.
//   - response vs response: a default declared by only one response is kept; differing defaults are an error.
//   - request vs request: a default declared by only one request is kept; differing defaults are an error.
//
// parentSchemaPath is the schema path of the object holding the discriminator ("" for the root object),
// used in error messages. If either argument is nil, the other is returned as-is.
func MergeDiscriminators(existing, incoming *Discriminator, incomingIsFromResponse bool, resourceName, parentSchemaPath string) (*Discriminator, error) {
	if existing == nil && incoming == nil {
		return nil, nil
	}
	if existing == nil {
		if incomingIsFromResponse {
			return clearRequired(incoming), nil
		}
		setFromRequest(incoming, true)
		return incoming, nil
	}
	if incoming == nil {
		return existing, nil
	}

	existingIsFromResponse := !existing.FromRequest
	merged := &Discriminator{
		PropertyName: existing.PropertyName,
		Mapping:      make(map[string]DiscriminatorType, len(existing.Mapping)),
		FromRequest:  existing.FromRequest || !incomingIsFromResponse,
	}
	// Default handling by provenance: request vs response is request-authoritative (a response-only
	// default is an error, a client can only omit the selector in a request). Within the same source
	// kind, a one-sided default is kept and differing defaults are a spec inconsistency and an error.
	merged.DefaultMapping = existing.DefaultMapping
	if merged.DefaultMapping == "" && incoming.DefaultMapping != "" {
		if incomingIsFromResponse && !existingIsFromResponse {
			return nil, fmt.Errorf("%w: %s declares defaultMapping %q on the selector %q only in the response schema; declare the same default in the request schema or remove it from the response",
				ErrInvalidDiscriminator, discriminatorErrContext(resourceName, parentSchemaPath), incoming.DefaultMapping, merged.PropertyName.TFSchemaName)
		}
		merged.DefaultMapping = incoming.DefaultMapping
	} else if merged.DefaultMapping != "" && incoming.DefaultMapping != "" && incoming.DefaultMapping != existing.DefaultMapping {
		switch {
		case existingIsFromResponse && incomingIsFromResponse:
			return nil, fmt.Errorf("%w: %s: defaultMapping differs between response schemas (%q vs %q) on the selector %q",
				ErrInvalidDiscriminator, discriminatorErrContext(resourceName, parentSchemaPath), existing.DefaultMapping, incoming.DefaultMapping, merged.PropertyName.TFSchemaName)
		case !incomingIsFromResponse:
			return nil, fmt.Errorf("%w: %s: defaultMapping differs between request schemas (%q vs %q) on the selector %q",
				ErrInvalidDiscriminator, discriminatorErrContext(resourceName, parentSchemaPath), existing.DefaultMapping, incoming.DefaultMapping, merged.PropertyName.TFSchemaName)
		default:
			return nil, fmt.Errorf("%w: %s: discriminator defaultMapping differs between request (%q) and response (%q) on the selector %q",
				ErrInvalidDiscriminator, discriminatorErrContext(resourceName, parentSchemaPath), existing.DefaultMapping, incoming.DefaultMapping, merged.PropertyName.TFSchemaName)
		}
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

			nestedMerged, err := MergeDiscriminators(existingVariant.Discriminator, incomingVariant.Discriminator, incomingIsFromResponse, resourceName, parentSchemaPath)
			if err != nil {
				return nil, err
			}

			merged.Mapping[key] = DiscriminatorType{
				Allowed:       mergedAllowed,
				Required:      mergedRequired,
				Discriminator: nestedMerged,
			}
		} else {
			nestedMerged, err := MergeDiscriminators(nil, incomingVariant.Discriminator, incomingIsFromResponse, resourceName, parentSchemaPath)
			if err != nil {
				return nil, err
			}
			newVariant := DiscriminatorType{
				Allowed:       slices.Clone(incomingVariant.Allowed),
				Discriminator: nestedMerged,
			}
			if !incomingIsFromResponse {
				newVariant.Required = slices.Clone(incomingVariant.Required)
			}
			merged.Mapping[key] = newVariant
		}
	}

	return merged, nil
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
		FromRequest:    disc.FromRequest,
	}
}

// setFromRequest sets the request provenance of disc and its variant-scoped discriminators.
func setFromRequest(disc *Discriminator, fromRequest bool) {
	if disc == nil {
		return
	}
	disc.FromRequest = fromRequest
	for _, variant := range disc.Mapping {
		setFromRequest(variant.Discriminator, fromRequest)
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
