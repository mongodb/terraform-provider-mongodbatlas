package codespec

import (
	"errors"
	"fmt"
	"log"
	"slices"

	"github.com/pb33f/libopenapi/datamodel/high/base"
	high "github.com/pb33f/libopenapi/datamodel/high/v3"
)

const discriminatorExtensionKey = "x-xgen-discriminator"

const arraySemanticExtensionKey = "x-xgen-array-semantic"

const (
	arraySemanticList = "list"
	arraySemanticSet  = "set"
)

var ErrInvalidArraySemantic = errors.New("invalid " + arraySemanticExtensionKey + " value")

// ErrInvalidDiscriminator marks a misconfigured x-xgen-discriminator: generation must fail instead of
// degrading to a tolerant model, because validation would either be wrong or silently missing.
var ErrInvalidDiscriminator = errors.New("invalid " + discriminatorExtensionKey)

const serverComputedImmutableExtensionKey = "x-xgen-server-computed-immutable"

const serverComputedWhenClientOmittedExtensionKey = "x-xgen-server-computed-when-client-omitted"

// hiddenEnvExtensionKey marks spec elements hidden in some environments. Codegen does not act on it and
// does not exclude marked elements automatically: a leaked one must be added to `ignores` by hand.
// TODO(CLOUDP-496840): temporary, remove once the upstream spec no longer leaks prod-hidden elements.
const hiddenEnvExtensionKey = "x-xgen-hidden-env"

// DiscriminatorExtension represents the raw x-xgen-discriminator extension as declared in the OpenAPI spec.
type DiscriminatorExtension struct {
	Mapping      map[string]DiscriminatorExtensionType `yaml:"mapping"`
	PropertyName string                                `yaml:"propertyName"`
	// DefaultMapping optionally names a Mapping key applied when the selector property is omitted (null),
	// declared as x-xgen-discriminator.defaultMapping in the spec.
	DefaultMapping string `yaml:"defaultMapping,omitempty"`
}

type DiscriminatorExtensionType struct {
	// Discriminator is an optional nested discriminator scoped to this variant, declared as
	// x-xgen-discriminator.mapping.<value>.discriminator in the spec. Its propertyName must be
	// one of Properties because it discriminates a sibling attribute of the same object.
	Discriminator *DiscriminatorExtension `yaml:"discriminator,omitempty"`
	Properties    []string                `yaml:"properties,omitempty"`
	Required      []string                `yaml:"required,omitempty"`
}

type APISpecSchema struct {
	Schema *base.Schema
	Type   string
}

type APISpecResource struct {
	Description        *string
	DeprecationMessage *string
	CreateOp           *high.Operation
	ReadOp             *high.Operation
	UpdateOp           *high.Operation
	DeleteOp           *high.Operation
}

func (s *APISpecSchema) GetComputability(name string) ComputedOptionalRequired {
	if slices.Contains(s.Schema.Required, name) {
		return Required
	}

	return Optional
}

func (s *APISpecSchema) GetDeprecationMessage() *string {
	if s.Schema.Deprecated == nil || !(*s.Schema.Deprecated) {
		return nil
	}

	deprecationMessage := "This attribute has been deprecated"

	return &deprecationMessage
}

func (s *APISpecSchema) GetDescription() *string {
	if s.Schema.Description == "" {
		return nil
	}

	return &s.Schema.Description
}

func (s *APISpecSchema) IsSensitive() bool {
	return s.Schema.Format == OASFormatPassword
}

// GetXGenDiscriminator extracts the raw x-xgen-discriminator extension from the schema.
// Returns nil if the extension is absent or cannot be decoded.
func (s *APISpecSchema) GetXGenDiscriminator() *DiscriminatorExtension {
	if s.Schema.Extensions == nil {
		return nil
	}

	node, ok := s.Schema.Extensions.Get(discriminatorExtensionKey)
	if !ok || node == nil {
		return nil
	}

	var result DiscriminatorExtension
	if err := node.Decode(&result); err != nil {
		log.Printf("[WARN] Failed to decode %s extension: %s", discriminatorExtensionKey, err)
		return nil
	}

	return &result
}

// GetXGenArraySemantic returns the declared array semantic ("list" or "set"), or nil if the
// extension is absent. It returns an error wrapping ErrInvalidArraySemantic when the value is
// malformed or not one of the allowed values, so generation fails wherever the property appears.
func (s *APISpecSchema) GetXGenArraySemantic() (*string, error) {
	if s.Schema.Extensions == nil {
		return nil, nil
	}

	node, ok := s.Schema.Extensions.Get(arraySemanticExtensionKey)
	if !ok || node == nil {
		return nil, nil
	}

	var value string
	if err := node.Decode(&value); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidArraySemantic, err)
	}

	if value != arraySemanticList && value != arraySemanticSet {
		return nil, fmt.Errorf("%w: %q, expected %q or %q", ErrInvalidArraySemantic, value, arraySemanticList, arraySemanticSet)
	}

	return &value, nil
}

// GetXGenServerComputedImmutable reports whether the property is annotated with the
// x-xgen-server-computed-immutable extension set to true. Returns false if the extension is absent
// or cannot be decoded.
func (s *APISpecSchema) GetXGenServerComputedImmutable() bool {
	if s.Schema.Extensions == nil {
		return false
	}

	node, ok := s.Schema.Extensions.Get(serverComputedImmutableExtensionKey)
	if !ok || node == nil {
		return false
	}

	var value bool
	if err := node.Decode(&value); err != nil {
		log.Printf("[WARN] Failed to decode %s extension: %s", serverComputedImmutableExtensionKey, err)
		return false
	}

	return value
}

// GetXGenServerComputedWhenClientOmitted reports whether the property is annotated with the
// x-xgen-server-computed-when-client-omitted extension set to true. Returns false if the extension
// is absent or cannot be decoded.
func (s *APISpecSchema) GetXGenServerComputedWhenClientOmitted() bool {
	if s.Schema.Extensions == nil {
		return false
	}

	node, ok := s.Schema.Extensions.Get(serverComputedWhenClientOmittedExtensionKey)
	if !ok || node == nil {
		return false
	}

	var value bool
	if err := node.Decode(&value); err != nil {
		log.Printf("[WARN] Failed to decode %s extension: %s", serverComputedWhenClientOmittedExtensionKey, err)
		return false
	}

	return value
}
