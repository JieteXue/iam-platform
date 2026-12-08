package scim

// SupportFeature is the SCIM `{"supported": bool}` shape.
type SupportFeature struct {
	Supported bool `json:"supported"`
}

// BulkConfig declares bulk support (off).
type BulkConfig struct {
	Supported      bool `json:"supported"`
	MaxOperations  int  `json:"maxOperations"`
	MaxPayloadSize int  `json:"maxPayloadSize"`
}

// FilterConfig declares filter support and the maximum page size.
type FilterConfig struct {
	Supported  bool `json:"supported"`
	MaxResults int  `json:"maxResults"`
}

// AuthenticationScheme describes how clients authenticate to this server.
type AuthenticationScheme struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SpecURI     string `json:"specUri,omitempty"`
	Primary     bool   `json:"primary,omitempty"`
}

// ServiceProviderConfig is the /ServiceProviderConfig document.
type ServiceProviderConfig struct {
	Schemas               []string               `json:"schemas"`
	DocumentationURI      string                 `json:"documentationUri,omitempty"`
	Patch                 SupportFeature         `json:"patch"`
	Bulk                  BulkConfig             `json:"bulk"`
	Filter                FilterConfig           `json:"filter"`
	ChangePassword        SupportFeature         `json:"changePassword"`
	Sort                  SupportFeature         `json:"sort"`
	ETag                  SupportFeature         `json:"etag"`
	AuthenticationSchemes []AuthenticationScheme `json:"authenticationSchemes"`
}

// ResourceType is an entry of /ResourceTypes.
type ResourceType struct {
	Schemas     []string `json:"schemas"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Endpoint    string   `json:"endpoint"`
	Description string   `json:"description,omitempty"`
	Schema      string   `json:"schema"`
	Meta        Meta     `json:"meta"`
}

// SchemaAttribute is one attribute of a /Schemas document.
type SchemaAttribute struct {
	Name          string            `json:"name"`
	Type          string            `json:"type"`
	MultiValued   bool              `json:"multiValued"`
	Description   string            `json:"description,omitempty"`
	Required      bool              `json:"required"`
	CaseExact     bool              `json:"caseExact"`
	Mutability    string            `json:"mutability"`
	Returned      string            `json:"returned"`
	Uniqueness    string            `json:"uniqueness"`
	SubAttributes []SchemaAttribute `json:"subAttributes,omitempty"`
}

// SchemaResource is a /Schemas document.
type SchemaResource struct {
	Schemas     []string          `json:"schemas"`
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Attributes  []SchemaAttribute `json:"attributes"`
	Meta        Meta              `json:"meta"`
}

// ServiceProviderConfigDocument describes what this minimal server supports.
func ServiceProviderConfigDocument() *ServiceProviderConfig {
	return &ServiceProviderConfig{
		Schemas:          []string{SchemaServiceProviderConfig},
		DocumentationURI: "/docs/guides/scim.md",
		Patch:            SupportFeature{Supported: true},
		Bulk:             BulkConfig{Supported: false},
		Filter:           FilterConfig{Supported: true, MaxResults: 200},
		ChangePassword:   SupportFeature{Supported: false},
		Sort:             SupportFeature{Supported: false},
		ETag:             SupportFeature{Supported: false},
		AuthenticationSchemes: []AuthenticationScheme{{
			Type:        "oauthbearertoken",
			Name:        "OAuth Bearer Token",
			Description: "Realm administrator token (role iam-admin) issued by the IAM Keycloak realm.",
			Primary:     true,
		}},
	}
}

// ResourceTypesDocument lists the User and Group resource types.
func ResourceTypesDocument(basePath string) *ListResponse {
	if basePath == "" {
		basePath = BasePath
	}
	types := []any{
		ResourceType{
			Schemas: []string{SchemaResourceType}, ID: "User", Name: "User",
			Endpoint: "/Users", Description: "IAM user", Schema: SchemaUser,
			Meta: Meta{ResourceType: "ResourceType", Location: basePath + "/ResourceTypes/User"},
		},
		ResourceType{
			Schemas: []string{SchemaResourceType}, ID: "Group", Name: "Group",
			Endpoint: "/Groups", Description: "IAM group", Schema: SchemaGroup,
			Meta: Meta{ResourceType: "ResourceType", Location: basePath + "/ResourceTypes/Group"},
		},
	}
	return NewListResponse(len(types), 1, len(types), types)
}

// SchemasDocument returns the minimal attribute definitions this server honours.
func SchemasDocument(basePath string) *ListResponse {
	if basePath == "" {
		basePath = BasePath
	}
	user := SchemaResource{
		Schemas: []string{SchemaSchema}, ID: SchemaUser, Name: "User",
		Description: "IAM user (subset of RFC 7643)",
		Attributes: []SchemaAttribute{
			{Name: "userName", Type: "string", Required: true, CaseExact: false, Mutability: "readWrite", Returned: "default", Uniqueness: "server"},
			{Name: "displayName", Type: "string", Mutability: "readWrite", Returned: "default", Uniqueness: "none"},
			{Name: "active", Type: "boolean", Mutability: "readWrite", Returned: "default", Uniqueness: "none"},
			{Name: "emails", Type: "complex", MultiValued: true, Mutability: "readWrite", Returned: "default", Uniqueness: "none",
				SubAttributes: []SchemaAttribute{
					{Name: "value", Type: "string", Mutability: "readWrite", Returned: "default", Uniqueness: "none"},
					{Name: "type", Type: "string", Mutability: "readWrite", Returned: "default", Uniqueness: "none"},
					{Name: "primary", Type: "boolean", Mutability: "readWrite", Returned: "default", Uniqueness: "none"},
				}},
		},
		Meta: Meta{ResourceType: "Schema", Location: basePath + "/Schemas/" + SchemaUser},
	}
	group := SchemaResource{
		Schemas: []string{SchemaSchema}, ID: SchemaGroup, Name: "Group",
		Description: "IAM group (subset of RFC 7643)",
		Attributes: []SchemaAttribute{
			{Name: "displayName", Type: "string", Required: true, Mutability: "readWrite", Returned: "default", Uniqueness: "server"},
			{Name: "members", Type: "complex", MultiValued: true, Mutability: "readWrite", Returned: "default", Uniqueness: "none",
				SubAttributes: []SchemaAttribute{
					{Name: "value", Type: "string", Mutability: "readWrite", Returned: "default", Uniqueness: "none"},
					{Name: "display", Type: "string", Mutability: "readOnly", Returned: "default", Uniqueness: "none"},
				}},
		},
		Meta: Meta{ResourceType: "Schema", Location: basePath + "/Schemas/" + SchemaGroup},
	}
	docs := []any{user, group}
	return NewListResponse(len(docs), 1, len(docs), docs)
}
