package codespec

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/stringcase"
	"github.com/pb33f/libopenapi/orderedmap"
)

func buildResourceAttrs(s *APISpecSchema, opts *conversionOptions, ancestorsName string, isFromRequest bool) (Attributes, error) {
	objectAttributes := Attributes{}

	sortedProperties := orderedmap.SortAlpha(s.Schema.Properties)
	for pair := range orderedmap.Iterate(context.Background(), sortedProperties) {
		name := pair.Key()
		proxy := pair.Value()

		// skips properties hidden in the target environment by the upstream x-xgen-hidden-env
		// environment filter. The default target is prod: both prod and internal resources are
		// generated from the public prod spec, so anything not public in prod must not be
		// generated anywhere. The check runs on the raw proxy, before BuildSchema, so a hidden
		// property whose shape BuildSchema cannot infer is skipped instead of aborting generation.
		if proxyIsHiddenForEnv(proxy, opts.TargetEnv) {
			qualifiedName := name
			if ancestorsName != "" {
				qualifiedName = ancestorsName + "." + name
			}
			hiddenNote := ""
			if slices.Contains(s.Schema.Required, name) {
				hiddenNote = " (listed as required)"
			}
			log.Printf("[WARN] Ignoring property %q of resource %s: hidden in %q environment per %s extension%s", qualifiedName, opts.ResourceName, opts.TargetEnv, hiddenEnvExtensionKey, hiddenNote)
			continue
		}
		schema, err := BuildSchema(proxy)
		if err != nil {
			return nil, err
		}

		// ignores properties defined in request which are defined with readOnly (common in Atlas API Spec)
		if schema.Schema.ReadOnly != nil && *schema.Schema.ReadOnly && isFromRequest {
			continue
		}

		// with a non-prod target environment, elements hidden in prod are included on purpose;
		// log each one so it stays visible what is being generated beyond the public spec. Kept
		// after the skip checks above so the log only names properties that are actually generated.
		if opts.TargetEnv != DefaultTargetEnv && proxyIsHiddenForEnv(proxy, DefaultTargetEnv) {
			qualifiedName := name
			if ancestorsName != "" {
				qualifiedName = ancestorsName + "." + name
			}
			log.Printf("[INFO] Including property %q of resource %s: hidden in prod environment but target environment is %q", qualifiedName, opts.ResourceName, opts.TargetEnv)
		}

		computability := s.GetComputability(name)
		if isFromRequest && schema.GetXGenServerComputedWhenClientOmitted() {
			switch computability {
			case Optional:
				computability = ComputedOptional
			case Required:
				qualifiedName := name
				if ancestorsName != "" {
					qualifiedName = ancestorsName + "." + name
				}
				log.Printf("[WARN] Ignoring %s on required property %q (kept required)", serverComputedWhenClientOmittedExtensionKey, qualifiedName)
			case Computed, ComputedOptional:
				// already computed; nothing to promote
			}
		}

		attribute, err := schema.buildResourceAttr(opts, name, ancestorsName, computability, isFromRequest)
		if err != nil {
			return nil, err
		}

		if attribute != nil {
			if schema.GetXGenServerComputedImmutable() {
				if schema.Schema.ReadOnly != nil && *schema.Schema.ReadOnly {
					attribute.ImmutableComputed = true
				} else {
					log.Printf("[WARN] Ignoring %s on non-readOnly property %q", serverComputedImmutableExtensionKey, name)
				}
			}
			objectAttributes = append(objectAttributes, *attribute)
		}
	}

	return objectAttributes, nil
}

func (s *APISpecSchema) buildResourceAttr(opts *conversionOptions, name, ancestorsName string, computability ComputedOptionalRequired, isFromRequest bool) (*Attribute, error) {
	switch s.Type {
	case OASTypeString:
		return s.buildStringAttr(name, computability)
	case OASTypeInteger:
		return s.buildIntegerAttr(name, computability)
	case OASTypeNumber:
		return s.buildNumberAttr(name, computability)
	case OASTypeBoolean:
		return s.buildBoolAttr(name, computability)
	case OASTypeArray:
		return s.buildArrayAttr(opts, name, ancestorsName, computability, isFromRequest)
	case OASTypeObject:
		if s.Schema.AdditionalProperties != nil && s.Schema.AdditionalProperties.IsA() {
			return s.buildMapAttr(opts, name, ancestorsName, computability, isFromRequest)
		}
		return s.buildSingleNestedAttr(opts, name, ancestorsName, computability, isFromRequest)
	default:
		return nil, fmt.Errorf("invalid schema type '%s'", s.Type)
	}
}

func (s *APISpecSchema) buildStringAttr(name string, computability ComputedOptionalRequired) (*Attribute, error) {
	result := &Attribute{
		TFSchemaName:             stringcase.ToSnakeCase(name),
		TFModelName:              stringcase.Capitalize(name),
		APIName:                  name,
		ComputedOptionalRequired: computability,
		DeprecationMessage:       s.GetDeprecationMessage(),
		Description:              s.GetDescription(),
		Sensitive:                s.IsSensitive(),
		String:                   &StringAttribute{},
	}

	if s.Schema.Default != nil {
		var staticDefault string
		if err := s.Schema.Default.Decode(&staticDefault); err == nil {
			result.ComputedOptionalRequired = ComputedOptional

			result.String.Default = &staticDefault
		}
	}

	return result, nil
}

func (s *APISpecSchema) buildIntegerAttr(name string, computability ComputedOptionalRequired) (*Attribute, error) {
	result := &Attribute{
		TFSchemaName:             stringcase.ToSnakeCase(name),
		TFModelName:              stringcase.Capitalize(name),
		APIName:                  name,
		ComputedOptionalRequired: computability,
		DeprecationMessage:       s.GetDeprecationMessage(),
		Description:              s.GetDescription(),
		Int64:                    &Int64Attribute{},
	}

	if s.Schema.Default != nil {
		var staticDefault int64
		if err := s.Schema.Default.Decode(&staticDefault); err == nil {
			result.ComputedOptionalRequired = ComputedOptional

			result.Int64.Default = &staticDefault
		}
	}

	return result, nil
}

func (s *APISpecSchema) buildNumberAttr(name string, computability ComputedOptionalRequired) (*Attribute, error) {
	if s.Schema.Format == OASFormatDouble || s.Schema.Format == OASFormatFloat {
		result := &Attribute{
			TFSchemaName:             stringcase.ToSnakeCase(name),
			TFModelName:              stringcase.Capitalize(name),
			APIName:                  name,
			ComputedOptionalRequired: computability,
			DeprecationMessage:       s.GetDeprecationMessage(),
			Description:              s.GetDescription(),
			Float64:                  &Float64Attribute{},
		}

		if s.Schema.Default != nil {
			var staticDefault float64
			if err := s.Schema.Default.Decode(&staticDefault); err == nil {
				result.ComputedOptionalRequired = ComputedOptional

				result.Float64.Default = &staticDefault
			}
		}

		return result, nil
	}

	return &Attribute{
		TFSchemaName:             stringcase.ToSnakeCase(name),
		TFModelName:              stringcase.Capitalize(name),
		APIName:                  name,
		ComputedOptionalRequired: computability,
		DeprecationMessage:       s.GetDeprecationMessage(),
		Description:              s.GetDescription(),
		Number:                   &NumberAttribute{},
	}, nil
}

func (s *APISpecSchema) buildBoolAttr(name string, computability ComputedOptionalRequired) (*Attribute, error) {
	result := &Attribute{
		TFSchemaName:             stringcase.ToSnakeCase(name),
		TFModelName:              stringcase.Capitalize(name),
		APIName:                  name,
		ComputedOptionalRequired: computability,
		DeprecationMessage:       s.GetDeprecationMessage(),
		Description:              s.GetDescription(),
		Bool:                     &BoolAttribute{},
	}

	if s.Schema.Default != nil {
		var staticDefault bool
		if err := s.Schema.Default.Decode(&staticDefault); err == nil {
			result.ComputedOptionalRequired = ComputedOptional
			result.Bool.Default = &staticDefault
		}
	}

	return result, nil
}

// buildRegularCollectionAttribute creates an attribute for list/set of regular (non-nested) element types.
func (s *APISpecSchema) buildRegularCollectionAttribute(name, tfModelName string, computability ComputedOptionalRequired, isSet bool, elemType ElemType) *Attribute {
	attr := &Attribute{
		TFSchemaName:             stringcase.ToSnakeCase(name),
		TFModelName:              tfModelName,
		APIName:                  name,
		ComputedOptionalRequired: computability,
		DeprecationMessage:       s.GetDeprecationMessage(),
		Description:              s.GetDescription(),
	}

	if isSet {
		attr.CustomType = NewCustomSetType(elemType)
		attr.Set = &SetAttribute{ElementType: elemType}
	} else {
		attr.CustomType = NewCustomListType(elemType)
		attr.List = &ListAttribute{ElementType: elemType}
	}

	return attr
}

// buildNestedCollectionAttribute creates an attribute for list/set of nested objects (with attributes).
func (s *APISpecSchema) buildNestedCollectionAttribute(name, tfModelName, nestedObjectName string, computability ComputedOptionalRequired, isSet bool, nestedObject NestedAttributeObject) *Attribute {
	attr := &Attribute{
		TFSchemaName:             stringcase.ToSnakeCase(name),
		TFModelName:              tfModelName,
		APIName:                  name,
		ComputedOptionalRequired: computability,
		DeprecationMessage:       s.GetDeprecationMessage(),
		Description:              s.GetDescription(),
	}

	if isSet {
		attr.CustomType = NewCustomNestedSetType(nestedObjectName)
		attr.SetNested = &SetNestedAttribute{NestedObject: nestedObject}
	} else {
		attr.CustomType = NewCustomNestedListType(nestedObjectName)
		attr.ListNested = &ListNestedAttribute{NestedObject: nestedObject}
	}

	return attr
}

func (s *APISpecSchema) buildArrayAttr(opts *conversionOptions, name, ancestorsName string, computability ComputedOptionalRequired, isFromRequest bool) (*Attribute, error) {
	if !s.Schema.Items.IsA() {
		return nil, fmt.Errorf("invalid array items property, schema doesn't exist: %s", name)
	}

	itemSchema, err := BuildSchema(s.Schema.Items.A)
	if err != nil {
		return nil, fmt.Errorf("error while building nested schema %s: %w", name, err)
	}

	isSet := s.Schema.UniqueItems != nil && *s.Schema.UniqueItems
	if semantic, err := s.GetXGenArraySemantic(); err != nil {
		return nil, fmt.Errorf("property %q: %w", name, err)
	} else if semantic != nil {
		isSet = *semantic == arraySemanticSet // extension overrides the uniqueItems heuristic in both directions
	}
	tfModelName := stringcase.Capitalize(name)

	if itemSchema.Type == OASTypeObject {
		fullName := ancestorsName + tfModelName
		objectAttributes, err := buildResourceAttrs(itemSchema, opts, fullName, isFromRequest)
		if err != nil {
			return nil, fmt.Errorf("error while building nested schema %s: %w", name, err)
		}

		nestedObject := NestedAttributeObject{
			Discriminator: extractDiscriminator(opts, itemSchema),
			Attributes:    objectAttributes,
		}
		if len(nestedObject.Attributes) == 0 {
			// objects without attributes use JSON custom type as element
			result := s.buildRegularCollectionAttribute(name, tfModelName, computability, isSet, CustomTypeJSON)
			return result, nil
		}

		result := s.buildNestedCollectionAttribute(name, tfModelName, fullName, computability, isSet, nestedObject)
		return result, nil
	}

	elemType, err := itemSchema.buildElementType()
	if err != nil {
		return nil, fmt.Errorf("error while building nested schema %s: %w", name, err)
	}

	result := s.buildRegularCollectionAttribute(name, tfModelName, computability, isSet, elemType)

	if s.Schema.Default != nil {
		var staticDefault bool
		if err := s.Schema.Default.Decode(&staticDefault); err == nil {
			result.ComputedOptionalRequired = ComputedOptional
			result.Bool.Default = &staticDefault
		}
	}

	return result, nil
}

func (s *APISpecSchema) buildMapAttr(opts *conversionOptions, name, ancestorsName string, computability ComputedOptionalRequired, isFromRequest bool) (*Attribute, error) {
	mapSchema, err := BuildSchema(s.Schema.AdditionalProperties.A)
	if err != nil {
		return nil, err
	}

	result := &Attribute{
		TFSchemaName:             stringcase.ToSnakeCase(name),
		TFModelName:              stringcase.Capitalize(name),
		APIName:                  name,
		ComputedOptionalRequired: computability,
		DeprecationMessage:       s.GetDeprecationMessage(),
		Description:              s.GetDescription(),
	}

	if mapSchema.Type == OASTypeObject {
		fullName := ancestorsName + result.TFModelName
		mapAttributes, err := buildResourceAttrs(mapSchema, opts, fullName, isFromRequest)
		if err != nil {
			return nil, err
		}

		if len(mapAttributes) == 0 {
			// objects without attributes use JSON custom type
			result.CustomType = NewCustomMapType(CustomTypeJSON)
			result.Map = &MapAttribute{
				ElementType: CustomTypeJSON,
			}
		} else {
			result.CustomType = NewCustomNestedMapType(fullName)
			result.MapNested = &MapNestedAttribute{
				NestedObject: NestedAttributeObject{
					Discriminator: extractDiscriminator(opts, mapSchema),
					Attributes:    mapAttributes,
				},
			}
		}
	} else {
		elemType, err := mapSchema.buildElementType()
		if err != nil {
			return nil, err
		}

		result.CustomType = NewCustomMapType(elemType)
		result.Map = &MapAttribute{
			ElementType: elemType,
		}
	}

	return result, nil
}

func (s *APISpecSchema) buildSingleNestedAttr(opts *conversionOptions, name, ancestorsName string, computability ComputedOptionalRequired, isFromRequest bool) (*Attribute, error) {
	attr := &Attribute{
		TFSchemaName:             stringcase.ToSnakeCase(name),
		TFModelName:              stringcase.Capitalize(name),
		APIName:                  name,
		ComputedOptionalRequired: computability,
		DeprecationMessage:       s.GetDeprecationMessage(),
		Description:              s.GetDescription(),
	}
	fullName := ancestorsName + attr.TFModelName
	objectAttributes, err := buildResourceAttrs(s, opts, fullName, isFromRequest)
	if err != nil {
		return nil, err
	}
	if len(objectAttributes) > 0 {
		attr.CustomType = NewCustomObjectType(fullName)
		attr.SingleNested = &SingleNestedAttribute{
			NestedObject: NestedAttributeObject{
				Discriminator: extractDiscriminator(opts, s),
				Attributes:    objectAttributes,
			},
		}
	} else { // objects without attributes use JSON custom type
		attr.CustomType = &CustomTypeJSONVar
		attr.String = &StringAttribute{}
	}
	return attr, nil
}
