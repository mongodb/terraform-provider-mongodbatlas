package privatelinkendpoint

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/cleanup"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/constant"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/deletenotfound"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/validate"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"

	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

const (
	errorPrivateLinkEndpointsCreate  = "error creating MongoDB Private Endpoints Connection: %s"
	errorPrivateLinkEndpointsRead    = "error reading MongoDB Private Endpoints Connection(%s): %s"
	errorPrivateLinkEndpointsUpdate  = "error updating MongoDB Private Endpoints Connection(%s): %s"
	errorPrivateLinkEndpointsDelete  = "error deleting MongoDB Private Endpoints Connection(%s): %s"
	ErrorPrivateLinkEndpointsSetting = "error setting `%s` for MongoDB Private Endpoints Connection(%s): %s"
	delayAndMinTimeout               = 5 * time.Second
)

func Resource() *schema.Resource {
	return &schema.Resource{
		CreateWithoutTimeout: resourceCreate,
		ReadWithoutTimeout:   resourceRead,
		UpdateWithoutTimeout: resourceUpdate,
		DeleteWithoutTimeout: resourceDelete,
		CustomizeDiff:        resourceCustomizeDiff,
		Importer: &schema.ResourceImporter{
			StateContext: resourceImport,
		},
		Schema: map[string]*schema.Schema{
			"project_id": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"provider_name": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringInSlice([]string{"AWS", "AZURE", "GCP"}, false),
			},
			"region": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"private_link_id": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"endpoint_service_name": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"error_message": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"interface_endpoints": {
				Type:     schema.TypeList,
				Computed: true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"private_endpoints": {
				Type:     schema.TypeList,
				Computed: true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"private_link_service_name": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"private_link_service_resource_id": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"status": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"endpoint_group_names": {
				Type:     schema.TypeList,
				Computed: true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"region_name": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"service_attachment_names": {
				Type:     schema.TypeList,
				Computed: true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"port_mapping_enabled": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Flag that indicates whether this resource uses GCP port-mapping. When `true`, it uses the port-mapped architecture. When `false` or unset, it uses the GCP legacy private endpoint architecture. Only applicable for GCP provider.",
			},
			"supported_remote_regions": {
				Type:        schema.TypeSet,
				Optional:    true,
				Description: "List of additional AWS regions that can connect to the endpoint service. Regions must be specified in Atlas format (e.g., `US_EAST_1`). Only applicable for AWS provider. The `region_name` is supported by default and must not be included.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"delete_on_create_timeout": { // Don't use Default: true to avoid unplanned changes when upgrading from previous versions.
				Type:        schema.TypeBool,
				Optional:    true,
				ForceNew:    true,
				Description: "Indicates whether to delete the resource being created if a timeout is reached when waiting for completion. When set to `true` and timeout occurs, it triggers the deletion and returns immediately without waiting for deletion to complete. When set to `false`, the timeout will not trigger resource deletion. If you suspect a transient error when the value is `true`, wait before retrying to allow resource deletion to finish. Default is `true`.",
			},
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(1 * time.Hour),
			Update: schema.DefaultTimeout(1 * time.Hour),
			Delete: schema.DefaultTimeout(1 * time.Hour),
		},
	}
}

func resourceCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	connV2 := meta.(*config.MongoDBClient).AtlasV2
	projectID := d.Get("project_id").(string)
	providerName := d.Get("provider_name").(string)
	region := d.Get("region").(string)

	request := &admin.CloudProviderEndpointServiceRequest{
		ProviderName: providerName,
		Region:       region,
	}

	if portMappingEnabled, ok := d.GetOk("port_mapping_enabled"); ok {
		request.PortMappingEnabled = new(portMappingEnabled.(bool))
		if request.GetPortMappingEnabled() && providerName != constant.GCP {
			return diag.FromErr(errors.New("port_mapping_enabled is only supported for GCP provider"))
		}
	}

	if v, ok := d.GetOk("supported_remote_regions"); ok {
		regions := conversion.ExpandStringList(v.(*schema.Set).List())
		request.SupportedRemoteRegions = &regions
	}

	privateEndpoint, _, err := connV2.PrivateEndpointServicesAPI.CreatePrivateEndpointService(ctx, projectID, request).Execute()
	if err != nil {
		return diag.FromErr(fmt.Errorf(errorPrivateLinkEndpointsCreate, err))
	}

	stateConf := waitStateChangeConfig(ctx, connV2, projectID, providerName, privateEndpoint.GetId(), d.Timeout(schema.TimeoutCreate))
	_, errWait := stateConf.WaitForStateContext(ctx)
	deleteOnCreateTimeout := true // default value when not set
	if v, ok := d.GetOkExists("delete_on_create_timeout"); ok {
		deleteOnCreateTimeout = v.(bool)
	}
	errWait = cleanup.HandleCreateTimeout(deleteOnCreateTimeout, errWait, func(ctxCleanup context.Context) error {
		_, errCleanup := connV2.PrivateEndpointServicesAPI.DeletePrivateEndpointService(ctxCleanup, projectID, providerName, privateEndpoint.GetId()).Execute()
		return errCleanup
	})
	if errWait != nil {
		return diag.FromErr(fmt.Errorf(errorPrivateLinkEndpointsCreate, errWait))
	}

	d.SetId(conversion.EncodeStateID(map[string]string{
		"private_link_id": privateEndpoint.GetId(),
		"project_id":      projectID,
		"provider_name":   providerName,
		"region":          region,
	}))

	return resourceRead(ctx, d, meta)
}

// resourceUpdate handles changes to supported_remote_regions. Most attributes use ForceNew so they
// never reach update, and port_mapping_enabled is blocked by CustomizeDiff. Only supported_remote_regions
// triggers an in-place update.
func resourceUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	if !d.HasChange("supported_remote_regions") {
		return resourceRead(ctx, d, meta)
	}
	connV2 := meta.(*config.MongoDBClient).AtlasV2
	ids := conversion.DecodeStateID(d.Id())
	privateLinkID := ids["private_link_id"]
	projectID := ids["project_id"]
	providerName := ids["provider_name"]
	regions := conversion.ExpandStringList(d.Get("supported_remote_regions").(*schema.Set).List())
	updateRequest := &admin.ApiAtlasModifyEndpointServiceRequest{
		CloudProvider:          providerName,
		SupportedRemoteRegions: &regions,
	}
	_, _, err := connV2.PrivateEndpointServicesAPI.UpdatePrivateEndpointService(ctx, projectID, privateLinkID, updateRequest).Execute()
	if err != nil {
		return diag.FromErr(fmt.Errorf(errorPrivateLinkEndpointsUpdate, privateLinkID, err))
	}

	stateConf := waitStateChangeConfig(ctx, connV2, projectID, providerName, privateLinkID, d.Timeout(schema.TimeoutUpdate))
	if _, err := stateConf.WaitForStateContext(ctx); err != nil {
		return diag.FromErr(fmt.Errorf(errorPrivateLinkEndpointsUpdate, privateLinkID, err))
	}

	if err := d.Set("supported_remote_regions", regions); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "supported_remote_regions", privateLinkID, err))
	}
	return resourceRead(ctx, d, meta)
}

func resourceCustomizeDiff(ctx context.Context, d *schema.ResourceDiff, meta any) error {
	if d.Id() != "" && d.HasChange("port_mapping_enabled") {
		return errors.New("`port_mapping_enabled` cannot be changed after resource creation")
	}
	return nil
}

func resourceRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	connV2 := meta.(*config.MongoDBClient).AtlasV2
	ids := conversion.DecodeStateID(d.Id())
	projectID := ids["project_id"]
	privateLinkID := ids["private_link_id"]
	providerName := ids["provider_name"]
	region := ids["region"]

	privateEndpoint, resp, err := connV2.PrivateEndpointServicesAPI.GetPrivateEndpointService(ctx, projectID, providerName, privateLinkID).Execute()
	if err != nil {
		if validate.StatusNotFound(resp) {
			d.SetId("")
			return nil
		}
		return diag.FromErr(fmt.Errorf(errorPrivateLinkEndpointsRead, privateLinkID, err))
	}

	if err := d.Set("private_link_id", privateEndpoint.GetId()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "private_link_id", privateLinkID, err))
	}

	if err := d.Set("endpoint_service_name", privateEndpoint.GetEndpointServiceName()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "endpoint_service_name", privateLinkID, err))
	}

	if err := d.Set("error_message", privateEndpoint.GetErrorMessage()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "error_message", privateLinkID, err))
	}

	if err := d.Set("interface_endpoints", privateEndpoint.GetInterfaceEndpoints()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "interface_endpoints", privateLinkID, err))
	}

	if err := d.Set("private_endpoints", privateEndpoint.GetPrivateEndpoints()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "interface_endpoints", privateLinkID, err))
	}

	if err := d.Set("private_link_service_name", privateEndpoint.GetPrivateLinkServiceName()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "interface_endpoints", privateLinkID, err))
	}

	if err := d.Set("private_link_service_resource_id", privateEndpoint.GetPrivateLinkServiceResourceId()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "interface_endpoints", privateLinkID, err))
	}

	if err := d.Set("status", privateEndpoint.GetStatus()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "status", privateLinkID, err))
	}

	if err := d.Set("provider_name", providerName); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "provider_name", privateLinkID, err))
	}

	if err := d.Set("region", region); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "region", privateLinkID, err))
	}

	if err := d.Set("endpoint_group_names", privateEndpoint.GetEndpointGroupNames()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "endpoint_group_names", privateLinkID, err))
	}

	if err := d.Set("region_name", privateEndpoint.GetRegionName()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "region_name", privateLinkID, err))
	}

	if err := d.Set("service_attachment_names", privateEndpoint.GetServiceAttachmentNames()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "service_attachment_names", privateLinkID, err))
	}

	if err := d.Set("port_mapping_enabled", privateEndpoint.GetPortMappingEnabled()); err != nil {
		return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "port_mapping_enabled", privateLinkID, err))
	}

	if regions := privateEndpoint.GetSupportedRemoteRegions(); len(regions) > 0 {
		if err := d.Set("supported_remote_regions", regions); err != nil {
			return diag.FromErr(fmt.Errorf(ErrorPrivateLinkEndpointsSetting, "supported_remote_regions", privateLinkID, err))
		}
	}

	if privateEndpoint.GetErrorMessage() != "" {
		return diag.FromErr(fmt.Errorf("privatelink endpoint is in a failed state: %s", privateEndpoint.GetErrorMessage()))
	}
	return nil
}

func resourceDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	connV2 := meta.(*config.MongoDBClient).AtlasV2
	ids := conversion.DecodeStateID(d.Id())
	privateLinkID := ids["private_link_id"]
	projectID := ids["project_id"]
	providerName := ids["provider_name"]

	httpResp, err := connV2.PrivateEndpointServicesAPI.DeletePrivateEndpointService(ctx, projectID, providerName, privateLinkID).Execute()
	if err != nil && !deletenotfound.IsNotFound(ctx, httpResp, err) {
		return diag.FromErr(fmt.Errorf(errorPrivateLinkEndpointsDelete, privateLinkID, err))
	}

	log.Println("[INFO] Waiting for MongoDB Private Endpoints Connection to be destroyed")

	stateConf := deleteStateChangeConfig(ctx, connV2, projectID, providerName, privateLinkID, d.Timeout(schema.TimeoutDelete))
	_, err = stateConf.WaitForStateContext(ctx)
	if err != nil {
		return diag.FromErr(fmt.Errorf(errorPrivateLinkEndpointsDelete, privateLinkID, err))
	}

	return nil
}

func resourceImport(ctx context.Context, d *schema.ResourceData, meta any) ([]*schema.ResourceData, error) {
	connV2 := meta.(*config.MongoDBClient).AtlasV2

	importID, err := SplitPrivateLinkEndpointImportID(d.Id())
	if err != nil {
		return nil, err
	}
	if importID.Legacy {
		log.Printf("[WARN] %s: %s", conversion.LegacyImportFormatWarningSummary, conversion.LegacyImportFormatWarningDetail("{project_id}-{private_link_id}-{provider_name}-{region}", "{project_id}/{private_link_id}/{provider_name}/{region}"))
	}
	projectID, privateLinkID, providerName, region := importID.ProjectID, importID.PrivateLinkID, importID.ProviderName, importID.Region

	privateEndpoint, _, err := connV2.PrivateEndpointServicesAPI.GetPrivateEndpointService(ctx, projectID, providerName, privateLinkID).Execute()
	if err != nil {
		return nil, fmt.Errorf("couldn't import peer %s in project %s with cloud provider name %s, error: %s", privateLinkID, projectID, providerName, err)
	}

	if err := d.Set("project_id", projectID); err != nil {
		log.Printf(ErrorPrivateLinkEndpointsSetting, "project_id", privateLinkID, err)
	}

	d.SetId(conversion.EncodeStateID(map[string]string{
		"private_link_id": privateEndpoint.GetId(),
		"project_id":      projectID,
		"provider_name":   providerName,
		"region":          region,
	}))

	return []*schema.ResourceData{d}, nil
}

type ImportID struct {
	ProjectID     string
	PrivateLinkID string
	ProviderName  string
	Region        string
	Legacy        bool
}

func SplitPrivateLinkEndpointImportID(id string) (ImportID, error) {
	if ok, parts := conversion.ImportSplitN(id, 4); ok {
		return ImportID{
			ProjectID:     parts[0],
			PrivateLinkID: parts[1],
			ProviderName:  parts[2],
			Region:        parts[3],
		}, nil
	}

	parts := strings.Split(id, "-")
	if len(parts) < 4 || len(parts) > 6 {
		return ImportID{}, errors.New("import format error: to import a MongoDB Private Endpoint, use the format {project_id}/{private_link_id}/{provider_name}/{region}, or the legacy format {project_id}-{private_link_id}-{provider_name}-{region}")
	}

	// The region may contain hyphens (for example us-east-1), so join the remaining parts.
	return ImportID{
		ProjectID:     parts[0],
		PrivateLinkID: parts[1],
		ProviderName:  parts[2],
		Region:        strings.Join(parts[3:], "-"),
		Legacy:        true,
	}, nil
}

func refreshFunc(ctx context.Context, client *admin.APIClient, projectID, providerName, privateLinkID string) retry.StateRefreshFunc {
	return func() (any, string, error) {
		p, resp, err := client.PrivateEndpointServicesAPI.GetPrivateEndpointService(ctx, projectID, providerName, privateLinkID).Execute()
		if err != nil {
			if validate.StatusNotFound(resp) {
				return "", "DELETED", nil
			}

			return nil, "REJECTED", err
		}

		status := ""
		if _, ok := p.GetStatusOk(); ok {
			status = p.GetStatus()
		}

		if status != "WAITING_FOR_USER" {
			return "", status, nil
		}

		return p, status, nil
	}
}

func waitStateChangeConfig(ctx context.Context, connV2 *admin.APIClient, projectID, providerName, privateLinkID string, timeout time.Duration) retry.StateChangeConf {
	return retry.StateChangeConf{
		Pending:    []string{"INITIATING", "DELETING"},
		Target:     []string{"WAITING_FOR_USER", "FAILED", "DELETED", "AVAILABLE"},
		Refresh:    refreshFunc(ctx, connV2, projectID, providerName, privateLinkID),
		Timeout:    timeout,
		MinTimeout: delayAndMinTimeout,
		Delay:      delayAndMinTimeout,
	}
}

func deleteStateChangeConfig(ctx context.Context, connV2 *admin.APIClient, projectID, providerName, privateLinkID string, timeout time.Duration) retry.StateChangeConf {
	return retry.StateChangeConf{
		Pending:    []string{"DELETING"},
		Target:     []string{"DELETED", "FAILED"},
		Refresh:    refreshFunc(ctx, connV2, projectID, providerName, privateLinkID),
		Timeout:    timeout,
		MinTimeout: delayAndMinTimeout,
		Delay:      delayAndMinTimeout,
	}
}
