package provider

import (
	"context"
	"log"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/metaschema"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-mux/tf5to6server"
	"github.com/hashicorp/terraform-plugin-mux/tf6muxserver"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/advancedcluster"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/alertconfiguration"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/apikeyprojectassignment"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/atlasuser"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/clouduserorgassignment"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/clouduserprojectassignment"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/clouduserteamassignment"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/controlplaneipaddresses"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/databaseuser"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/encryptionatrest"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/encryptionatrestprivateendpoint"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/flexcluster"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/flexrestorejob"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/flexsnapshot"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/mongodbemployeeaccessgrant"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/privatelinkendpoint"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/project"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/projectipaccesslist"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/projectipaddresses"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/projectserviceaccountaccesslistentry"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/pushbasedlogexport"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/resourcepolicy"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/searchdeployment"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/serviceaccountaccesslistentry"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/serviceaccountjwt"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/streamaccountdetails"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/streamconnection"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/streaminstance"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/streamprivatelinkendpoint"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/streamprocessor"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/streamworkspace"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/teamprojectassignment"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/aimodelapikey"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/aimodelorgapikey"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/aimodelorgratelimit"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/aimodelratelimit"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/cloudbackupcollectionrestorejob"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/cloudbackupcollectionrestorejobcollection"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/cloudbackupsnapshotdatabase"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/cloudbackupsnapshotdatabasecollection"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/alertconfigurationapi"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/clusteradaptivesettings"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/databaseuserapi"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/clusteroverloadsimulation"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/logintegration"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/mcpconfig"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/mcpconfigsecret"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/metricintegration"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/orgdelegationsettings"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/orglogintegration"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/orgmaintenancesettings"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/privatelinkendpointservicedatafederationonlinearchive"
	autogenprojectipaccesslist "github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/projectipaccesslist"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/projectmcpconfig"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/projectmcpconfigsecret"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/projectserviceaccount"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/projectserviceaccountsecret"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/serviceaccount"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/serviceaccountprojectassignment"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/serviceaccountsecret"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/streamconnectionfailover"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/serviceapi/streamworkspaceprivateendpoint"
	"github.com/mongodb/terraform-provider-mongodbatlas/version"
)

const (
	ProviderMetaUserAgentExtra     = "user_agent_extra"
	ProviderMetaUserAgentExtraDesc = "You can extend the user agent header for each request made by the provider to the Atlas Admin API. The Key Values will be formatted as {key}/{value}."
	ProviderMetaModuleName         = "module_name"
	ProviderMetaModuleNameDesc     = "The name of the module using the provider"
	ProviderMetaModuleVersion      = "module_version"
	ProviderMetaModuleVersionDesc  = "The version of the module using the provider"
)

type MongodbatlasProvider struct {
}

var _ provider.ProviderWithEphemeralResources = &MongodbatlasProvider{}

type tfModel struct {
	Region               types.String        `tfsdk:"region"`
	PrivateKey           types.String        `tfsdk:"private_key"`
	BaseURL              types.String        `tfsdk:"base_url"`
	RealmBaseURL         types.String        `tfsdk:"realm_base_url"`
	SecretName           types.String        `tfsdk:"secret_name"`
	PublicKey            types.String        `tfsdk:"public_key"`
	StsEndpoint          types.String        `tfsdk:"sts_endpoint"`
	AwsAccessKeyID       types.String        `tfsdk:"aws_access_key_id"`
	AwsSecretAccessKeyID types.String        `tfsdk:"aws_secret_access_key"`
	AwsSessionToken      types.String        `tfsdk:"aws_session_token"`
	ClientID             types.String        `tfsdk:"client_id"`
	ClientSecret         types.String        `tfsdk:"client_secret"`
	AccessToken          types.String        `tfsdk:"access_token"`
	AssumeRole           []tfAssumeRoleModel `tfsdk:"assume_role"`
	IsMongodbGovCloud    types.Bool          `tfsdk:"is_mongodbgov_cloud"`
}

type tfAssumeRoleModel struct {
	RoleARN types.String `tfsdk:"role_arn"`
}

func (p *MongodbatlasProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "mongodbatlas"
	resp.Version = version.ProviderVersion
}

func (p *MongodbatlasProvider) MetaSchema(ctx context.Context, req provider.MetaSchemaRequest, resp *provider.MetaSchemaResponse) {
	resp.Schema = metaschema.Schema{
		Attributes: map[string]metaschema.Attribute{
			ProviderMetaModuleName: metaschema.StringAttribute{
				Description: ProviderMetaModuleNameDesc,
				Optional:    true,
			},
			ProviderMetaModuleVersion: metaschema.StringAttribute{
				Description: ProviderMetaModuleVersionDesc,
				Optional:    true,
			},
			ProviderMetaUserAgentExtra: metaschema.MapAttribute{
				Description: ProviderMetaUserAgentExtraDesc,
				Optional:    true,
				ElementType: types.StringType,
			},
		},
	}
}

func (p *MongodbatlasProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Blocks: map[string]schema.Block{
			"assume_role": fwAssumeRoleSchema,
		},
		Attributes: map[string]schema.Attribute{
			"public_key": schema.StringAttribute{
				Optional:    true,
				Description: "MongoDB Atlas Programmatic Public Key",
			},
			"private_key": schema.StringAttribute{
				Optional:    true,
				Description: "MongoDB Atlas Programmatic Private Key",
				Sensitive:   true,
			},
			"base_url": schema.StringAttribute{
				Optional:    true,
				Description: "MongoDB Atlas Base URL",
			},
			"realm_base_url": schema.StringAttribute{
				Optional:    true,
				Description: "MongoDB Realm Base URL",
			},
			"is_mongodbgov_cloud": schema.BoolAttribute{
				Optional:    true,
				Description: "MongoDB Atlas Base URL default to gov",
			},
			"secret_name": schema.StringAttribute{
				Optional:    true,
				Description: "Name of secret stored in AWS Secret Manager.",
			},
			"region": schema.StringAttribute{
				Optional:    true,
				Description: "Region where secret is stored as part of AWS Secret Manager.",
			},
			"sts_endpoint": schema.StringAttribute{
				Optional:    true,
				Description: "AWS Security Token Service endpoint. Required for cross-AWS region or cross-AWS account secrets.",
			},
			"aws_access_key_id": schema.StringAttribute{
				Optional:    true,
				Description: "AWS API Access Key.",
			},
			"aws_secret_access_key": schema.StringAttribute{
				Optional:    true,
				Description: "AWS API Access Secret Key.",
			},
			"aws_session_token": schema.StringAttribute{
				Optional:    true,
				Description: "AWS Security Token Service provided session token.",
			},
			"client_id": schema.StringAttribute{
				Optional:    true,
				Description: "MongoDB Atlas Client ID for Service Account.",
			},
			"client_secret": schema.StringAttribute{
				Optional:    true,
				Description: "MongoDB Atlas Client Secret for Service Account.",
			},
			"access_token": schema.StringAttribute{
				Optional:    true,
				Description: "MongoDB Atlas Access Token for Service Account.",
			},
		},
	}
}

var fwAssumeRoleSchema = schema.ListNestedBlock{
	Validators: []validator.List{listvalidator.SizeAtMost(1)},
	NestedObject: schema.NestedBlockObject{
		Attributes: map[string]schema.Attribute{
			"role_arn": schema.StringAttribute{
				Optional:    true,
				Description: "Amazon Resource Name (ARN) of an IAM Role to assume prior to making API calls.",
			},
		},
	},
}

func (p *MongodbatlasProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	providerVars := getProviderVars(ctx, req, resp)
	if resp.Diagnostics.HasError() {
		return
	}
	envVars := config.NewEnvVars()
	c, err := config.GetCredentials(ctx, providerVars, envVars, getAWSCredentials)
	if err != nil {
		resp.Diagnostics.AddError("Error getting credentials for provider", err.Error())
		return
	}
	if c.Errors() != "" {
		resp.Diagnostics.AddError("Error getting credentials for provider", c.Errors())
		return
	}
	if c.Warnings() != "" {
		resp.Diagnostics.AddWarning("Warning getting credentials for provider", c.Warnings())
	}
	// Not part of c.Warnings() as that only sees the resolved credentials; this needs the pre-resolution provider/env inputs to detect values dropped on the AWS path.
	if w := config.AWSSecretsManagerIgnoredWarning(providerVars, envVars); w != "" {
		resp.Diagnostics.AddWarning("Configuration ignored when using AWS Secrets Manager", w)
	}
	client, err := config.NewClient(c, req.TerraformVersion)
	if err != nil {
		resp.Diagnostics.AddError("Error initializing provider", err.Error())
		return
	}
	resp.DataSourceData = client
	resp.ResourceData = client

	resp.EphemeralResourceData = &config.EphemeralResourceData{
		ClientID:         c.ClientID,
		ClientSecret:     c.ClientSecret,
		BaseURL:          c.BaseURL,
		TerraformVersion: req.TerraformVersion,
	}
}

func getProviderVars(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) *config.Vars {
	var data tfModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return nil
	}
	assumeRoleARN := ""
	if len(data.AssumeRole) > 0 {
		assumeRoleARN = data.AssumeRole[0].RoleARN.ValueString()
	}
	return &config.Vars{
		AccessToken:        data.AccessToken.ValueString(),
		ClientID:           data.ClientID.ValueString(),
		ClientSecret:       data.ClientSecret.ValueString(),
		PublicKey:          data.PublicKey.ValueString(),
		PrivateKey:         data.PrivateKey.ValueString(),
		BaseURL:            data.BaseURL.ValueString(),
		IsMongodbGovCloud:  data.IsMongodbGovCloud.ValueBool(),
		RealmBaseURL:       data.RealmBaseURL.ValueString(),
		AWSAssumeRoleARN:   assumeRoleARN,
		AWSSecretName:      data.SecretName.ValueString(),
		AWSRegion:          data.Region.ValueString(),
		AWSAccessKeyID:     data.AwsAccessKeyID.ValueString(),
		AWSSecretAccessKey: data.AwsSecretAccessKeyID.ValueString(),
		AWSSessionToken:    data.AwsSessionToken.ValueString(),
		AWSEndpoint:        data.StsEndpoint.ValueString(),
	}
}

func (p *MongodbatlasProvider) DataSources(context.Context) []func() datasource.DataSource {
	dataSources := []func() datasource.DataSource{
		project.DataSource,
		project.PluralDataSource,
		databaseuser.DataSource,
		databaseuser.PluralDataSource,
		alertconfiguration.DataSource,
		alertconfiguration.PluralDataSource,
		projectipaccesslist.DataSource,
		autogenprojectipaccesslist.PluralDataSource,
		atlasuser.DataSource,
		atlasuser.PluralDataSource,
		searchdeployment.DataSource,
		pushbasedlogexport.DataSource,
		streaminstance.DataSource,
		streaminstance.PluralDataSource,
		streamworkspace.DataSource,
		streamworkspace.PluralDataSource,
		streamconnection.DataSource,
		streamconnection.PluralDataSource,
		streamconnectionfailover.DataSource,
		streamconnectionfailover.PluralDataSource,
		streamworkspaceprivateendpoint.DataSource,
		streamworkspaceprivateendpoint.PluralDataSource,
		controlplaneipaddresses.DataSource,
		projectipaddresses.DataSource,
		streamprocessor.DataSource,
		streamprocessor.PluralDataSource,
		encryptionatrest.DataSource,
		encryptionatrestprivateendpoint.DataSource,
		encryptionatrestprivateendpoint.PluralDataSource,
		mongodbemployeeaccessgrant.DataSource,
		streamaccountdetails.DataSource,
		privatelinkendpoint.PluralDataSource,
		streamprivatelinkendpoint.DataSource,
		streamprivatelinkendpoint.PluralDataSource,
		flexcluster.DataSource,
		flexcluster.PluralDataSource,
		flexsnapshot.DataSource,
		flexsnapshot.PluralDataSource,
		flexrestorejob.DataSource,
		flexrestorejob.PluralDataSource,
		clusteradaptivesettings.DataSource,
		clusteroverloadsimulation.DataSource,
		resourcepolicy.DataSource,
		resourcepolicy.PluralDataSource,
		clouduserorgassignment.DataSource,
		clouduserprojectassignment.DataSource,
		clouduserteamassignment.DataSource,
		teamprojectassignment.DataSource,
		apikeyprojectassignment.DataSource,
		apikeyprojectassignment.PluralDataSource,
		advancedcluster.DataSource,
		advancedcluster.PluralDataSource,
		serviceaccount.DataSource,
		serviceaccount.PluralDataSource,
		serviceaccountsecret.DataSource,
		serviceaccountprojectassignment.DataSource,
		serviceaccountprojectassignment.PluralDataSource,
		serviceaccountaccesslistentry.DataSource,
		serviceaccountaccesslistentry.PluralDataSource,
		projectserviceaccount.DataSource,
		projectserviceaccount.PluralDataSource,
		projectserviceaccountsecret.DataSource,
		projectserviceaccountaccesslistentry.DataSource,
		projectserviceaccountaccesslistentry.PluralDataSource,
		logintegration.DataSource,
		logintegration.PluralDataSource,
		orglogintegration.DataSource,
		orglogintegration.PluralDataSource,
		orgmaintenancesettings.DataSource,
		metricintegration.DataSource,
		metricintegration.PluralDataSource,
		cloudbackupcollectionrestorejob.DataSource,
		cloudbackupcollectionrestorejob.PluralDataSource,
		cloudbackupcollectionrestorejobcollection.DataSource,
		cloudbackupcollectionrestorejobcollection.PluralDataSource,
		cloudbackupsnapshotdatabase.PluralDataSource,
		cloudbackupsnapshotdatabasecollection.PluralDataSource,
		privatelinkendpointservicedatafederationonlinearchive.DataSource,
		privatelinkendpointservicedatafederationonlinearchive.PluralDataSource,
		aimodelapikey.DataSource,
		aimodelapikey.PluralDataSource,
		aimodelorgapikey.DataSource,
		aimodelorgapikey.PluralDataSource,
		aimodelorgratelimit.DataSource,
		aimodelorgratelimit.PluralDataSource,
		aimodelratelimit.DataSource,
		aimodelratelimit.PluralDataSource,
		orgdelegationsettings.DataSource,
		mcpconfig.DataSource,
		mcpconfig.PluralDataSource,
		mcpconfigsecret.DataSource,
		mcpconfigsecret.PluralDataSource,
		projectmcpconfig.DataSource,
		projectmcpconfig.PluralDataSource,
		projectmcpconfigsecret.DataSource,
		projectmcpconfigsecret.PluralDataSource,
	}
	analyticsDataSources := []func() datasource.DataSource{}
	for _, dataSourceFunc := range dataSources {
		analyticsDataSources = append(analyticsDataSources, config.AnalyticsDataSourceFunc(dataSourceFunc()))
	}
	return analyticsDataSources
}

func (p *MongodbatlasProvider) Resources(context.Context) []func() resource.Resource {
	resources := []func() resource.Resource{
		metricintegration.Resource,
		cloudbackupcollectionrestorejob.Resource,
		project.Resource,
		logintegration.Resource,
		orglogintegration.Resource,
		orgmaintenancesettings.Resource,
		encryptionatrest.Resource,
		databaseuser.Resource,
		alertconfiguration.Resource,
		projectipaccesslist.Resource,
		searchdeployment.Resource,
		pushbasedlogexport.Resource,
		streaminstance.Resource,
		streamworkspace.Resource,
		streamconnection.Resource,
		streamconnectionfailover.Resource,
		streamworkspaceprivateendpoint.Resource,
		streamprocessor.Resource,
		encryptionatrestprivateendpoint.Resource,
		mongodbemployeeaccessgrant.Resource,
		streamprivatelinkendpoint.Resource,
		flexcluster.Resource,
		clusteradaptivesettings.Resource,
		clusteroverloadsimulation.Resource,
		resourcepolicy.Resource,
		clouduserorgassignment.Resource,
		apikeyprojectassignment.Resource,
		clouduserprojectassignment.Resource,
		teamprojectassignment.Resource,
		clouduserteamassignment.Resource,
		advancedcluster.Resource,
		serviceaccount.Resource,
		serviceaccountsecret.Resource,
		serviceaccountprojectassignment.Resource,
		serviceaccountaccesslistentry.Resource,
		projectserviceaccount.Resource,
		projectserviceaccountsecret.Resource,
		projectserviceaccountaccesslistentry.Resource,
		privatelinkendpointservicedatafederationonlinearchive.Resource,
		aimodelapikey.Resource,
		aimodelratelimit.Resource,
		orgdelegationsettings.Resource,
		mcpconfig.Resource,
		mcpconfigsecret.Resource,
		projectmcpconfig.Resource,
		projectmcpconfigsecret.Resource,
		// LOCAL EXPERIMENT ONLY (00_debug/85_wo_open_questions): Future resources, do not commit.
		databaseuserapi.Resource,
		alertconfigurationapi.Resource,
	}
	analyticsResources := []func() resource.Resource{}
	for _, resourceFunc := range resources {
		analyticsResources = append(analyticsResources, config.AnalyticsResourceFunc(resourceFunc()))
	}
	return analyticsResources
}

func (p *MongodbatlasProvider) EphemeralResources(context.Context) []func() ephemeral.EphemeralResource {
	ephemeralResources := []func() ephemeral.EphemeralResource{
		serviceaccountjwt.New,
	}
	ephemeralResourcesWithAnalytics := []func() ephemeral.EphemeralResource{}
	for _, ephemeralResourceFunc := range ephemeralResources {
		ephemeralResourcesWithAnalytics = append(ephemeralResourcesWithAnalytics, config.AnalyticsEphemeralResourceFunc(ephemeralResourceFunc()))
	}
	return ephemeralResourcesWithAnalytics
}

func NewFrameworkProvider() provider.Provider {
	return &MongodbatlasProvider{}
}

func MuxProviderFactory() func() tfprotov6.ProviderServer {
	v2Provider := NewSdkV2Provider()
	newProvider := NewFrameworkProvider()
	ctx := context.Background()
	upgradedSdkProvider, err := tf5to6server.UpgradeServer(ctx, v2Provider.GRPCProvider)
	if err != nil {
		log.Fatal(err)
	}
	muxServer, err := tf6muxserver.NewMuxServer(ctx,
		func() tfprotov6.ProviderServer { return upgradedSdkProvider },
		providerserver.NewProtocol6(newProvider),
	)
	if err != nil {
		log.Fatal(err)
	}
	return muxServer.ProviderServer
}
