---
subcategory: "Organizations"
---

# Resource: mongodbatlas_organization

`mongodbatlas_organization` provides programmatic management (including creation) of a MongoDB Atlas Organization resource.

The [Official MongoDB Atlas Organization Module](https://registry.terraform.io/modules/terraform-mongodbatlas-modules/organization/mongodbatlas/latest) simplifies organization creation and management with support for resource policies.

~> **IMPORTANT NOTE:**  When you establish an Atlas organization using this resource, it automatically generates a set of initial credentials. Defining `description` and `role_names` creates a Programmatic API Key (public and private key) — in this case, `role_names` must have the ORG_OWNER role specified. Defining a `service_account` block creates a [Service Account](../guides/provider-configuration#service-account-recommended) (client ID and client secret) instead. The API does not allow creating both in the same request. These credential values are stored in the Terraform state and used by the resource for subsequent operations on the organization.

~> **IMPORTANT NOTE:** To use this resource, the requesting API Key must have the Organization Owner role. The requesting API Key's organization must be a paying organization. To learn more, see Configure a Paying Organization in the MongoDB Atlas documentation.

## Example Usage

### With Programmatic API Key

```terraform
resource "mongodbatlas_organization" "this" {
  org_owner_id = "<ORG_OWNER_ID>"
  name = "testCreateORG"
  description = "test API key from Org Creation"
  role_names = ["ORG_OWNER"]
}
```

### With Service Account

```terraform
resource "mongodbatlas_organization" "this" {
  org_owner_id = "<ORG_OWNER_ID>"
  name = "testCreateORG"

  service_account {
    name                       = "my-sa"
    description                = "Service Account from Org Creation"
    roles                      = ["ORG_OWNER"]
    secret_expires_after_hours = 8760
  }
}

output "service_account_secret" {
  value     = try(mongodbatlas_organization.this.service_account[0].secrets[0].secret, null)
  sensitive = true
}
```

~> **NOTE:** When a `service_account` block is defined, a Service Account is created instead of a Programmatic API Key. The `public_key` and `private_key` attributes will not be populated in this case.

### Further Examples
- [Organization setup - step 1](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_organization/organization-step-1)
- [Organization setup - step 2](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_organization/organization-step-2)
- [Organization import](https://github.com/mongodb/terraform-provider-mongodbatlas/tree/v2.23.0/examples/mongodbatlas_organization/organization-import)

## Argument Reference

* `name` - (Required) The name of the organization.
* `org_owner_id` - (Optional) Unique 24-hexadecimal digit string that identifies the Atlas user that you want to assign the Organization Owner role. This user must be a member of the same organization as the calling API key.  This is only required when authenticating with Programmatic API Keys. [MongoDB Atlas Admin API - Get User By Username](https://www.mongodb.com/docs/atlas/reference/api-resources-spec/#tag/MongoDB-Cloud-Users/operation/getUserByUsername). This attribute is required in creation and can't be updated later.
* `description` - (Optional) Programmatic API Key description. This attribute is required in creation and can't be updated later.

~> **NOTE:** Creating an organization will return a set of credentials that are stored in the Terraform state and used by the `mongodbatlas_organization` resource for subsequent operations (read, update, delete) on the new organization. The credentials stored depend on the authentication method used during creation:
- **Programmatic API Key:** `public_key` and `private_key` are stored. These credentials do not expire.
- **Service Account:** `service_account.client_id` and `service_account.secrets.0.secret` are stored. Service Account secrets expire after the configured `secret_expires_after_hours` period. When the secret expires, the resource automatically falls back to provider-level credentials for subsequent operations.
- In case of importing the resource, no organization-specific credentials are stored and provider credentials are used instead.
- Terraform state contains sensitive credential data. Follow [Terraform's best practices for sensitive data in state](https://developer.hashicorp.com/terraform/language/state/sensitive-data).

* `role_names` - (Optional) List of Organization roles that the Programmatic API key needs to have. Ensure that you provide at least one role and ensure all roles are valid for the Organization.  You must specify an array even if you are only associating a single role with the Programmatic API key. The [MongoDB Documentation](https://www.mongodb.com/docs/atlas/reference/user-roles/#organization-roles) describes the roles that you can assign to a Programmatic API key. This attribute is required in creation and can't be updated later.
* `federation_settings_id` - (Optional) Unique 24-hexadecimal digit string that identifies the federation to link the newly created organization to. If specified, the proposed Organization Owner of the new organization must have the Organization Owner role in an organization associated with the federation. This attribute can't be updated after creation.
* `api_access_list_required` - (Optional) Flag that indicates whether to require API operations to originate from an IP Address added to the API access list for the specified organization.
* `multi_factor_auth_required` - (Optional) Flag that indicates whether to require users to set up Multi-Factor Authentication (MFA) before accessing the specified organization. To learn more, see: https://www.mongodb.com/docs/atlas/security-multi-factor-authentication/.
* `restrict_employee_access` - (Optional) Flag that indicates whether to block MongoDB Support from accessing Atlas infrastructure for any deployment in the specified organization without explicit permission. Once this setting is turned on, you can grant MongoDB Support a 24-hour bypass access to the Atlas deployment to resolve support issues. To learn more, see: https://www.mongodb.com/docs/atlas/security-restrict-support-access/.
* `gen_ai_features_enabled` - (Optional) Flag that indicates whether this organization has access to generative AI features. This setting only applies to Atlas Commercial and defaults to `true`. With this setting on, Project Owners may be able to enable or disable individual AI features at the project level. To learn more, see https://www.mongodb.com/docs/generative-ai-faq/.
* `security_contact` - (Optional) String that specifies a single email address for the specified organization to receive security-related notifications. Specifying a security contact does not grant them authorization or access to Atlas for security decisions or approvals.
* `operations_contact` - (Optional, **Deprecated**) Use `operations_contacts` instead. String that specifies a distribution list email address for the specified organization to receive proactive notifications about its infrastructure. The operations contact is used for notifications only and is not authorized to make decisions or approvals. Remove the attribute from your configuration, or set it to `null`, to clear an existing operations contact. Atlas stores this attribute and `operations_contacts` separately, so changing one in Terraform does not change the other. If you set both, Atlas sends notifications to the addresses in both, and neither takes precedence. See [Migrate to operations_contacts](#migrate-to-operations_contacts).
* `operations_contacts` - (Optional) Set of 1 to 100 email addresses for the specified organization to receive proactive notifications about its infrastructure. Each address can have at most 254 characters, and all addresses combined at most 1,024 characters. Addresses that differ only in case are distinct. Remove the attribute from your configuration, or set it to `null`, to clear the existing addresses. An empty set is not valid. If the organization already has addresses configured outside of Terraform, add them to your configuration, otherwise the next apply clears them.
* `operations_contact_alerts_enabled` - (Optional) Flag that indicates whether Atlas sends alerts for the organization operations contacts. Atlas disables them by default. Set to `true` to enable them. Removing the attribute from your configuration keeps the current value in Atlas.
* `custom_session_timeouts` - (Optional) Block that specifies the custom session timeout settings for the organization. Remove the block from your configuration, or set it to `null`, to clear both timeouts. See [Custom Session Timeouts](#custom-session-timeouts).
* `skip_default_alerts_settings` - (Optional) Flag that indicates whether to prevent Atlas from automatically creating organization-level alerts not explicitly managed through Terraform. Defaults to `true`.

~> **NOTE:** - If you create an organization with our Terraform provider version >=1.30.0, this field is set to `true` by default.<br> - If you have an existing organization created with our Terraform provider version <1.30.0, this field might be `false`, which is the [API default value](https://www.mongodb.com/docs/api/doc/atlas-admin-api-v2/operation/operation-createorganization). To prevent the creation of future default alerts, set this explicitly to `true`.

* `service_account` - (Optional) Block to create a Service Account instead of a Programmatic API Key when creating the organization. The API does not allow creating both in the same request. Mutually exclusive with `description` and `role_names`. This block can't be updated after creation. See [Service Account](#service-account).

### Migrate to operations_contacts

To replace the deprecated `operations_contact` attribute, move its value to `operations_contacts` in the same apply:

```terraform
resource "mongodbatlas_organization" "this" {
  # ...
  # operations_contact = "ops@example.com"  # Remove this line.
  operations_contacts = ["ops@example.com"]
}
```

If you keep `operations_contact`, Atlas continues to notify that address in addition to the addresses in `operations_contacts`.

### Custom Session Timeouts

* `absolute_session_timeout_in_seconds` - (Optional) Specifies the absolute session timeout duration in seconds. When set to `null`, the field's value is unset, and the default value of 43,200 seconds (12 hours) is applied. Accepted values range between a minimum of 3,600 seconds (1 hour) and a maximum of 43,200 seconds (12 hours).
* `idle_session_timeout_in_seconds` - (Optional) Specifies the idle session timeout duration in seconds. When set to `null`, the field's value is unset, and the default behavior depends on the context: no timeout for Atlas Commercial, and 600 seconds (10 minutes) for Atlas for Government. Accepted values start at a minimum of 300 seconds (5 minutes). For Atlas Commercial, the maximum value cannot exceed the configured absolute session timeout. For Atlas for Government, the maximum value is capped at 600 seconds (10 minutes).

### Service Account

* `name` - (Required) Human-readable name for the Service Account. The name is modifiable and does not have to be unique.
* `description` - (Required) Human readable description for the Service Account.
* `roles` - (Required) A list of organization-level roles for the Service Account.
* `secret_expires_after_hours` - (Required) The expiration time of the new Service Account secret, provided in hours. The minimum and maximum allowed expiration times are subject to change and are controlled by the organization's settings.

~> **WARNING:** Service Account secrets expire after the configured `secret_expires_after_hours` period. To avoid losing access to the Atlas Administration API, update your application with the new client secret before the current one expires. If all secrets expire without being replaced, you will lose access to the organization. For more information, see [Rotate Service Account Secrets](https://www.mongodb.com/docs/atlas/tutorial/rotate-service-account-secrets/).
* `client_id` - The Client ID of the Service Account.
* `created_at` - The date that the Service Account was created on. This parameter expresses its value in the ISO 8601 timestamp format in UTC.
* `secrets` - (Sensitive) A list of secrets associated with the specified Service Account. See [Secrets](#secrets).

### Secrets

* `created_at` - The date that the secret was created on. This parameter expresses its value in the ISO 8601 timestamp format in UTC.
* `expires_at` - The date for the expiration of the secret. This parameter expresses its value in the ISO 8601 timestamp format in UTC.
* `secret_id` - Unique 24-hexadecimal digit string that identifies the secret.
* `secret` - (Sensitive) The secret for the Service Account. It will be returned only the first time after creation.

~> **NOTE:** The whole `secrets` list is sensitive, so outputs that reference any attribute in it, including `expires_at` and `secret_id`, must set `sensitive = true`.

## Attributes Reference

In addition to all arguments above, the following attributes are exported:

* `org_id` - The organization id.
* `public_key` - Public API key value set for the specified organization API key. Stored in the Terraform state and used for subsequent resource operations. Only populated when no `service_account` block is defined.
* `private_key` - Private key returned for this organization API key. This key displays unredacted when first created and is stored in the Terraform state file. Used for subsequent resource operations. Only populated when no `service_account` block is defined.

## Import

You can import an existing organization using the organization ID, e.g.:

```
$ terraform import mongodbatlas_organization.this 5d09d6a59ccf6445652a444a
```

~> **IMPORTANT:** When importing an existing organization, you should **NOT** specify the creation-only attributes (`org_owner_id`, `description`, `role_names`, `federation_settings_id`, `service_account`) in your Terraform configuration.

See the [Guide: Importing MongoDB Atlas Organizations](../guides/importing-organization) for more information.

For more information about the `mongodbatlas_organization` resource see: [MongoDB Atlas Admin API Organization](https://www.mongodb.com/docs/api/doc/atlas-admin-api-v2/group/endpoint-organizations).
