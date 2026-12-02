package searchdeployment

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

func NewSearchDeploymentReq(ctx context.Context, searchDeploymentPlan *TFSearchDeploymentRSModel) admin.ApiSearchDeploymentRequest {
	var specs []TFSearchNodeSpecModel
	searchDeploymentPlan.Specs.ElementsAs(ctx, &specs, true)

	resultSpecs := make([]admin.ApiSearchDeploymentRequestSpec, len(specs))
	for i, spec := range specs {
		resultSpecs[i] = admin.ApiSearchDeploymentRequestSpec{
			InstanceSize: spec.InstanceSize.ValueString(),
			NodeCount:    new(int(spec.NodeCount.ValueInt64())),
		}
	}
	// autoScaling is sent only when the plan has a known value; on update UseStateForUnknown fills it from prior state, so a config without the block echoes what the API last returned.
	var autoScaling *admin.ApiSearchAutoScaling
	if !searchDeploymentPlan.AutoScaling.IsNull() && !searchDeploymentPlan.AutoScaling.IsUnknown() {
		var as TFAutoScalingModel
		searchDeploymentPlan.AutoScaling.As(ctx, &as, basetypes.ObjectAsOptions{})
		if !as.Compute.IsNull() && !as.Compute.IsUnknown() {
			var compute TFComputeAutoScalingModel
			as.Compute.As(ctx, &compute, basetypes.ObjectAsOptions{})
			autoScaling = &admin.ApiSearchAutoScaling{
				Compute: &admin.ApiSearchComputeAutoScaling{
					Enabled:          conversion.NilForUnknown(compute.Enabled, compute.Enabled.ValueBoolPointer()),
					MaxInstanceTier:  conversion.NilForUnknown(compute.MaxInstanceTier, compute.MaxInstanceTier.ValueStringPointer()),
					MinInstanceTier:  conversion.NilForUnknown(compute.MinInstanceTier, compute.MinInstanceTier.ValueStringPointer()),
					ScaleDownEnabled: conversion.NilForUnknown(compute.ScaleDownEnabled, compute.ScaleDownEnabled.ValueBoolPointer()),
				},
			}
		}
	}
	return admin.ApiSearchDeploymentRequest{
		Specs:       resultSpecs,
		AutoScaling: autoScaling,
	}
}

func NewTFSearchDeployment(ctx context.Context, clusterName string, deployResp *admin.ApiSearchDeploymentResponse, timeout *timeouts.Value, allowMultipleSpecs bool) (*TFSearchDeploymentRSModel, diag.Diagnostics) {
	result := TFSearchDeploymentRSModel{
		ID:                       types.StringPointerValue(deployResp.Id),
		ClusterName:              types.StringValue(clusterName),
		ProjectID:                types.StringPointerValue(deployResp.GroupId),
		StateName:                types.StringPointerValue(deployResp.StateName),
		EncryptionAtRestProvider: types.StringPointerValue(deployResp.EncryptionAtRestProvider),
	}

	if timeout != nil {
		result.Timeouts = *timeout
	}

	specs := deployResp.GetSpecs()
	if !allowMultipleSpecs && len(specs) > 1 {
		specs = specs[:1]
	}
	specsList, diagnostics := types.ListValueFrom(ctx, SpecObjectType, newTFSpecsModel(specs))
	if diagnostics.HasError() {
		return nil, diagnostics
	}
	result.Specs = specsList

	autoScaling, autoScalingDiags := newTFAutoScaling(ctx, deployResp.AutoScaling)
	if autoScalingDiags.HasError() {
		return nil, autoScalingDiags
	}
	result.AutoScaling = autoScaling

	effectiveSpecsList, effectiveDiags := types.ListValueFrom(ctx, EffectiveSpecObjectType, newTFEffectiveSpecsModel(deployResp.GetEffectiveSpecs()))
	if effectiveDiags.HasError() {
		return nil, effectiveDiags
	}
	result.EffectiveSpecs = effectiveSpecsList
	return &result, nil
}

func newTFSpecsModel(specs []admin.ApiSearchDeploymentSpec) []TFSearchNodeSpecModel {
	result := make([]TFSearchNodeSpecModel, len(specs))
	for i, v := range specs {
		result[i] = TFSearchNodeSpecModel{
			InstanceSize: types.StringValue(v.InstanceSize),
			NodeCount:    types.Int64Value(int64(v.NodeCount)),
		}
	}

	return result
}

// newTFAutoScaling maps exactly what the API returned: no block -> null, no compute -> null compute, no invented defaults.
func newTFAutoScaling(ctx context.Context, respAutoScaling *admin.ApiSearchAutoScaling) (types.Object, diag.Diagnostics) {
	if respAutoScaling == nil {
		return types.ObjectNull(AutoScalingObjectType.AttrTypes), nil
	}
	compute := types.ObjectNull(ComputeAutoScalingObjectType.AttrTypes)
	if respAutoScaling.Compute != nil {
		computeValue, diags := types.ObjectValueFrom(ctx, ComputeAutoScalingObjectType.AttrTypes, newTFComputeAutoScalingModel(respAutoScaling.Compute))
		if diags.HasError() {
			return types.Object{}, diags
		}
		compute = computeValue
	}
	return types.ObjectValueFrom(ctx, AutoScalingObjectType.AttrTypes, TFAutoScalingModel{Compute: compute})
}

func newTFComputeAutoScalingModel(compute *admin.ApiSearchComputeAutoScaling) TFComputeAutoScalingModel {
	return TFComputeAutoScalingModel{
		Enabled:          types.BoolPointerValue(compute.Enabled),
		MaxInstanceTier:  types.StringPointerValue(compute.MaxInstanceTier),
		MinInstanceTier:  types.StringPointerValue(compute.MinInstanceTier),
		ScaleDownEnabled: types.BoolPointerValue(compute.ScaleDownEnabled),
	}
}

func newTFEffectiveSpecsModel(specs []admin.ApiSearchDeploymentEffectiveSpec) []TFEffectiveSpecModel {
	result := make([]TFEffectiveSpecModel, len(specs))
	for i, v := range specs {
		result[i] = TFEffectiveSpecModel{
			CloudProvider: types.StringPointerValue(v.CloudProvider),
			InstanceSize:  types.StringPointerValue(v.InstanceSize),
			NodeCount:     types.Int64PointerValue(conversion.IntPtrToInt64Ptr(v.NodeCount)),
			RegionName:    types.StringPointerValue(v.RegionName),
			ShardID:       types.StringPointerValue(v.ShardId),
		}
	}
	return result
}
