package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var stringSetType = tftypes.Set{ElementType: tftypes.String}

// stepOperatorSet builds a known `step_operators` value from the given IDs.
func stepOperatorSet(ids ...tftypes.Value) tftypes.Value {
	return tftypes.NewValue(stringSetType, ids)
}

func validateStackConfig(
	t *testing.T,
	components map[string]tftypes.Value,
	stepOperators tftypes.Value,
) resource.ValidateConfigResponse {
	t.Helper()
	return validateStackConfigWithDefault(
		t, components, stepOperators, tftypes.NewValue(tftypes.String, nil),
	)
}

func validateStackConfigWithDefault(
	t *testing.T,
	components map[string]tftypes.Value,
	stepOperators tftypes.Value,
	defaultStepOperator tftypes.Value,
) resource.ValidateConfigResponse {
	t.Helper()
	ctx := context.Background()

	schemaResp := &resource.SchemaResponse{}
	(&StackResource{}).Schema(ctx, resource.SchemaRequest{}, schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", schemaResp.Diagnostics)
	}

	stringMap := tftypes.Map{ElementType: tftypes.String}

	raw := tftypes.NewValue(
		schemaResp.Schema.Type().TerraformType(ctx),
		map[string]tftypes.Value{
			"id":                    tftypes.NewValue(tftypes.String, nil),
			"name":                  tftypes.NewValue(tftypes.String, "stack"),
			"components":            tftypes.NewValue(stringMap, components),
			"step_operators":        stepOperators,
			"default_step_operator": defaultStepOperator,
			"labels":                tftypes.NewValue(stringMap, nil),
		},
	)

	req := resource.ValidateConfigRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: raw},
	}
	resp := resource.ValidateConfigResponse{}
	stackConfigValidator{}.ValidateResource(ctx, req, &resp)
	return resp
}

func requiredStackComponents() map[string]tftypes.Value {
	return map[string]tftypes.Value{
		"artifact_store": tftypes.NewValue(tftypes.String, "store-id"),
		"orchestrator":   tftypes.NewValue(tftypes.String, "orch-id"),
	}
}

func TestStackConfigValidator_AllowsMultipleStepOperators(t *testing.T) {
	resp := validateStackConfig(t, requiredStackComponents(), stepOperatorSet(
		tftypes.NewValue(tftypes.String, "step-op-1"),
		tftypes.NewValue(tftypes.String, "step-op-2"),
	))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestStackConfigValidator_RejectsStepOperatorInBothPlaces(t *testing.T) {
	components := requiredStackComponents()
	components["step_operator"] = tftypes.NewValue(tftypes.String, "step-op-1")

	resp := validateStackConfig(t, components, stepOperatorSet(
		tftypes.NewValue(tftypes.String, "step-op-2"),
	))
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error when step operators are set in both components and step_operators")
	}
}

func TestStackConfigValidator_AllowsNullStepOperatorPlaceholderWithSet(t *testing.T) {
	components := requiredStackComponents()
	components["step_operator"] = tftypes.NewValue(tftypes.String, nil)

	resp := validateStackConfig(t, components, stepOperatorSet(
		tftypes.NewValue(tftypes.String, "step-op-1"),
	))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestStackConfigValidator_RejectsEmptyStepOperatorID(t *testing.T) {
	resp := validateStackConfig(t, requiredStackComponents(), stepOperatorSet(
		tftypes.NewValue(tftypes.String, "  "),
	))
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for an empty step operator ID")
	}
}

func TestStackConfigValidator_RejectsInvalidStepOperatorEntries(t *testing.T) {
	tests := map[string]tftypes.Value{
		"null entry": stepOperatorSet(
			tftypes.NewValue(tftypes.String, nil),
		),
		"valid and null entry": stepOperatorSet(
			tftypes.NewValue(tftypes.String, "step-op-1"),
			tftypes.NewValue(tftypes.String, nil),
		),
		"surrounding whitespace": stepOperatorSet(
			tftypes.NewValue(tftypes.String, " step-op-1 "),
		),
		"empty string": stepOperatorSet(
			tftypes.NewValue(tftypes.String, ""),
		),
	}

	for name, stepOperators := range tests {
		t.Run(name, func(t *testing.T) {
			resp := validateStackConfig(t, requiredStackComponents(), stepOperators)
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected an error for an invalid step operator entry")
			}
		})
	}
}

func TestStackConfigValidator_AllowsUnknownStepOperatorEntry(t *testing.T) {
	resp := validateStackConfig(t, requiredStackComponents(), stepOperatorSet(
		tftypes.NewValue(tftypes.String, "step-op-1"),
		tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
	))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestStackConfigValidator_SkipsConflictCheckForUnknownComponentStepOperator(t *testing.T) {
	components := requiredStackComponents()
	components["step_operator"] = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)

	resp := validateStackConfig(t, components, stepOperatorSet(
		tftypes.NewValue(tftypes.String, "step-op-1"),
	))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestStackConfigValidator_SkipsConflictCheckForUnknownStepOperatorSet(t *testing.T) {
	components := requiredStackComponents()
	components["step_operator"] = tftypes.NewValue(tftypes.String, "step-op-1")

	resp := validateStackConfig(t, components, tftypes.NewValue(stringSetType, tftypes.UnknownValue))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestStackConfigValidator_DefaultStepOperator(t *testing.T) {
	str := func(v interface{}) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
	twoStepOperators := stepOperatorSet(str("step-op-1"), str("step-op-2"))
	nullSet := tftypes.NewValue(stringSetType, nil)
	unknownSet := tftypes.NewValue(stringSetType, tftypes.UnknownValue)

	tests := []struct {
		name                string
		components          map[string]tftypes.Value
		stepOperators       tftypes.Value
		defaultStepOperator tftypes.Value
		wantError           bool
	}{
		{"default in set", requiredStackComponents(), twoStepOperators, str("step-op-2"), false},
		{"default not in set", requiredStackComponents(), twoStepOperators, str("step-op-3"), true},
		{"default without step_operators", requiredStackComponents(), nullSet, str("step-op-1"), true},
		{"default with components.step_operator", map[string]tftypes.Value{
			"artifact_store": str("store-id"),
			"orchestrator":   str("orch-id"),
			"step_operator":  str("step-op-1"),
		}, nullSet, str("step-op-1"), true},
		{"empty default", requiredStackComponents(), twoStepOperators, str(""), true},
		{"whitespace-padded default", requiredStackComponents(), twoStepOperators, str(" step-op-1 "), true},
		{"unknown default", requiredStackComponents(), twoStepOperators, str(tftypes.UnknownValue), false},
		{"unknown step_operators", requiredStackComponents(), unknownSet, str("step-op-1"), false},
		{"unknown element in step_operators", requiredStackComponents(),
			stepOperatorSet(str("step-op-1"), str(tftypes.UnknownValue)), str("step-op-3"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := validateStackConfigWithDefault(t, tt.components, tt.stepOperators, tt.defaultStepOperator)
			if resp.Diagnostics.HasError() != tt.wantError {
				t.Fatalf("expected error=%v, got diagnostics %v", tt.wantError, resp.Diagnostics)
			}
		})
	}
}
