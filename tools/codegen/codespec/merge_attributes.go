package codespec

import (
	"cmp"
	"slices"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/stringcase"
)

// mergeNestedAttributes recursively merges nested attributes
func mergeNestedAttributes(existingAttrs *Attributes, newAttrs Attributes, reqBodyUsage AttributeReqBodyUsage, isFromResponse bool, resourceName, parentSchemaPath string) error {
	mergedMap := make(map[string]*Attribute)
	if existingAttrs != nil {
		for i := range *existingAttrs {
			mergedMap[(*existingAttrs)[i].TFSchemaName] = &(*existingAttrs)[i]
		}
	}

	// add new attributes and merge when necessary
	for i := range newAttrs {
		newAttr := &newAttrs[i]
		if err := addOrUpdate(mergedMap, newAttr, reqBodyUsage, isFromResponse, resourceName, parentSchemaPath); err != nil {
			return err
		}
	}

	// update original existingAttrs with the merged result
	*existingAttrs = make(Attributes, 0, len(mergedMap))
	for _, attr := range mergedMap {
		*existingAttrs = append(*existingAttrs, *attr)
	}

	sortAttributes(*existingAttrs)
	return nil
}

// mergeComputability merges two ComputedOptionalRequired values and returns the most restrictive one
func mergeComputability(first, second ComputedOptionalRequired) ComputedOptionalRequired {
	if first == Required || second == Required {
		return Required
	}
	if first == ComputedOptional || second == ComputedOptional {
		return ComputedOptional
	}
	if first == Optional || second == Optional {
		return Optional
	}
	return Computed
}

// addOrUpdate adds or updates an attribute in the merged map, including nested attributes
func addOrUpdate(merged map[string]*Attribute, newAttr *Attribute, reqBodyUsage AttributeReqBodyUsage, isFromResponse bool, resourceName, parentSchemaPath string) error {
	if !isFromResponse {
		// Provenance is tracked per discriminator (Discriminator.FromRequest), not per object: an object
		// present in a request whose discriminator only a response declares keeps response semantics.
		setAttrDiscriminatorsFromRequest(newAttr, true)
	}
	if existingAttr, found := merged[newAttr.TFSchemaName]; found {
		return updateAttrWithNewSource(existingAttr, newAttr, reqBodyUsage, isFromResponse, resourceName, parentSchemaPath)
	}
	if isFromResponse {
		newAttr.ComputedOptionalRequired = Computed // setting as computed as attribute was defined only in response
		newAttr.PresentInAnyResponse = true
	}
	newAttr.ReqBodyUsage = reqBodyUsage
	merged[newAttr.TFSchemaName] = newAttr
	return nil
}

// setAttrDiscriminatorsFromRequest sets the request provenance of every discriminator in the
// attribute's subtree.
func setAttrDiscriminatorsFromRequest(attr *Attribute, fromRequest bool) {
	if nested := attr.NestedObject(); nested != nil {
		setFromRequest(nested.Discriminator, fromRequest)
		for i := range nested.Attributes {
			setAttrDiscriminatorsFromRequest(&nested.Attributes[i], fromRequest)
		}
	}
}

// updateAttrWithNewSource updates an existing attribute with information from an additional source
func updateAttrWithNewSource(existingAttr, newAttr *Attribute, reqBodyUsage AttributeReqBodyUsage, isFromResponse bool, resourceName, parentSchemaPath string) error {
	if existingAttr.Description == nil || *existingAttr.Description == "" {
		existingAttr.Description = newAttr.Description
	}

	// the immutable-computed signal can be declared on any source for the property; preserve it if any source set it
	existingAttr.ImmutableComputed = existingAttr.ImmutableComputed || newAttr.ImmutableComputed

	// when property is in both request and response values computablity and reqBodyUsage will ignore information from response
	if !isFromResponse {
		existingAttr.ReqBodyUsage = reqBodyUsage
		// merging ensures if property is defined in POST and PATCH it will have the most restrictive computability
		existingAttr.ComputedOptionalRequired = mergeComputability(newAttr.ComputedOptionalRequired, existingAttr.ComputedOptionalRequired)
	} else {
		existingAttr.PresentInAnyResponse = true
	}

	// handle nested attributes
	if existingAttr.ListNested != nil && newAttr.ListNested != nil {
		if err := mergeNestedAttributes(&existingAttr.ListNested.NestedObject.Attributes, newAttr.ListNested.NestedObject.Attributes, reqBodyUsage, isFromResponse, resourceName, buildPath(parentSchemaPath, existingAttr.TFSchemaName)); err != nil {
			return err
		}
		disc, err := MergeDiscriminators(
			existingAttr.ListNested.NestedObject.Discriminator,
			newAttr.ListNested.NestedObject.Discriminator,
			isFromResponse,
			resourceName,
			buildPath(parentSchemaPath, existingAttr.TFSchemaName),
		)
		if err != nil {
			return err
		}
		existingAttr.ListNested.NestedObject.Discriminator = disc
	} else if newAttr.ListNested != nil {
		existingAttr.ListNested = newAttr.ListNested
	}

	if existingAttr.SingleNested != nil && newAttr.SingleNested != nil {
		if err := mergeNestedAttributes(&existingAttr.SingleNested.NestedObject.Attributes, newAttr.SingleNested.NestedObject.Attributes, reqBodyUsage, isFromResponse, resourceName, buildPath(parentSchemaPath, existingAttr.TFSchemaName)); err != nil {
			return err
		}
		disc, err := MergeDiscriminators(
			existingAttr.SingleNested.NestedObject.Discriminator,
			newAttr.SingleNested.NestedObject.Discriminator,
			isFromResponse,
			resourceName,
			buildPath(parentSchemaPath, existingAttr.TFSchemaName),
		)
		if err != nil {
			return err
		}
		existingAttr.SingleNested.NestedObject.Discriminator = disc
	} else if newAttr.SingleNested != nil {
		existingAttr.SingleNested = newAttr.SingleNested
	}

	if existingAttr.SetNested != nil && newAttr.SetNested != nil {
		if err := mergeNestedAttributes(&existingAttr.SetNested.NestedObject.Attributes, newAttr.SetNested.NestedObject.Attributes, reqBodyUsage, isFromResponse, resourceName, buildPath(parentSchemaPath, existingAttr.TFSchemaName)); err != nil {
			return err
		}
		disc, err := MergeDiscriminators(
			existingAttr.SetNested.NestedObject.Discriminator,
			newAttr.SetNested.NestedObject.Discriminator,
			isFromResponse,
			resourceName,
			buildPath(parentSchemaPath, existingAttr.TFSchemaName),
		)
		if err != nil {
			return err
		}
		existingAttr.SetNested.NestedObject.Discriminator = disc
	} else if newAttr.SetNested != nil {
		existingAttr.SetNested = newAttr.SetNested
	}

	if existingAttr.MapNested != nil && newAttr.MapNested != nil {
		if err := mergeNestedAttributes(&existingAttr.MapNested.NestedObject.Attributes, newAttr.MapNested.NestedObject.Attributes, reqBodyUsage, isFromResponse, resourceName, buildPath(parentSchemaPath, existingAttr.TFSchemaName)); err != nil {
			return err
		}
		disc, err := MergeDiscriminators(
			existingAttr.MapNested.NestedObject.Discriminator,
			newAttr.MapNested.NestedObject.Discriminator,
			isFromResponse,
			resourceName,
			buildPath(parentSchemaPath, existingAttr.TFSchemaName),
		)
		if err != nil {
			return err
		}
		existingAttr.MapNested.NestedObject.Discriminator = disc
	} else if newAttr.MapNested != nil {
		existingAttr.MapNested = newAttr.MapNested
	}
	return nil
}

type attributeDefinitionSources struct {
	createPathParams, createRequest, updateRequest, createResponse, readResponse Attributes
}

// mergeAttributes merges attributes from different sources (path params, create/get operation bodies) and determines a single merged list of attributes.
// Computability and reqBodyUsage values are determined as part of this process.
// Different sources are applied in a specific order, defining the computability and reqBodyUsage value they have at each step.
func mergeAttributes(sources *attributeDefinitionSources, resourceName string) (Attributes, error) {
	merged := make(map[string]*Attribute)

	// create path parameters: all attributes will be "required", reqBodyUsage is defined as omit all at this step
	for i := range sources.createPathParams {
		if err := addOrUpdate(merged, &sources.createPathParams[i], OmitAlways, false, resourceName, ""); err != nil {
			return nil, err
		}
	}

	// POST request body: optional/required is as defined, reqBodyUsage is defined as OmitUpdateBody and will be updated to AllRequestBodies if present in POST request
	for i := range sources.createRequest {
		// for now we do not differentiate AllRequestBodies vs PostBodyOnly as we are not processing update request
		if err := addOrUpdate(merged, &sources.createRequest[i], OmitInUpdateBody, false, resourceName, ""); err != nil {
			return nil, err
		}
	}

	// PATCH request body: optional/required is as defined, reqBodyUsage is defined as AllRequestBodies
	for i := range sources.updateRequest {
		if err := addOrUpdate(merged, &sources.updateRequest[i], AllRequestBodies, false, resourceName, ""); err != nil {
			return nil, err
		}
	}

	// POST/GET response body: properties not in the request body are "computed" or "computed_optional" (if a default is present), reqBodyUsage will have OmitAll not present in request body
	for i := range sources.createResponse {
		if err := addOrUpdate(merged, &sources.createResponse[i], OmitAlways, true, resourceName, ""); err != nil {
			return nil, err
		}
	}

	for i := range sources.readResponse {
		if err := addOrUpdate(merged, &sources.readResponse[i], OmitAlways, true, resourceName, ""); err != nil {
			return nil, err
		}
	}

	resourceAttributes := make(Attributes, 0, len(merged))
	for _, attr := range merged {
		resourceAttributes = append(resourceAttributes, *attr)
	}

	sortAttributes(resourceAttributes)

	updateNestedComputabilityAndReqBodyUsage(&resourceAttributes, false, false)

	return resourceAttributes, nil
}

// updateNestedComputabilityAndReqBodyUsage updates the computability and reqBodyUsage of nested attributes based on their parent attributes.
// If the parent is computed, all nested attributes are set to computed.
// If the parent is omitted in the request body, all nested attributes are set to omit all.
func updateNestedComputabilityAndReqBodyUsage(attrs *Attributes, parentIsComputed, parentIsOmittedInReqBody bool) {
	for i := range *attrs {
		attr := &(*attrs)[i]

		if parentIsComputed {
			attr.ComputedOptionalRequired = Computed
		}
		if parentIsOmittedInReqBody {
			attr.ReqBodyUsage = OmitAlways
		}

		// the immutable-computed plan modifier is only meaningful for computed or computed_optional
		// attributes; drop it if the attribute ultimately resolved to required/optional (e.g. also a
		// required path param)
		if attr.ImmutableComputed && attr.ComputedOptionalRequired != Computed && attr.ComputedOptionalRequired != ComputedOptional {
			attr.ImmutableComputed = false
		}

		attrIsComputed := attr.ComputedOptionalRequired == Computed
		attrIsOmittedInReqBody := attr.ReqBodyUsage == OmitAlways

		if nested := attr.NestedObject(); nested != nil {
			updateNestedComputabilityAndReqBodyUsage(&nested.Attributes, attrIsComputed, attrIsOmittedInReqBody)
		}
	}
}

func sortAttributes(attrs Attributes) {
	slices.SortFunc(attrs, func(a, b Attribute) int {
		return cmp.Compare(a.TFSchemaName, b.TFSchemaName)
	})
}

// mergeDataSourceAttributes merges path parameters with response attributes for data sources.
// params are enforced as required/optional; response attributes are marked computed (including all nested attributes).
// Aliases are applied to both path params and response attributes during merge to properly detect duplicates.
// If duplicates exist (same TFSchemaName after aliasing), Required always wins over Computed.
func mergeDataSourceAttributes(params, responseAttrs Attributes, aliases map[string]string) Attributes {
	merged := make(map[string]*Attribute) // key by TFSchemaName

	// Add path params as required (they identify the data source)
	// Apply aliases to path params during merge
	for i := range params {
		attr := params[i] // create a copy
		attr.ReqBodyUsage = OmitAlways

		// Apply alias if configured
		if alias, found := aliases[attr.APIName]; found {
			attr.TFSchemaName = stringcase.ToSnakeCase(alias)
			attr.TFModelName = stringcase.Capitalize(alias)
		}

		merged[attr.TFSchemaName] = &attr
	}

	// Add response attributes as computed (including all nested attributes)
	// Apply aliases to response attributes during merge to detect duplicates with aliased path params
	// If a duplicate exists and the existing one is Required, keep Required
	for i := range responseAttrs {
		attr := responseAttrs[i] // create a copy
		setAttributeComputedRecursive(&attr)

		// Apply alias if configured (same logic as path params)
		if alias, found := aliases[attr.APIName]; found {
			attr.TFSchemaName = stringcase.ToSnakeCase(alias)
			attr.TFModelName = stringcase.Capitalize(alias)
		}

		if existing, found := merged[attr.TFSchemaName]; found {
			// Duplicate found: keep Required over Computed (Required/Optional always wins)
			if existing.ComputedOptionalRequired != Required && existing.ComputedOptionalRequired != Optional {
				merged[attr.TFSchemaName] = &attr
			}
			// else: existing is Required, keep it
		} else {
			merged[attr.TFSchemaName] = &attr
		}
	}

	// Convert map to slice
	result := make(Attributes, 0, len(merged))
	for _, attr := range merged {
		result = append(result, *attr)
	}

	sortAttributes(result)

	return result
}

// setAttributeComputedRecursive sets an attribute and all its nested attributes to Computed.
// This is used for data source attributes where all values come from the API response.
func setAttributeComputedRecursive(attr *Attribute) {
	attr.ComputedOptionalRequired = Computed
	attr.ReqBodyUsage = OmitAlways
	// the immutable-computed plan modifier is resource-only; data source schemas never emit plan modifiers
	attr.ImmutableComputed = false

	if nested := attr.NestedObject(); nested != nil {
		for i := range nested.Attributes {
			setAttributeComputedRecursive(&nested.Attributes[i])
		}
		sortAttributes(nested.Attributes)
	}
}
