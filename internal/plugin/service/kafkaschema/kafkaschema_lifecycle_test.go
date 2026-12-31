package kafkaschema_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"sync/atomic"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

const (
	lifecycleProject = "test-project"
	lifecycleSchema  = `{"type":"string"}`
)

// The registry holds one subject. Its literal name matters on import, and it survives
// a missing service response until the provider actually sends a subject DELETE.
type schemaLifecycleRegistry struct {
	client          *avngen.MockClient
	present         atomic.Bool
	missNextService atomic.Bool
}

func newSchemaLifecycleRegistry(t *testing.T, serviceName, subject string) *schemaLifecycleRegistry {
	t.Helper()
	r := &schemaLifecycleRegistry{client: avngen.NewMockClient(t)}
	api := r.client.EXPECT()
	protocore.SharedCache.ForgetService(lifecycleProject, serviceName)
	t.Cleanup(func() { protocore.SharedCache.ForgetService(lifecycleProject, serviceName) })
	missing := avngen.Error{Status: http.StatusNotFound}
	api.ServiceGet(mock.Anything, lifecycleProject, serviceName).RunAndReturn(
		func(context.Context, string, string, ...[2]string) (*service.ServiceGetOut, error) {
			if r.missNextService.Swap(false) {
				return nil, missing
			}
			return &service.ServiceGetOut{ServiceType: "kafka", State: service.ServiceStateTypeRunning, UserConfig: map[string]any{"schema_registry": true}}, nil
		})
	api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, lifecycleProject, serviceName, mock.Anything).RunAndReturn(
		func(_ context.Context, _, _, name string) ([]int, error) {
			if name != subject || !r.present.Load() {
				return nil, missing
			}
			return []int{1}, nil
		}).Maybe()
	api.ServiceSchemaRegistrySubjectVersionGet(mock.Anything, lifecycleProject, serviceName, subject, 1).RunAndReturn(
		func(context.Context, string, string, string, int) (*kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut, error) {
			if !r.present.Load() {
				return nil, missing
			}
			return &kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut{
				Id: 7, Version: 1, Subject: subject, SchemaType: kafkaschemaregistry.SchemaTypeAvro, Schema: lifecycleSchema,
			}, nil
		}).Maybe()
	api.ServiceSchemaRegistrySubjectConfigGet(mock.Anything, lifecycleProject, serviceName, subject, mock.Anything).Return("", missing).Maybe()
	api.ServiceSchemaRegistrySubjectDelete(mock.Anything, lifecycleProject, serviceName, subject, mock.Anything).
		Run(func(context.Context, string, string, string, ...[2]string) { r.present.Store(false) }).Return(nil).Maybe()
	return r
}

func lifecycleConfig(serviceName, subject, extra string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema" "orders" {
  project      = %q
  service_name = %q
  subject_name = %q
  schema       = %q
  %s
}
`, lifecycleProject, serviceName, subject, lifecycleSchema, extra)
}

func TestKafkaSchemaImportReturnedID(t *testing.T) {
	const serviceName, subject = "kafka-import", "orders%2Fv1"
	r := newSchemaLifecycleRegistry(t, serviceName, subject)
	r.client.EXPECT().ServiceSchemaRegistrySubjectVersionPost(mock.Anything, lifecycleProject, serviceName, subject, mock.Anything).
		Run(func(context.Context, string, string, string, *kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionPostIn) {
			r.present.Store(true)
		}).
		Return(7, nil).Once()
	config := lifecycleConfig(serviceName, subject, "")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"aiven": providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: r.client}),
		},
		PreventPostDestroyRefresh: true,
		Steps: []resource.TestStep{
			{Config: config},
			{
				ResourceName: "aiven_kafka_schema.orders", ImportState: true, ImportStateVerify: true,
				// Terraform imports the public ID from the previous step.
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					require.Len(t, states, 1)
					require.Equal(t, lifecycleProject+"/"+serviceName+"/orders%252Fv1", states[0].ID)
					require.Equal(t, subject, states[0].Attributes["subject_name"])
					return nil
				},
			},
		},
	})
}

func TestKafkaSchemaReplacementPlan(t *testing.T) {
	const source, subject = "kafka-source", "orders"
	const destination, occupied = "kafka-destination", "payments"
	r := newSchemaLifecycleRegistry(t, source, subject)
	api := r.client.EXPECT()
	api.ServiceSchemaRegistrySubjectVersionPost(mock.Anything, lifecycleProject, source, subject, mock.Anything).
		Run(func(context.Context, string, string, string, *kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionPostIn) {
			r.present.Store(true)
		}).Return(7, nil).Once()
	missing := avngen.Error{Status: http.StatusNotFound}
	api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, lifecycleProject, "missing-kafka", subject).Return(nil, missing).Maybe()
	api.ServiceSchemaRegistrySubjects(mock.Anything, lifecycleProject, "missing-kafka").Return(nil, missing).Maybe()
	api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, lifecycleProject, "disabled-kafka", subject).Return(nil, missing).Maybe()
	api.ServiceSchemaRegistrySubjects(mock.Anything, lifecycleProject, "disabled-kafka").Return(nil, avngen.Error{Status: http.StatusBadRequest}).Maybe()
	api.ServiceGet(mock.Anything, lifecycleProject, "disabled-kafka").Return(&service.ServiceGetOut{
		ServiceType: "kafka", State: service.ServiceStateTypeRunning, UserConfig: map[string]any{"schema_registry": false},
	}, nil).Maybe()
	api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, lifecycleProject, destination, subject).Return(nil, missing).Maybe()
	api.ServiceSchemaRegistrySubjects(mock.Anything, lifecycleProject, destination).Return([]string{occupied}, nil).Maybe()
	api.ServiceSchemaRegistrySubjects(mock.Anything, lifecycleProject, source).Return([]string{subject}, nil).Maybe()
	api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, lifecycleProject, destination, occupied).Return([]int{1}, nil).Maybe()
	api.ServiceSchemaRegistryCompatibility(mock.Anything, lifecycleProject, destination, occupied, 1, mock.Anything).
		Return(&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{IsCompatible: false}, nil).Maybe()
	// The destination rejects a schema accepted at the source.
	const destinationSchema = `{"type":"array","items":{"type":"string"}}`
	api.ServiceSchemaRegistryCompatibility(mock.Anything, lifecycleProject, destination, subject, 1,
		&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityIn{
			Schema: destinationSchema, SchemaType: kafkaschemaregistry.SchemaTypeJson,
		}).Return(nil, avngen.Error{Status: http.StatusUnprocessableEntity, Message: "schema rejected by destination"}).Once()
	const invalidJSON = `{"type":"strng"}`
	api.ServiceSchemaRegistryCompatibility(mock.Anything, lifecycleProject, source, subject, 1,
		&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityIn{
			Schema: invalidJSON, SchemaType: kafkaschemaregistry.SchemaTypeJson,
		}).Return(nil, avngen.Error{Status: http.StatusUnprocessableEntity}).Once()
	api.ServiceSchemaRegistryCompatibility(mock.Anything, lifecycleProject, source, subject, 1, mock.Anything).
		Return(&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{IsCompatible: true}, nil).Maybe()

	original := lifecycleConfig(source, subject, "")
	steps := make([]resource.TestStep, 0, 11)
	steps = append(steps,
		resource.TestStep{Config: original},
		// The destination service or registry may be created or enabled in the same apply.
		resource.TestStep{Config: lifecycleConfig("missing-kafka", subject, ""), PlanOnly: true, ExpectNonEmptyPlan: true},
		resource.TestStep{Config: lifecycleConfig("disabled-kafka", subject, ""), PlanOnly: true, ExpectNonEmptyPlan: true},
		resource.TestStep{
			Config: fmt.Sprintf(`
resource "aiven_kafka_schema" "orders" {
  project      = %q
  service_name = %q
  subject_name = %q
  schema_type  = "JSON"
  schema       = %q
}
`, lifecycleProject, destination, subject, destinationSchema),
			PlanOnly: true, ExpectError: regexp.MustCompile("schema rejected by destination"),
		},
		resource.TestStep{
			Config: fmt.Sprintf(`
resource "terraform_data" "destination" { input = "next" }
resource "aiven_kafka_schema" "orders" {
  project      = %q
  service_name = %q
  subject_name = terraform_data.destination.output
  schema_type  = "JSON"
  schema       = %q
}
`, lifecycleProject, source, invalidJSON),
			PlanOnly: true, ExpectError: regexp.MustCompile("unable to check schema validity"),
		},
	)
	for _, tc := range []struct{ service, subject, extra, diagnostic string }{
		// Terraform lifts ignore_changes when it plans the Create half of the replacement.
		{destination, occupied, "lifecycle { ignore_changes = [subject_name] }", `subject "payments".*not compatible`},
		{source, "orders v1", "", "invalid subject name"},
		{source, "orders?v1", "", "invalid subject name"},
		{source, "orders%2Fv1", "", "invalid subject name"},
		{source, "renamed", `references {
    name = "import"
    subject = "dependency"
    version = -1
  }`, "at least 0"},
	} {
		steps = append(steps, resource.TestStep{
			Config: lifecycleConfig(tc.service, tc.subject, tc.extra), PlanOnly: true, ExpectError: regexp.MustCompile(tc.diagnostic),
		})
	}
	steps = append(steps, resource.TestStep{Config: original, PlanOnly: true, PreConfig: func() {
		require.True(t, r.present.Load(), "the original subject must survive a rejected replacement")
	}})
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"aiven": providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: r.client}),
		},
		PreventPostDestroyRefresh: true,
		Steps:                     steps,
	})
}

func TestKafkaSchemaDestroyTransientParent404(t *testing.T) {
	const serviceName, subject = "kafka-destroy", "orders"
	const typeName = "aiven_kafka_schema"
	const id = lifecycleProject + "/" + serviceName + "/" + subject
	r := newSchemaLifecycleRegistry(t, serviceName, subject)
	r.present.Store(true)
	server := providerserver.NewProtocol6(&plugin.AivenProvider{GenClient: r.client})()
	ctx := t.Context()
	configured, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: &tfprotov6.DynamicValue{JSON: []byte("{}")}})
	require.NoError(t, err)
	require.Empty(t, configured.Diagnostics)
	imported, err := server.ImportResourceState(ctx, &tfprotov6.ImportResourceStateRequest{TypeName: typeName, ID: id})
	require.NoError(t, err)
	require.Empty(t, imported.Diagnostics)
	require.Len(t, imported.ImportedResources, 1)
	prior, err := server.ReadResource(ctx, &tfprotov6.ReadResourceRequest{TypeName: typeName, CurrentState: imported.ImportedResources[0].State})
	require.NoError(t, err)
	require.Empty(t, prior.Diagnostics)

	// Arm the single 404 only after refresh, at the destroy apply boundary.
	r.missNextService.Store(true)
	null := &tfprotov6.DynamicValue{JSON: []byte("null")}
	deleted, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName: typeName, PriorState: prior.NewState, PlannedPrivate: prior.Private, PlannedState: null, Config: null,
	})
	require.NoError(t, err)
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	state, err := deleted.NewState.Unmarshal(schemas.ResourceSchemas[typeName].ValueType())
	require.NoError(t, err)
	for _, diagnostic := range deleted.Diagnostics {
		if diagnostic.Severity == tfprotov6.DiagnosticSeverityError {
			require.False(t, r.missNextService.Load(), "destroy failed before the injected 404")
			var attrs map[string]tftypes.Value
			require.NoError(t, state.As(&attrs))
			var retainedID string
			require.NoError(t, attrs["id"].As(&retainedID))
			require.Equal(t, id, retainedID, "a failed destroy must leave the subject tracked")
			return
		}
	}
	require.False(t, r.present.Load(), "destroy reported success while the registry still contains the subject")
	require.True(t, state.IsNull())
}
