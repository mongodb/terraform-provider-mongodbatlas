package config

type Config struct {
	Resources map[string]Resource `yaml:"resources"`
}

type Resource struct {
	Create             *APIOperation `yaml:"create"`
	Read               *APIOperation `yaml:"read"`
	Update             *APIOperation `yaml:"update"`
	Delete             *APIOperation `yaml:"delete"`
	MoveState          *MoveState    `yaml:"move_state"`
	IDAttributes       []string      `yaml:"id_attributes"`
	DeprecationMessage *string       `yaml:"deprecation_message"`
	DataSources        *DataSources  `yaml:"datasources"`    // when defined, data source(s) are generated with independent schema options
	VersionHeader      string        `yaml:"version_header"` // pins the API version; when not defined, each operation uses its newest version in the API Spec (same as for its schema)
	SchemaOptions      SchemaOptions `yaml:"schema"`
}

// DataSources defines the configuration for generating data sources independently from resources
type DataSources struct {
	Read *APIOperation `yaml:"read"` // singular data source read operation
	List *APIOperation `yaml:"list"` // plural data source list operation
	// PluralOverrides apply to the plural data source only, for when it needs different settings than the singular one
	// for an attribute with the same path (e.g. a filter query param sharing its name with an output attribute). A key
	// here replaces the whole entry for the same path in schema.overrides, so an empty entry (`{}`) opts the plural out
	// of a shared override. Keys are exact paths: a key without the `results.` prefix targets a root-level attribute,
	// never the one under `results`.
	PluralOverrides map[string]Override `yaml:"plural_overrides"`
	SchemaOptions   SchemaOptions       `yaml:"schema"` // data source specific schema options (aliases, overrides, ignores), shared by the singular and plural data sources
}

type APIOperation struct {
	Wait *Wait `yaml:"wait"`
	// PreWait (create only) waits with the read operation before the create call and shares the create timeout with Wait.
	// Use it when create acts on something the API discovers asynchronously: the streams VPC peering `:accept` returns
	// 202 before the Atlas scan discovers the request and silently drops it (verified in QA), so a retry on 404 would not help.
	PreWait           *Wait     `yaml:"pre_wait"`
	ListItem          *ListItem `yaml:"list_item"` // read only: builds the schema from an array item in the response and selects the matching item
	Path              string    `yaml:"path"`
	Method            string    `yaml:"method"`
	StaticRequestBody string    `yaml:"static_request_body"`
	SchemaIgnore      bool      `yaml:"schema_ignore"`
	ResetsToDefaults  bool      `yaml:"resets_to_defaults"`
}

// ListItem is for read operations without a GET-by-id: the read returns a list or a parent object, and the
// resource is one item of an array in that response.
type ListItem struct {
	ArrayProperty string `yaml:"array_property"` // camelCase array property in the read response, e.g. "results" for list endpoints
	KeyProperty   string `yaml:"key_property"`   // camelCase item property matched against KeyAttribute, e.g. "name"
	KeyAttribute  string `yaml:"key_attribute"`  // snake_case schema attribute holding the value of KeyProperty, e.g. "secret_id"
}

type Wait struct {
	StateProperty            string `yaml:"state_property"`             // defined in camel case as found in API response body, e.g. "stateName"
	ErrorDescriptionProperty string `yaml:"error_description_property"` // defined in camel case as found in API response body, e.g. "errorMessage"
	// FailureConditions fail the wait immediately when a camelCase response property has one of the values, checked
	// before state_property, e.g. {localStatus: [SCAN_FAILED]} when a second status reports failures.
	FailureConditions map[string][]string `yaml:"failure_conditions"`
	PendingStates     []string            `yaml:"pending_states"`
	TargetStates      []string            `yaml:"target_states"`
	TimeoutSeconds    int                 `yaml:"timeout_seconds"`
	MinTimeoutSeconds int                 `yaml:"min_timeout_seconds"`
	DelaySeconds      int                 `yaml:"delay_seconds"`
}

type MoveState struct {
	SourceResources []string `yaml:"source_resources"`
}

type SchemaOptions struct {
	Aliases   map[string]string   `yaml:"aliases"` // keys and values use camelCase (e.g., groupId: projectId, nestedObject.innerAttr: renamedAttr). Supports path params and request/response body fields via APIName preservation and apiname tag generation
	Overrides map[string]Override `yaml:"overrides"`
	Ignores   []string            `yaml:"ignores"`
	// DiscriminatorTypes optionally restricts a polymorphic schema's discriminator to the listed type
	// values. Use it when an endpoint reuses a broad shared schema but only supports a subset of its
	// types (e.g. failover connections reuse StreamsConnection but only support Kafka/Cluster). Pruning
	// keeps the generated docs' per-type sections, the "for type:" description prefixes, and the runtime
	// discriminator validation limited to the supported types. Empty means keep every type.
	//
	// LIMITATION: this is a single, schema-wide option, not per-attribute. It is applied to every
	// discriminator in the schema (root and nested) whose mapping contains all listed types, so it
	// assumes the schema has one polymorphic dimension. It cannot target a specific nested discriminator
	// and is unsuitable for a schema with multiple distinct polymorphic dimensions that share type
	// values (an unrelated nested discriminator whose universe is a superset of the listed types would
	// also be pruned). Discriminators that don't contain all listed types are left untouched.
	//
	// This is a stopgap for downstream schemas that over-broadly reuse a shared type; prefer fixing the
	// source spec to expose only the supported types, and remove this option once no schema needs it.
	DiscriminatorTypes []string `yaml:"discriminator_types,omitempty"`
	ExpandedModel      bool     `yaml:"expanded_model"`
}

type Override struct {
	Computability      *Computability `yaml:"computability,omitempty"`
	Sensitive          *bool          `yaml:"sensitive"`
	RequestBodyUsage   *ReqBodyUsage  `yaml:"request_body_usage,omitempty"`
	SkipStateListMerge *bool          `yaml:"skip_state_list_merge"`
	ImmutableComputed  *bool          `yaml:"immutable_computed"` // Generates UseStateForUnknown() plan modifier; only meaningful for computed/computed_optional attributes on resource schemas (not data sources).
	RequiresReplace    *bool          `yaml:"requires_replace"`   // Generates RequiresReplace() plan modifier (RequiresReplaceIfConfigured() for computed_optional) instead of CreateOnly(); not allowed on computed attributes; resource schemas only (not data sources).
	Type               *Type          `yaml:"type"`
	Description        string         `yaml:"description"`
	PlanModifiers      []PlanModifier `yaml:"plan_modifiers"`
	Validators         []Validator    `yaml:"validators"`
	IgnoreValidators   []string       `yaml:"ignore_validators"`
}

type PlanModifier struct {
	Definition string   `yaml:"definition"`
	Imports    []string `yaml:"imports"`
}

type Validator struct {
	Definition string   `yaml:"definition"`
	Imports    []string `yaml:"imports"`
}

type Computability struct {
	Optional bool `yaml:"optional"`
	Computed bool `yaml:"computed"`
	Required bool `yaml:"required"`
}

type ReqBodyUsage string

const (
	SendNullAsNullOnUpdate  ReqBodyUsage = "send_null_as_null_on_update"  // attributes with null value are sent as null in update request body
	SendNullAsEmptyOnUpdate ReqBodyUsage = "send_null_as_empty_on_update" // attributes with null value are sent as empty in update request body (collections only)
)

type Type string

const (
	List Type = "list"
	Set  Type = "set"
)
