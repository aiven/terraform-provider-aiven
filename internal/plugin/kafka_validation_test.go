package plugin_test

import (
	"encoding/json"
	"maps"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/plugin"
)

// An invalid address must fail before Terraform deletes the previous subject,
// resets the global policy or removes a quota to replace it.
func TestKafkaReplacementAddress(t *testing.T) {
	server, err := providerserver.NewProtocol6WithError(plugin.New("test"))()
	require.NoError(t, err)

	for name, extra := range map[string]map[string]any{
		"aiven_kafka_schema":               {"subject_name": "orders/v1", "schema": `"string"`},
		"aiven_kafka_schema_configuration": {"compatibility_level": "FULL"},
		"aiven_kafka_quota":                {"client_id": "client/1", "consumer_byte_rate": 100},
	} {
		t.Run(name, func(t *testing.T) {
			config := map[string]any{"project": "test_project-2", "service_name": "Kafka-1"}
			maps.Copy(config, extra)
			validate := func(t *testing.T, fields map[string]any) []*tfprotov6.Diagnostic {
				t.Helper()
				data, err := json.Marshal(fields)
				require.NoError(t, err)
				resp, err := server.ValidateResourceConfig(t.Context(), &tfprotov6.ValidateResourceConfigRequest{
					TypeName: name, Config: &tfprotov6.DynamicValue{JSON: data},
				})
				require.NoError(t, err)
				return resp.Diagnostics
			}
			require.Empty(t, validate(t, config))
			invalid := map[string]string{"project": "bad name!", "service_name": "bad name!"}
			if name == "aiven_kafka_schema" {
				invalid["subject_name"] = ""
			}
			for key, value := range invalid {
				t.Run(key, func(t *testing.T) {
					fields := maps.Clone(config)
					fields[key] = value
					diags := validate(t, fields)
					require.Len(t, diags, 1)
					require.Equal(t, tfprotov6.DiagnosticSeverityError, diags[0].Severity)
					require.Contains(t, diags[0].Detail, key)
				})
			}
		})
	}
}
