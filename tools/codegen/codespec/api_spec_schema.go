package codespec

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/pb33f/go-yaml"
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

const serverComputedImmutableExtensionKey = "x-xgen-server-computed-immutable"

const serverComputedWhenClientOmittedExtensionKey = "x-xgen-server-computed-when-client-omitted"

const hiddenEnvExtensionKey = "x-xgen-hidden-env"

// xgenExtensionPrefix matches every x-xgen-* vendor extension key.
const xgenExtensionPrefix = "x-xgen-"

// prodEnvironment is the environment name whose hidden properties must not leak into the provider.
const prodEnvironment = "prod"

// DiscriminatorExtension represents the raw x-xgen-discriminator extension as declared in the OpenAPI spec.
type DiscriminatorExtension struct {
	Mapping      map[string]DiscriminatorExtensionType `yaml:"mapping"`
	PropertyName string                                `yaml:"propertyName"`
}

type DiscriminatorExtensionType struct {
	Properties []string `yaml:"properties,omitempty"`
	Required   []string `yaml:"required,omitempty"`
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

// GetXGenHiddenEnvs returns the environment tokens declared in the `envs` field of the
// x-xgen-hidden-env extension, or nil if the extension is absent. `envs` can be a single string
// (comma-separated values are split) or a list of environment names. A malformed extension logs a
// [WARN] and returns nil rather than silently treating the property as visible.
func (s *APISpecSchema) GetXGenHiddenEnvs() []string {
	if s.Schema.Extensions == nil {
		return nil
	}

	node, ok := s.Schema.Extensions.Get(hiddenEnvExtensionKey)
	if !ok || node == nil {
		return nil
	}

	var ext struct {
		Envs yaml.Node `yaml:"envs"`
	}
	if err := node.Decode(&ext); err != nil {
		log.Printf("[WARN] Failed to decode %s extension: %s", hiddenEnvExtensionKey, err)
		return nil
	}

	return envTokensFromNode(&ext.Envs)
}

func envTokensFromNode(node *yaml.Node) []string {
	if node == nil || node.Kind == 0 { // Kind 0 means the `envs` field was absent
		return nil
	}
	switch node.Kind {
	case yaml.ScalarNode:
		return splitEnvTokens(node.Value)
	case yaml.SequenceNode:
		var tokens []string
		for _, item := range node.Content {
			tokens = append(tokens, splitEnvTokens(item.Value)...)
		}
		return tokens
	case yaml.DocumentNode, yaml.MappingNode, yaml.AliasNode, yaml.StreamNode:
		log.Printf("[WARN] Unexpected structure for %s extension, expected a string or a list of environment names", hiddenEnvExtensionKey)
		return nil
	}
	return nil
}

func splitEnvTokens(value string) []string {
	var tokens []string
	for token := range strings.SplitSeq(value, ",") {
		if token = strings.TrimSpace(token); token != "" {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

// IsHiddenForEnv reports whether the property is hidden in the given environment per the
// x-xgen-hidden-env extension. Environment names are matched exactly against the comma-separated
// `envs` tokens (e.g. `preprod` does not match `prod`), consistent with the upstream filter in
// mongodb/openapi. The marker can sit on the property itself or on any schema reached through an
// allOf/oneOf/anyOf composition branch (e.g. a `$ref` wrapper annotated by the upstream
// environment filter), so composition branches are inspected too.
func (s *APISpecSchema) IsHiddenForEnv(env string) bool {
	return schemaIsHiddenForEnv(s.Schema, env, map[*base.Schema]bool{})
}

func schemaIsHiddenForEnv(schema *base.Schema, env string, visited map[*base.Schema]bool) bool {
	if schema == nil || visited[schema] { // visited guards against reference cycles
		return false
	}
	visited[schema] = true

	if slices.Contains((&APISpecSchema{Schema: schema}).GetXGenHiddenEnvs(), env) {
		return true
	}

	for _, branches := range [][]*base.SchemaProxy{schema.AllOf, schema.OneOf, schema.AnyOf} {
		for i := range branches {
			built, err := branches[i].BuildSchema()
			if err != nil {
				continue
			}
			if schemaIsHiddenForEnv(built, env, visited) {
				return true
			}
		}
	}
	return false
}

// IsHiddenInProd reports whether the property is hidden in the production environment, the
// environment the Terraform provider targets.
func (s *APISpecSchema) IsHiddenInProd() bool {
	return s.IsHiddenForEnv(prodEnvironment)
}
