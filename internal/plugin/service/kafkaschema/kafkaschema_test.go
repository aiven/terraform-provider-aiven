package kafkaschema_test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

// TestAccAivenKafkaSchema_schema_registry_lifecycle tests the complete lifecycle of managing
// Kafka schemas when Schema Registry is enabled and disabled.
func TestAccAivenKafkaSchema_schema_registry_lifecycle(t *testing.T) {
	resourceName := "aiven_kafka_schema.foo"
	sName := acc.RandName("kafka-schema")

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                  func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories:  acc.TestProtoV6ProviderFactories,
		PreventPostDestroyRefresh: true,
		CheckDestroy:              testAccCheckAivenKafkaSchemaResourceDestroy,
		Steps: []resource.TestStep{
			{
				// create schema with schema registry enabled
				Config: testAccKafkaSchemaWithSchemaRegistryConfig(sName, true, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project", acc.ProjectName()),
					resource.TestCheckResourceAttr(resourceName, "service_name", sName),
					resource.TestCheckResourceAttr(resourceName, "subject_name", "kafka-schema-lifecycle"),
					resource.TestCheckResourceAttr(resourceName, "version", "1"),
				),
			},
			{
				// disable registry while keeping schema in config
				// provider should handle 403 error and remove schema from state
				Config:             testAccKafkaSchemaWithSchemaRegistryConfig(sName, false, true),
				ExpectNonEmptyPlan: true, // schema removed from state, plan will want to recreate it
			},
			{
				// re-enable registry, keep schema in config, schema should be recreated
				Config: testAccKafkaSchemaWithSchemaRegistryConfig(sName, true, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project", acc.ProjectName()),
					resource.TestCheckResourceAttr(resourceName, "service_name", sName),
					resource.TestCheckResourceAttr(resourceName, "subject_name", "kafka-schema-lifecycle"),
					resource.TestCheckResourceAttr(resourceName, "version", "1"),
				),
			},
			{
				// disable registry and remove schema resource simultaneously, provider should handle 403 error during deletion
				Config: testAccKafkaSchemaWithSchemaRegistryConfig(sName, false, false),
			},
			{
				// re-enable registry without schema resource
				// ensures service is in clean state after delete test
				Config: testAccKafkaSchemaWithSchemaRegistryConfig(sName, true, false),
			},
			{
				// add schema resource back
				// Note: Version is "2" because Schema Registry maintains version history;
				// the schema deleted in Step 4 was version 1, so recreating it assigns version 2
				Config: testAccKafkaSchemaWithSchemaRegistryConfig(sName, true, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project", acc.ProjectName()),
					resource.TestCheckResourceAttr(resourceName, "service_name", sName),
					resource.TestCheckResourceAttr(resourceName, "subject_name", "kafka-schema-lifecycle"),
					resource.TestCheckResourceAttr(resourceName, "version", "2"),
				),
			},
		},
	})
}

func TestAccAivenKafkaSchema_avroReferencesPlan(t *testing.T) {
	refSubject := acc.RandName("ref")
	depSubject := acc.RandName("dep")

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:             testAccKafkaSchemaAVROReferencesPlan(refSubject, depSubject),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccAivenKafkaSchema(t *testing.T) {
	projectName := acc.ProjectName()
	serviceName := acc.RandName("kafka")
	serviceIsReady := acc.CreateTestService(
		t,
		projectName,
		serviceName,
		acc.WithServiceType("kafka"),
		acc.WithPlan("startup-4"),
		acc.WithCloud("google-europe-west1"),
		acc.WithUserConfig(map[string]any{"schema_registry": true}),
	)

	t.Run("backward_compat", func(t *testing.T) {
		subjectName := acc.RandName("backward")
		resourceName := "aiven_kafka_schema.foo"
		datasourceName := "data.aiven_kafka_schema.schema"

		resource.ParallelTest(t, resource.TestCase{
			PreCheck: func() { acc.TestAccPreCheck(t) },
			Steps: acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
				PreConfig: func() { require.NoError(t, <-serviceIsReady) },
				TFConfig:  testAccKafkaSchemaBackwardCompatConfig(projectName, serviceName, subjectName),
				Checks: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project", projectName),
					resource.TestCheckResourceAttr(resourceName, "service_name", serviceName),
					resource.TestCheckResourceAttr(resourceName, "subject_name", subjectName),
					resource.TestCheckResourceAttr(resourceName, "version", "1"),
					resource.TestCheckResourceAttr(resourceName, "compatibility_level", "FORWARD"),
					resource.TestCheckResourceAttr(resourceName, "schema_type", "AVRO"),
					resource.TestCheckResourceAttr(datasourceName, "subject_name", subjectName),
					resource.TestCheckResourceAttr(datasourceName, "version", "1"),
				),
			}),
		})
	})

	t.Run("basic", func(t *testing.T) {
		resourceName := "aiven_kafka_schema.foo"
		subjectName := acc.RandName("basic")

		// This test can't run in Parallel
		resource.Test(t, resource.TestCase{
			PreCheck: func() {
				acc.TestAccPreCheck(t)
				require.NoError(t, <-serviceIsReady)
			},
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			CheckDestroy:             testAccCheckAivenKafkaSchemaResourceDestroy,
			Steps: []resource.TestStep{
				{
					Config: testAccKafkaSchemaResource(projectName, serviceName, subjectName),
					Check: resource.ComposeTestCheckFunc(
						testAccCheckAivenKafkaSchemaAttributes("data.aiven_kafka_schema.schema"),
						resource.TestCheckResourceAttr(resourceName, "project", projectName),
						resource.TestCheckResourceAttr(resourceName, "service_name", serviceName),
						resource.TestCheckResourceAttr(resourceName, "subject_name", subjectName),
						resource.TestCheckResourceAttr(resourceName, "version", "1"),
						resource.TestCheckResourceAttr(resourceName, "schema_type", "AVRO"),
					),
				},
				{
					Config: testAccKafkaSchemaResourceGoodUpdate(projectName, serviceName, subjectName),
					Check: resource.ComposeTestCheckFunc(
						testAccCheckAivenKafkaSchemaAttributes("data.aiven_kafka_schema.schema"),
						resource.TestCheckResourceAttr(resourceName, "project", projectName),
						resource.TestCheckResourceAttr(resourceName, "service_name", serviceName),
						resource.TestCheckResourceAttr(resourceName, "subject_name", subjectName),
						resource.TestCheckResourceAttr(resourceName, "version", "2"),
						resource.TestCheckResourceAttr(resourceName, "schema_type", "AVRO"),
					),
				},
				{
					Config: testAccKafkaSchemaResource(projectName, serviceName, subjectName),
					Check: resource.ComposeTestCheckFunc(
						testAccCheckAivenKafkaSchemaAttributes("data.aiven_kafka_schema.schema"),
						resource.TestCheckResourceAttr(resourceName, "version", "1"),
						resource.TestCheckResourceAttr(resourceName, "schema_type", "AVRO"),
					),
				},
				{
					Config: testAccKafkaSchemaResourceInvalidUpdate(projectName, serviceName, subjectName),
					ExpectError: regexp.MustCompile(fmt.Sprintf(
						`subject\s+"%s":\s+schema\s+is\s+not\s+compatible\s+with\s+previous\s+version\s+\d+`,
						regexp.QuoteMeta(subjectName),
					)),
				},
			},
		})
	})

	// checks that compatibility_level doesn't appear in plan after KafkaSchema import
	t.Run("import_compatibility_level", func(t *testing.T) {
		resourceName := "aiven_kafka_schema.schema"
		subjectName := acc.RandName("import")

		resource.ParallelTest(t, resource.TestCase{
			PreCheck: func() {
				acc.TestAccPreCheck(t)
				require.NoError(t, <-serviceIsReady)
			},
			ProtoV6ProviderFactories:  acc.TestProtoV6ProviderFactories,
			CheckDestroy:              testAccCheckAivenKafkaSchemaResourceDestroy,
			PreventPostDestroyRefresh: true,
			Steps: []resource.TestStep{
				{
					Config: testAccKafkaSchemaImportCompatibilityLevel(projectName, serviceName, subjectName),
				},
				{
					ResourceName:       resourceName,
					ExpectNonEmptyPlan: false, // compatibility_level doesn't appear in plan
					ImportState:        true,
					ImportStateIdFunc: func(s *terraform.State) (string, error) {
						rs, ok := s.RootModule().Resources[resourceName]
						if !ok {
							return "", fmt.Errorf("expected resource %q to be present in the state", resourceName)
						}

						v := rs.Primary.Attributes["compatibility_level"]
						if v != "FULL_TRANSITIVE" {
							return "", fmt.Errorf(`expected resource %q to have compatibility_level = "FULL_TRANSITIVE", got %q`, resourceName, v)
						}
						return rs.Primary.ID, nil
					},
				},
			},
		})
	})

	// test for JSON and Protobuf schema Kafka Schema resource
	t.Run("json_protobuf_basic", func(t *testing.T) {
		resourceName := "aiven_kafka_schema.foo"
		resourceName2 := "aiven_kafka_schema.bar"
		fooSubject := acc.RandName("json")
		barSubject := acc.RandName("protobuf")
		config := testAccKafkaSchemaJSONProtobufResource(projectName, serviceName, fooSubject, barSubject)

		// This test can't run in parallel
		resource.Test(t, resource.TestCase{
			PreCheck: func() {
				acc.TestAccPreCheck(t)
				require.NoError(t, <-serviceIsReady)
			},
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			CheckDestroy:             testAccCheckAivenKafkaSchemaResourceDestroy,
			Steps: []resource.TestStep{
				{
					Config: config,
					Check: resource.ComposeTestCheckFunc(
						testAccCheckAivenKafkaSchemaAttributes("data.aiven_kafka_schema.schema"),
						testAccCheckAivenKafkaSchemaAttributes("data.aiven_kafka_schema.schema2"),
						resource.TestCheckResourceAttr(resourceName, "project", projectName),
						resource.TestCheckResourceAttr(resourceName, "service_name", serviceName),
						resource.TestCheckResourceAttr(resourceName, "subject_name", fooSubject),
						resource.TestCheckResourceAttr(resourceName, "version", "1"),
						resource.TestCheckResourceAttr(resourceName, "schema_type", "JSON"),
						resource.TestCheckResourceAttr(resourceName2, "project", projectName),
						resource.TestCheckResourceAttr(resourceName2, "service_name", serviceName),
						resource.TestCheckResourceAttr(resourceName2, "subject_name", barSubject),
						resource.TestCheckResourceAttr(resourceName2, "version", "1"),
						resource.TestCheckResourceAttr(resourceName2, "schema_type", "PROTOBUF"),
					),
				},
				{
					// SDKv2 never read the type, so its configs may omit it, e.g., after an import.
					Config:   strings.Replace(config, `schema_type  = "PROTOBUF"`, "", 1),
					PlanOnly: true,
				},
				{
					// An omitted type keeps the state, so a schema change doesn't replace the resource.
					Config: strings.NewReplacer(
						`schema_type  = "PROTOBUF"`, "",
						"// Optional name: string name = 6;", "// Optional name:\n      string name = 6;",
					).Replace(config),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceName2, plancheck.ResourceActionUpdate),
						},
					},
					Check: resource.ComposeTestCheckFunc(
						resource.TestMatchResourceAttr("data.aiven_kafka_schema.schema2", "schema", regexp.MustCompile(`(?m)^\s*string\s+name\s*=\s*6;`)),
						resource.TestCheckResourceAttr("data.aiven_kafka_schema.schema2", "version", "2"),
						resource.TestCheckResourceAttr(resourceName2, "schema_type", "PROTOBUF"),
						resource.TestCheckResourceAttr(resourceName2, "version", "2"),
					),
				},
			},
		})
	})

	testSteps := func(t *testing.T, steps ...resource.TestStep) {
		t.Helper()
		resource.ParallelTest(t, resource.TestCase{
			PreCheck: func() {
				acc.TestAccPreCheck(t)
				require.NoError(t, <-serviceIsReady)
			},
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			Steps:                    steps,
		})
	}
	schemaBlock := func(name, subject, schema, attributes string) string {
		return fmt.Sprintf(`
resource "aiven_kafka_schema" %q {
  project      = %q
  service_name = %q
  subject_name = %q
  schema       = %q
  %s
}
`, name, projectName, serviceName, subject, schema, attributes)
	}
	checkVersions := func(t *testing.T, subject string, expected ...int) {
		t.Helper()
		client, err := acc.GetTestGenAivenClient()
		require.NoError(t, err)
		versions, err := client.ServiceSchemaRegistrySubjectVersionsGet(t.Context(), projectName, serviceName, subject)
		require.NoError(t, err)
		require.ElementsMatch(t, expected, versions, "versions of %s", subject)
	}

	t.Run("replacement_invalid_json", func(t *testing.T) {
		source, ref := acc.RandName("source"), acc.RandName("ref")
		reference := schemaBlock("ref", ref, `{"type":"record","name":"Ref","fields":[]}`, "")
		const attrs = `compatibility_level = "NONE"
  depends_on = [aiven_kafka_schema.ref]`
		// A reference in an older version makes deletion of this subject permanent.
		first := reference + schemaBlock("source", source, `{"type":"record","name":"Original","fields":[{"name":"ref","type":"Ref"}]}`, attrs+`
  references {
    name    = "Ref"
    subject = aiven_kafka_schema.ref.subject_name
    version = aiven_kafka_schema.ref.version
  }`)
		current := reference + schemaBlock("source", source, `{"type":"string"}`, attrs)
		const badJSON = `{"type":"strng"}`
		invalid := reference + schemaBlock("source", source, badJSON, attrs+"\n  schema_type = \"JSON\"")
		const computed = `
resource "terraform_data" "input" {
  input = "resolved-at-apply"
}
`
		unknownName := strings.Replace(invalid, fmt.Sprintf("subject_name = %q", source), "subject_name = terraform_data.input.output", 1) + computed
		unknownSchema := strings.Replace(invalid, fmt.Sprintf("%q", badJSON), "terraform_data.input.output", 1) + computed
		invalidSchema := regexp.MustCompile(`(?i)(invalid.*schema|schema.*(invalid|validity|validation))`)
		testSteps(t,
			resource.TestStep{Config: first, Check: resource.TestCheckResourceAttr("aiven_kafka_schema.source", "version", "1")},
			resource.TestStep{Config: current, Check: resource.TestCheckResourceAttr("aiven_kafka_schema.source", "version", "2")},
			resource.TestStep{Config: invalid, PlanOnly: true, ExpectError: invalidSchema},
			resource.TestStep{Config: unknownName, PlanOnly: true, ExpectError: regexp.MustCompile("subject_name must be known")},
			resource.TestStep{Config: unknownSchema, PlanOnly: true, ExpectError: regexp.MustCompile("schema must be known")},
			resource.TestStep{
				Config: reference + schemaBlock("source", source+"-renamed", "", attrs), PlanOnly: true,
				ExpectError: regexp.MustCompile("schema validation error"),
			},
			resource.TestStep{Config: current, PlanOnly: true, PreConfig: func() { checkVersions(t, source, 1, 2) }},
		)
	})

	t.Run("replacement_occupied_subject", func(t *testing.T) {
		source, target := acc.RandName("source"), acc.RandName("target")
		const policy = `compatibility_level = "BACKWARD"`
		destination := schemaBlock("target", target, `{"type":"int"}`, policy)
		config := func(subject string) string {
			return destination + schemaBlock("source", subject, `{"type":"string"}`, policy)
		}
		testSteps(t,
			resource.TestStep{Config: config(source)},
			resource.TestStep{
				Config:   destination + schemaBlock("source", source, `{"type":"object"}`, policy+"\n  schema_type = \"JSON\""),
				PlanOnly: true, ExpectError: regexp.MustCompile(`(?i)(not compatible|incompatible)`),
			},
			resource.TestStep{
				Config: config(target), PlanOnly: true, ExpectNonEmptyPlan: true,
				ExpectError: regexp.MustCompile(`(?i)(not compatible|incompatible)`),
			},
			resource.TestStep{Config: config(source), PlanOnly: true, PreConfig: func() {
				checkVersions(t, source, 1)
				checkVersions(t, target, 1)
			}},
			resource.TestStep{Config: config(source + "-free"), Check: resource.TestCheckResourceAttr("aiven_kafka_schema.source", "version", "1")},
		)
	})

	t.Run("first_dynamic_reference", func(t *testing.T) {
		source, ref := acc.RandName("source"), acc.RandName("ref")
		reference := schemaBlock("ref", ref, `{"type":"record","name":"Ref","fields":[]}`, "")
		config := func(attributes string) string {
			return reference + schemaBlock("source", source, `{"type":"record","name":"Order","fields":[]}`, attributes)
		}
		const addr = "aiven_kafka_schema.source"
		const dynamicRef = `dynamic "references" {
    for_each = toset(terraform_data.names.output)
    content {
      name    = "Ref"
      subject = references.value
      version = aiven_kafka_schema.ref.version
    }
  }`
		testSteps(t,
			resource.TestStep{Config: config(""), Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(addr, "version", "1"),
				resource.TestCheckResourceAttr(addr, "references.#", "0"),
			)},
			resource.TestStep{
				Config: config(dynamicRef) + `
resource "terraform_data" "names" { input = [aiven_kafka_schema.ref.subject_name] }
`,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectUnknownValue(addr, tfjsonpath.New("version")),
				}},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "version", "2"),
					resource.TestCheckTypeSetElemNestedAttrs(addr, "references.*", map[string]string{
						"name": "Ref", "subject": ref, "version": "1",
					}),
				),
			},
		)
	})

	t.Run("references", func(t *testing.T) {
		resourceName := "aiven_kafka_schema.dep"
		avroResourceName := "aiven_kafka_schema.avro_dep"
		dataSourceName := "data.aiven_kafka_schema.dep"
		refSubject := acc.RandName("ref") + ".proto"
		depSubject := acc.RandName("dep")
		avroRefSubject := acc.RandName("ref")
		avroDepSubject := acc.RandName("dep")

		resource.ParallelTest(t, resource.TestCase{
			PreCheck: func() {
				acc.TestAccPreCheck(t)
				require.NoError(t, <-serviceIsReady)
			},
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			CheckDestroy:             testAccCheckAivenKafkaSchemaResourceDestroy,
			Steps: []resource.TestStep{
				{
					Config: testAccKafkaSchemaReferencesResource(projectName, serviceName, refSubject, depSubject),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(resourceName, "project", projectName),
						resource.TestCheckResourceAttr(resourceName, "service_name", serviceName),
						resource.TestCheckResourceAttr(resourceName, "subject_name", depSubject),
						resource.TestCheckResourceAttr(resourceName, "version", "1"),
						resource.TestCheckResourceAttr(resourceName, "schema_type", "PROTOBUF"),
						resource.TestCheckTypeSetElemNestedAttrs(resourceName, "references.*", map[string]string{
							"name":    refSubject,
							"subject": refSubject,
							"version": "1",
						}),
						resource.TestCheckTypeSetElemNestedAttrs(dataSourceName, "references.*", map[string]string{
							"name":    refSubject,
							"subject": refSubject,
							"version": "1",
						}),
					),
				},
				{
					Config:             testAccKafkaSchemaReferencesResource(projectName, serviceName, refSubject, depSubject),
					ExpectNonEmptyPlan: false,
				},
				{
					Config: testAccKafkaSchemaAVROReferencesResource(projectName, serviceName, avroRefSubject, avroDepSubject),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(avroResourceName, "project", projectName),
						resource.TestCheckResourceAttr(avroResourceName, "service_name", serviceName),
						resource.TestCheckResourceAttr(avroResourceName, "subject_name", avroDepSubject),
						resource.TestCheckResourceAttr(avroResourceName, "version", "1"),
						resource.TestCheckResourceAttr(avroResourceName, "schema_type", "AVRO"),
					),
				},
				{
					Config: testAccKafkaSchemaAVROReferencesCompatibleResource(projectName, serviceName, avroRefSubject, avroDepSubject),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(avroResourceName, "version", "2"),
						resource.TestCheckResourceAttr(avroResourceName, "schema_type", "AVRO"),
					),
				},
				// Schemas with references skip compatibility checks in CustomizeDiff, so an
				// incompatible change still produces a non-empty plan instead of a plan error.
				{
					Config:             testAccKafkaSchemaAVROReferencesIncompatibleResource(projectName, serviceName, avroRefSubject, avroDepSubject),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
				},
				{
					Config:      testAccKafkaSchemaAVROReferencesIncompatibleResource(projectName, serviceName, avroRefSubject, avroDepSubject),
					ExpectError: regexp.MustCompile(`Incompatible\s+schema,\s+compatibility_mode=BACKWARD\.\s+Incompatibilities:\s+reader\s+type:\s+string\s+not\s+compatible\s+with\s+writer\s+type:\s+int`),
				},
			},
		})
	})

	t.Run("historical_references_destroy", func(t *testing.T) {
		resourceName := "aiven_kafka_schema.dep"
		refSubject := acc.RandName("ref") + ".proto"
		depSubject := acc.RandName("dep")

		resource.ParallelTest(t, resource.TestCase{
			PreCheck: func() {
				acc.TestAccPreCheck(t)
				require.NoError(t, <-serviceIsReady)
			},
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			CheckDestroy:             testAccCheckAivenKafkaSchemaReferencesDestroy(projectName, serviceName, refSubject),
			Steps: []resource.TestStep{
				{
					Config: testAccKafkaSchemaReferencesResource(projectName, serviceName, refSubject, depSubject),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(resourceName, "version", "1"),
						resource.TestCheckResourceAttr(resourceName, "schema_type", "PROTOBUF"),
						resource.TestCheckTypeSetElemNestedAttrs(resourceName, "references.*", map[string]string{
							"name":    refSubject,
							"subject": refSubject,
							"version": "1",
						}),
					),
				},
				{
					Config: testAccKafkaSchemaReferencesRemovedResource(projectName, serviceName, refSubject, depSubject),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(resourceName, "version", "2"),
						resource.TestCheckResourceAttr(resourceName, "references.#", "0"),
					),
				},
			},
		})
	})
}

func testAccKafkaSchemaAVROReferencesPlan(refSubject, depSubject string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema" "dep" {
  project      = %[1]q
  service_name = "kafka-schema-references-plan"
  subject_name = %[3]q
  schema_type  = "AVRO"

  references {
    name    = "io.aiven.RefRecord"
    subject = %[2]q
    version = 1
  }

  schema = <<EOT
    {
      "type": "record",
      "name": "DepRecord",
      "namespace": "io.aiven",
      "fields": [
        {
          "name": "ref",
          "type": "io.aiven.RefRecord"
        }
      ]
    }
  EOT
}
`, acc.ProjectName(), refSubject, depSubject)
}

func testAccKafkaSchemaAVROReferencesResource(projectName, serviceName, refSubject, depSubject string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema_configuration" "foo" {
  project             = %[1]q
  service_name        = %[2]q
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "avro_ref" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[3]q
  schema_type  = "AVRO"

  schema = <<EOT
    {
      "type": "record",
      "name": "RefRecord",
      "namespace": "io.aiven",
      "fields": [
        {
          "name": "id",
          "type": "string"
        }
      ]
    }
  EOT
}

resource "aiven_kafka_schema" "avro_dep" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[4]q
  schema_type  = "AVRO"

  references {
    name    = "io.aiven.RefRecord"
    subject = aiven_kafka_schema.avro_ref.subject_name
    version = aiven_kafka_schema.avro_ref.version
  }

  schema = <<EOT
    {
      "type": "record",
      "name": "DepRecord",
      "namespace": "io.aiven",
      "fields": [
        {
          "name": "value",
          "type": "int",
          "default": 0
        },
        {
          "name": "ref",
          "type": "io.aiven.RefRecord"
        }
      ]
    }
  EOT
}`, projectName, serviceName, refSubject, depSubject)
}

func testAccKafkaSchemaAVROReferencesCompatibleResource(projectName, serviceName, refSubject, depSubject string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema_configuration" "foo" {
  project             = %[1]q
  service_name        = %[2]q
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "avro_ref" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[3]q
  schema_type  = "AVRO"

  schema = <<EOT
    {
      "type": "record",
      "name": "RefRecord",
      "namespace": "io.aiven",
      "fields": [
        {
          "name": "id",
          "type": "string"
        }
      ]
    }
  EOT
}

resource "aiven_kafka_schema" "avro_dep" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[4]q
  schema_type  = "AVRO"

  references {
    name    = "io.aiven.RefRecord"
    subject = aiven_kafka_schema.avro_ref.subject_name
    version = aiven_kafka_schema.avro_ref.version
  }

  schema = <<EOT
    {
      "type": "record",
      "name": "DepRecord",
      "namespace": "io.aiven",
      "fields": [
        {
          "name": "value",
          "type": "int",
          "default": 0
        },
        {
          "name": "ref",
          "type": "io.aiven.RefRecord"
        },
        {
          "name": "note",
          "type": "string",
          "default": "ok"
        }
      ]
    }
  EOT
}`, projectName, serviceName, refSubject, depSubject)
}

func testAccKafkaSchemaAVROReferencesIncompatibleResource(projectName, serviceName, refSubject, depSubject string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema_configuration" "foo" {
  project             = %[1]q
  service_name        = %[2]q
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "avro_ref" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[3]q
  schema_type  = "AVRO"

  schema = <<EOT
    {
      "type": "record",
      "name": "RefRecord",
      "namespace": "io.aiven",
      "fields": [
        {
          "name": "id",
          "type": "string"
        }
      ]
    }
  EOT
}

resource "aiven_kafka_schema" "avro_dep" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[4]q
  schema_type  = "AVRO"

  references {
    name    = "io.aiven.RefRecord"
    subject = aiven_kafka_schema.avro_ref.subject_name
    version = aiven_kafka_schema.avro_ref.version
  }

  schema = <<EOT
    {
      "type": "record",
      "name": "DepRecord",
      "namespace": "io.aiven",
      "fields": [
        {
          "name": "value",
          "type": "string",
          "default": "not-compatible"
        },
        {
          "name": "ref",
          "type": "io.aiven.RefRecord"
        }
      ]
    }
  EOT
}`, projectName, serviceName, refSubject, depSubject)
}

func testAccKafkaSchemaReferencesResource(projectName, serviceName, refSubject, depSubject string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema_configuration" "foo" {
  project             = %[1]q
  service_name        = %[2]q
  compatibility_level = "NONE"
}

resource "aiven_kafka_schema" "ref" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[3]q
  schema_type  = "PROTOBUF"

  schema = <<EOT
syntax = "proto3";

message OtherRecord {
  int32 other_id = 1;
}
EOT
}

resource "aiven_kafka_schema" "dep" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[4]q
  schema_type  = "PROTOBUF"

  references {
    name    = %[3]q
    subject = aiven_kafka_schema.ref.subject_name
    version = aiven_kafka_schema.ref.version
  }

  schema = <<EOT
syntax = "proto3";
import %[3]q;

message MyRecord {
  string f1 = 1;
  OtherRecord f2 = 2;
}
EOT
}

data "aiven_kafka_schema" "dep" {
  project      = aiven_kafka_schema.dep.project
  service_name = aiven_kafka_schema.dep.service_name
  subject_name = aiven_kafka_schema.dep.subject_name
}`, projectName, serviceName, refSubject, depSubject)
}

func testAccKafkaSchemaReferencesRemovedResource(projectName, serviceName, refSubject, depSubject string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema_configuration" "foo" {
  project             = %[1]q
  service_name        = %[2]q
  compatibility_level = "NONE"
}

resource "aiven_kafka_schema" "ref" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[3]q
  schema_type  = "PROTOBUF"

  schema = <<EOT
syntax = "proto3";

message OtherRecord {
  int32 other_id = 1;
}
EOT
}

resource "aiven_kafka_schema" "dep" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[4]q
  schema_type  = "PROTOBUF"

  schema = <<EOT
syntax = "proto3";

message MyRecord {
  string f1 = 1;
  string f2 = 2;
}
EOT

  depends_on = [aiven_kafka_schema.ref]
}

data "aiven_kafka_schema" "dep" {
  project      = aiven_kafka_schema.dep.project
  service_name = aiven_kafka_schema.dep.service_name
  subject_name = aiven_kafka_schema.dep.subject_name
}`, projectName, serviceName, refSubject, depSubject)
}

func testAccCheckAivenKafkaSchemaReferencesDestroy(projectName, serviceName, refSubject string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		c, err := acc.GetTestGenAivenClient()
		if err != nil {
			return err
		}

		err = c.ServiceSchemaRegistrySubjectDelete(
			context.Background(),
			projectName,
			serviceName,
			refSubject,
			kafkaschemaregistry.ServiceSchemaRegistrySubjectDeletePermanent(true),
		)
		if avngen.IsNotFound(err) {
			return nil
		}

		return err
	}
}

func testAccCheckAivenKafkaSchemaResourceDestroy(s *terraform.State) error {
	c, err := acc.GetTestGenAivenClient()
	if err != nil {
		return err
	}

	ctx := context.Background()

	// loop through the resources in state, verifying each aiven_kafka_schema is destroyed
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "aiven_kafka" {
			continue
		}

		projectName, serviceName, err := schemautil.SplitResourceID2(rs.Primary.ID)
		if err != nil {
			return err
		}

		_, err = c.ServiceGet(ctx, projectName, serviceName)
		if err != nil {
			if avngen.IsNotFound(err) {
				return nil
			}

			return err
		}

		subjects, err := c.ServiceSchemaRegistrySubjects(ctx, projectName, serviceName)
		if err != nil {
			if avngen.IsNotFound(err) {
				return nil
			}

			return err
		}

		for _, subject := range subjects {
			versions, err := c.ServiceSchemaRegistrySubjectVersionsGet(ctx, projectName, serviceName, subject)
			if err != nil {
				if avngen.IsNotFound(err) {
					return nil
				}

				return err
			}

			if len(versions) > 0 {
				return fmt.Errorf("kafka schema (%s) still exists", subject)
			}
		}

	}

	return nil
}

// testAccKafkaSchemaJSONProtobufResource is a test resource for JSON and Protobuf schema Kafka Schema resource.
func testAccKafkaSchemaJSONProtobufResource(projectName, serviceName, fooSubject, barSubject string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema_configuration" "foo" {
  project             = %[1]q
  service_name        = %[2]q
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "foo" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[3]q
  schema_type  = "JSON"

  schema = <<EOT
    {
      "type": "object",
      "title": "example",
      "description": "example",
      "properties": {
        "test": {
          "type": "integer",
          "title": "my test number",
          "default": 5
        }
      }
    }
  EOT
}

data "aiven_kafka_schema" "schema" {
  project      = aiven_kafka_schema.foo.project
  service_name = aiven_kafka_schema.foo.service_name
  subject_name = aiven_kafka_schema.foo.subject_name

  depends_on = [aiven_kafka_schema.foo]
}

resource "aiven_kafka_schema" "bar" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[4]q
  schema_type  = "PROTOBUF"

  schema = <<EOT
    syntax = "proto3";

    message Example {
      int32 test = 5;
      // Optional name: string name = 6;
    }
  EOT
}

data "aiven_kafka_schema" "schema2" {
  project      = aiven_kafka_schema.bar.project
  service_name = aiven_kafka_schema.bar.service_name
  subject_name = aiven_kafka_schema.bar.subject_name

  depends_on = [aiven_kafka_schema.bar]
}`, projectName, serviceName, fooSubject, barSubject)
}

func testAccKafkaSchemaWithSchemaRegistryConfig(sName string, schemaRegistry bool, includeSchema bool) string {
	config := fmt.Sprintf(`
data "aiven_project" "foo" {
  project = "%%s"
}

resource "aiven_kafka" "bar" {
  project                 = data.aiven_project.foo.project
  cloud_name              = "google-europe-west1"
  plan                    = "startup-4"
  service_name            = "%s"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  kafka_user_config {
    schema_registry = %t

    kafka {
      group_max_session_timeout_ms = 70000
      log_retention_bytes          = 1000000000
    }
  }
}
`, sName, schemaRegistry)

	if includeSchema {
		config += `
resource "aiven_kafka_schema_configuration" "foo" {
  project             = aiven_kafka.bar.project
  service_name        = aiven_kafka.bar.service_name
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "foo" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = "kafka-schema-lifecycle"

  schema = <<EOT
    {
      "doc": "example",
      "fields": [
        {
          "default": 5,
          "doc": "my test number",
          "name": "test",
          "namespace": "test",
          "type": "int"
        }
      ],
      "name": "example",
      "namespace": "example",
      "type": "record"
    }
  EOT
}
`
	}

	return fmt.Sprintf(config, acc.ProjectName())
}

func testAccKafkaSchemaImportCompatibilityLevel(projectName, serviceName, subjectName string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema" "schema" {
  project             = %q
  service_name        = %q
  subject_name        = %q
  compatibility_level = "FULL_TRANSITIVE"

  schema = <<EOT
    {
      "doc": "example",
      "fields": [
        {
          "default": 5,
          "doc": "my test number",
          "name": "test",
          "namespace": "test",
          "type": "int"
        }
      ],
      "name": "example",
      "namespace": "example",
      "type": "record"
    }
  EOT
}
`, projectName, serviceName, subjectName)
}

func testAccKafkaSchemaBackwardCompatConfig(projectName, serviceName, subjectName string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema" "foo" {
  project             = %[1]q
  service_name        = %[2]q
  subject_name        = %[3]q
  compatibility_level = "FORWARD"

  schema = <<EOT
    {
      "doc": "example",
      "fields": [
        {
          "default": 5,
          "doc": "my test number",
          "name": "test",
          "namespace": "test",
          "type": "int"
        }
      ],
      "name": "example",
      "namespace": "example",
      "type": "record"
    }
  EOT
}

data "aiven_kafka_schema" "schema" {
  project      = aiven_kafka_schema.foo.project
  service_name = aiven_kafka_schema.foo.service_name
  subject_name = aiven_kafka_schema.foo.subject_name

  depends_on = [aiven_kafka_schema.foo]
}`, projectName, serviceName, subjectName)
}

func testAccKafkaSchemaResource(projectName, serviceName, subjectName string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema_configuration" "foo" {
  project             = %[1]q
  service_name        = %[2]q
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "foo" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[3]q

  schema = <<EOT
    {
      "doc": "example",
      "fields": [
        {
          "default": 5,
          "doc": "my test number",
          "name": "test",
          "namespace": "test",
          "type": "int"
        }
      ],
      "name": "example",
      "namespace": "example",
      "type": "record"
    }
  EOT
}

data "aiven_kafka_schema" "schema" {
  project      = aiven_kafka_schema.foo.project
  service_name = aiven_kafka_schema.foo.service_name
  subject_name = aiven_kafka_schema.foo.subject_name

  depends_on = [aiven_kafka_schema.foo]
}`, projectName, serviceName, subjectName)
}

func testAccKafkaSchemaResourceInvalidUpdate(projectName, serviceName, subjectName string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema_configuration" "foo" {
  project             = %[1]q
  service_name        = %[2]q
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "foo" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[3]q

  schema = <<EOT
    {
      "doc": "example",
      "fields": [
        {
          "default": "foo",
          "doc": "my test string",
          "name": "test",
          "namespace": "test",
          "type": "string"
        }
      ],
      "name": "example",
      "namespace": "example",
      "type": "record"
    }
  EOT
}

data "aiven_kafka_schema" "schema" {
  project      = aiven_kafka_schema.foo.project
  service_name = aiven_kafka_schema.foo.service_name
  subject_name = aiven_kafka_schema.foo.subject_name

  depends_on = [aiven_kafka_schema.foo]
}`, projectName, serviceName, subjectName)
}

func testAccKafkaSchemaResourceGoodUpdate(projectName, serviceName, subjectName string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema_configuration" "foo" {
  project             = %[1]q
  service_name        = %[2]q
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "foo" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = %[3]q

  schema = <<EOT
    {
      "doc": "example",
      "fields": [
        {
          "default": 5,
          "doc": "my test number",
          "name": "test",
          "namespace": "test",
          "type": "int"
        },
        {
          "default": "str",
          "doc": "my test string",
          "name": "test_2",
          "namespace": "test",
          "type": "string"
        }
      ],
      "name": "example",
      "namespace": "example",
      "type": "record"
    }
  EOT
}

data "aiven_kafka_schema" "schema" {
  project      = aiven_kafka_schema.foo.project
  service_name = aiven_kafka_schema.foo.service_name
  subject_name = aiven_kafka_schema.foo.subject_name

  depends_on = [aiven_kafka_schema.foo]
}`, projectName, serviceName, subjectName)
}

func testAccCheckAivenKafkaSchemaAttributes(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		r := s.RootModule().Resources[n]
		a := r.Primary.Attributes

		if a["project"] == "" {
			return fmt.Errorf("expected to get a project from Aiven")
		}

		if a["service_name"] == "" {
			return fmt.Errorf("expected to get a service_name from Aiven")
		}

		if a["subject_name"] == "" {
			return fmt.Errorf("expected to get a subject_name from Aiven")
		}

		if a["schema"] == "" {
			return fmt.Errorf("expected to get a schema from Aiven")
		}

		if a["compatibility_level"] != "" {
			return fmt.Errorf("expected to get a corect compatibility_level from Aiven")
		}

		return nil
	}
}

const invalidAvroSchemaConfig = `
resource "aiven_kafka_schema" "foo" {
  project      = "foo"
  service_name = "bar"
  subject_name = "baz"

  schema = <<EOT
    {
	  "name": "foo",
	  "type": "record",
	  "fields": [
		{
		  "name": "foo",
		  "type": "enum",
		  "symbols": ["foo", "bar"]
		}
	  ]
	}
  EOT
}`

func TestAccAivenKafkaSchema_invalid_avro_schema(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckAivenKafkaSchemaResourceDestroy,
		Steps: []resource.TestStep{
			{
				Config:      invalidAvroSchemaConfig,
				ExpectError: regexp.MustCompile(`schema validation error: avro: unknown type: enum`),
			},
		},
	})
}
