// Package kafkaschema implements the aiven_kafka_schema resource and data source.
//
// A schema is a subject version plus the subject's compatibility level. The API may format the
// schema differently from the configuration, so the state keeps the configured value while
// the two are equivalent.
package kafkaschema

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"
	"github.com/hamba/avro/v2"
	sdkschema "github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/common"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/adapter"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

func init() {
	DataSourceOptions.Read = readDataSource
}

const (
	// registeredKey identifies the version Create or Update registered. Read keeps the configured
	// schema while the API returns that version, which it may render differently, e.g., without comments.
	registeredKey = "registered_version"
	// sdkImportKey marks a state whose type SDKv2 never read, so the configured type may be wrong.
	sdkImportKey = "sdk_import_without_type"
)

var (
	whitespaceRegExp       = regexp.MustCompile(`\s+`)
	punctuationSpaceRegExp = regexp.MustCompile(`\s*([^\w\s])\s*`)
)

// equalSchemas reports whether the schemas are the same JSON, or the same Protobuf up to formatting.
func equalSchemas(a, b string) bool {
	var objA, objB any
	if json.Unmarshal([]byte(a), &objA) == nil && json.Unmarshal([]byte(b), &objB) == nil {
		return reflect.DeepEqual(objA, objB)
	}
	return normalizeProtobuf(a) == normalizeProtobuf(b)
}

// normalizeProtobuf collapses whitespace and removes it around punctuation, so formatting
// doesn't matter but "string f" and "stringf" differ.
func normalizeProtobuf(s string) string {
	s = whitespaceRegExp.ReplaceAllString(strings.TrimSpace(s), " ")
	return punctuationSpaceRegExp.ReplaceAllString(s, "$1")
}

// expandReferences returns the references sorted, so sets compare regardless of order.
func expandReferences(v any) ([]kafkaschemaregistry.ReferenceIn, error) {
	var refs []kafkaschemaregistry.ReferenceIn
	if err := schemautil.Remarshal(v, &refs); err != nil {
		return nil, err
	}
	slices.SortFunc(refs, func(a, b kafkaschemaregistry.ReferenceIn) int {
		return cmp.Or(
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Subject, b.Subject),
			cmp.Compare(a.Version, b.Version),
		)
	})
	return refs, nil
}

// schemaChanged reports whether the plan needs a new schema version.
// A schema that differs from the state only in formatting is stored without an API call.
// Reference values unknown at plan time are zero, so they never equal the state.
func schemaChanged(d adapter.ResourceData) (bool, error) {
	stateSchema, _ := d.GetStateOk("schema")
	if !equalSchemas(stateSchema.(string), d.Get("schema").(string)) {
		return true, nil
	}
	stateRefsValue, _ := d.GetStateOk("references")
	stateRefs, err := expandReferences(stateRefsValue)
	if err != nil {
		return false, err
	}
	planRefs, err := expandReferences(d.Get("references"))
	if err != nil {
		return false, err
	}
	return !slices.Equal(stateRefs, planRefs), nil
}

func createView(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	if err := postSchema(ctx, client, d); err != nil {
		return err
	}
	if err := putCompatibility(ctx, client, d); err != nil {
		return err
	}
	return d.SetID(
		d.Get("project").(string),
		d.Get("service_name").(string),
		d.Get("subject_name").(string),
	)
}

// updateView may register a version and then fail. Terraform keeps the prior state, and the next apply
// registers the same schema again, which returns the existing version instead of adding one.
func updateView(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	changed, err := schemaChanged(d)
	if err != nil {
		return err
	}
	if changed {
		if err := postSchema(ctx, client, d); err != nil {
			return err
		}
	} else {
		// The plan has no version when the schema was unknown, and Read would get the latest one.
		if err := d.Set("version", d.GetState("version")); err != nil {
			return err
		}
	}

	if d.HasChange("compatibility_level") {
		changed = true
		if err := putCompatibility(ctx, client, d); err != nil {
			return err
		}
	}

	if !changed {
		return adapter.ErrNoChanges
	}
	return nil
}

// postSchema registers the schema as a new version, or gets the existing version of the same schema.
func postSchema(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	subjectName := d.Get("subject_name").(string)

	req := &kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionPostIn{
		Schema:     d.Get("schema").(string),
		SchemaType: kafkaschemaregistry.SchemaType(d.Get("schema_type").(string)),
	}
	refs, err := expandReferences(d.Get("references"))
	if err != nil {
		return err
	}
	if len(refs) > 0 {
		// The registry tells versions apart by their references' order too. Keep SDKv2's,
		// so registering a schema it registered gets the same version.
		slices.SortStableFunc(refs, func(a, b kafkaschemaregistry.ReferenceIn) int {
			return strings.Compare(sdkReferenceKey(a), sdkReferenceKey(b))
		})
		req.References = &refs
	}

	// Returns the schema ID, not its version.
	schemaID, err := client.ServiceSchemaRegistrySubjectVersionPost(ctx, project, serviceName, subjectName, req)
	if err != nil {
		return fmt.Errorf("unable to add schema: %w", err)
	}

	s, err := getSchemaVersion(ctx, client, project, serviceName, subjectName, schemaID)
	if err != nil {
		return fmt.Errorf("unable to get schema version: %w", err)
	}
	if err := d.Set("version", s.Version); err != nil {
		return err
	}
	return d.SetPrivate(ctx, registeredKey, registeredVersion(s))
}

// sdkReferenceKey is the order of SDKv2's references set.
func sdkReferenceKey(ref kafkaschemaregistry.ReferenceIn) string {
	return strconv.Itoa(sdkschema.HashString(fmt.Sprintf("name:%s;subject:%s;version:%d;", ref.Name, ref.Subject, ref.Version)))
}

func registeredVersion(s *kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut) []byte {
	return fmt.Appendf(nil, `"%d/%d/%x"`, s.Id, s.Version, sha256.Sum256([]byte(s.Schema)))
}

// putCompatibility sets the configured compatibility level. Removing it from the configuration keeps the current one.
func putCompatibility(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	compatibility := d.Get("compatibility_level").(string)
	if compatibility == "" {
		return nil
	}

	_, err := client.ServiceSchemaRegistrySubjectConfigPut(
		ctx,
		d.Get("project").(string),
		d.Get("service_name").(string),
		d.Get("subject_name").(string),
		&kafkaschemaregistry.ServiceSchemaRegistrySubjectConfigPutIn{
			Compatibility: kafkaschemaregistry.CompatibilityType(compatibility),
		},
	)
	if err != nil {
		return fmt.Errorf("unable to update configuration: %w", err)
	}
	return nil
}

// getSchemaVersion polls until the schema ID appears in the subject's versions. A new schema is
// usually the latest version, so they're checked newest first.
func getSchemaVersion(ctx context.Context, client avngen.Client, project, serviceName, subjectName string, id int) (*kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut, error) {
	for {
		versions, err := client.ServiceSchemaRegistrySubjectVersionsGet(ctx, project, serviceName, subjectName)
		// The registry is eventually consistent: the subject may not be visible right after creation.
		if err != nil && !avngen.IsNotFound(err) {
			return nil, err
		}

		slices.Sort(versions)
		for _, v := range slices.Backward(versions) {
			s, err := client.ServiceSchemaRegistrySubjectVersionGet(ctx, project, serviceName, subjectName, v)
			if avngen.IsNotFound(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if s.Id == id {
				return s, nil
			}
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func readDataSource(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	subjectName := d.Get("subject_name").(string)

	err := readView(ctx, client, d)
	if adapter.IsNotFound(err) {
		return fmt.Errorf("kafka schema subject %s/%s/%s not found: %w", project, serviceName, subjectName, err)
	}
	return err
}

// schemaRegistryEnabled reads the service, not the cached readiness check: the registry may have
// been enabled earlier in the same apply.
func schemaRegistryEnabled(ctx context.Context, client avngen.Client, project, serviceName string) (bool, error) {
	svc, err := client.ServiceGet(ctx, project, serviceName)
	if err != nil {
		return false, err
	}
	return svc.UserConfig["schema_registry"] == true, nil
}

func readView(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	subjectName := d.Get("subject_name").(string)

	enabled, err := schemaRegistryEnabled(ctx, client, project, serviceName)
	if err != nil {
		return err
	}
	if !enabled {
		return fmt.Errorf("%w: schema registry is disabled", adapter.ErrNotFound)
	}

	version := d.Get("version").(int)
	if version == 0 {
		// Import and the data source read the latest version.
		versions, err := client.ServiceSchemaRegistrySubjectVersionsGet(ctx, project, serviceName, subjectName)
		if err != nil {
			return err
		}
		if len(versions) == 0 {
			return fmt.Errorf("%w: subject %q has no versions", adapter.ErrNotFound, subjectName)
		}
		version = slices.Max(versions)
	}

	s, err := client.ServiceSchemaRegistrySubjectVersionGet(ctx, project, serviceName, subjectName, version)
	if err != nil {
		return err
	}

	compatibility, err := client.ServiceSchemaRegistrySubjectConfigGet(
		ctx,
		project,
		serviceName,
		subjectName,
		kafkaschemaregistry.ServiceSchemaRegistrySubjectConfigGetGlobalDefaultFallback(false),
	)
	if err != nil && !avngen.IsNotFound(err) {
		return err
	}
	// The registry may return the previous level right after setting a new one.
	if level, ok := d.GetConfigOk("compatibility_level"); ok && level != string(compatibility) {
		return fmt.Errorf("%w: subject %q has compatibility %q, waiting for %q", adapter.ErrRefreshStateDesired, subjectName, compatibility, level)
	}

	refs := lo.Map(s.References, func(r kafkaschemaregistry.ReferenceOut, _ int) map[string]any {
		return map[string]any{"name": r.Name, "subject": r.Subject, "version": r.Version}
	})

	values := map[string]any{
		"project":             project,
		"service_name":        serviceName,
		"subject_name":        subjectName,
		"version":             s.Version,
		"schema_type":         string(cmp.Or(s.SchemaType, kafkaschemaregistry.SchemaTypeAvro)),
		"references":          refs,
		"compatibility_level": string(compatibility),
	}

	if d.IsResource() {
		registered, err := d.GetPrivate(ctx, registeredKey)
		if err != nil {
			return err
		}
		if !bytes.Equal(registered, registeredVersion(s)) && !equalSchemas(d.Get("schema").(string), s.Schema) {
			values["schema"] = s.Schema
		}

		// A Read after Create or Update has a config, and an import has no version.
		var sdkImport []byte
		_, afterWrite := d.GetConfigOk("schema")
		_, hasVersion := d.GetStateOk("version")
		if t, _ := d.GetStateOk("schema_type"); t == "" && hasVersion && !afterWrite {
			sdkImport = []byte("true")
		}
		if err := d.SetPrivate(ctx, sdkImportKey, sdkImport); err != nil {
			return err
		}
	} else {
		values["schema"] = s.Schema
	}

	for k, v := range values {
		if err := d.Set(k, v); err != nil {
			return err
		}
	}
	return d.SetID(project, serviceName, subjectName)
}

// deleteView soft deletes the subject. A subject with references is hard deleted too,
// so the schemas it references can be deleted. Hard deletion requires a soft deletion first.
// Schemas without references stay soft deleted, as before hard deletion was introduced.
func deleteView(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	subjectName := d.Get("subject_name").(string)

	enabled, err := schemaRegistryEnabled(ctx, client, project, serviceName)
	if err != nil || !enabled {
		return err
	}

	hasReferences, err := hasAnyVersionReferences(ctx, client, project, serviceName, subjectName)
	if err != nil {
		return err
	}

	for _, permanent := range []bool{false, true} {
		if permanent && !hasReferences {
			break
		}

		err = client.ServiceSchemaRegistrySubjectDelete(
			ctx,
			project,
			serviceName,
			subjectName,
			kafkaschemaregistry.ServiceSchemaRegistrySubjectDeletePermanent(permanent),
		)
		if common.IsCritical(err) {
			return err
		}
	}
	return nil
}

func hasAnyVersionReferences(ctx context.Context, client avngen.Client, project, serviceName, subjectName string) (bool, error) {
	versions, err := client.ServiceSchemaRegistrySubjectVersionsGet(ctx, project, serviceName, subjectName)
	if avngen.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	for _, version := range versions {
		s, err := client.ServiceSchemaRegistrySubjectVersionGet(ctx, project, serviceName, subjectName, version)
		if avngen.IsNotFound(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if len(s.References) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// modifyPlan replaces the resource for a new type, otherwise validates the schema and checks it's
// compatible with the current version.
func modifyPlan(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	// A new type is rarely compatible with the current version, and updateView registers a new
	// version only for a schema change. An empty state is an SDKv2 import, which never read the type.
	if old, _ := d.GetStateOk("schema_type"); old != "" && d.HasChange("schema_type") {
		sdkImport, err := d.GetPrivate(ctx, sdkImportKey)
		if err != nil {
			return err
		}
		if len(sdkImport) > 0 {
			return fmt.Errorf(
				"subject %q was imported by a provider version that ignored `schema_type`, and its type is %s. "+
					"Set `schema_type` to %[2]s or remove it. To replace the subject, run `terraform apply -refresh-only` and plan again",
				d.Get("subject_name"), old,
			)
		}
		d.RequiresReplace("schema_type")
		return nil
	}

	schemaPayload := d.Get("schema").(string)
	if schemaPayload == "" {
		// Unknown until apply, and so is the version.
		return nil
	}

	stateVersion, hasVersion := d.GetStateOk("version")
	if hasVersion {
		changed, err := schemaChanged(d)
		if err != nil {
			return err
		}
		if !changed {
			// Otherwise the version stays unknown: the update registers a new one.
			return d.Set("version", stateVersion)
		}
	}

	// The API can't check the compatibility of a schema with references,
	// and avro.Parse can't resolve the types they refer to.
	if refs, _ := d.Get("references").([]any); len(refs) > 0 {
		return nil
	}

	// Unknown on create without a configured type, which the API defaults to AVRO.
	schemaType := cmp.Or(kafkaschemaregistry.SchemaType(d.Get("schema_type").(string)), kafkaschemaregistry.SchemaTypeAvro)
	if schemaType == kafkaschemaregistry.SchemaTypeAvro {
		if _, err := avro.Parse(schemaPayload); err != nil {
			return fmt.Errorf("schema validation error: %w", err)
		}
	}

	if !hasVersion {
		return nil
	}

	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	subjectName := d.Get("subject_name").(string)
	version := stateVersion.(int)
	r, err := client.ServiceSchemaRegistryCompatibility(
		ctx,
		project,
		serviceName,
		subjectName,
		version,
		&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityIn{
			Schema:     schemaPayload,
			SchemaType: schemaType,
		},
	)
	if err != nil {
		enabled, checkErr := schemaRegistryEnabled(ctx, client, project, serviceName)
		if checkErr != nil {
			return fmt.Errorf("unable to check schema registry status: %w", checkErr)
		}
		if !enabled {
			return nil
		}
		return fmt.Errorf("unable to check schema validity: %w", err)
	}

	if !r.IsCompatible {
		return fmt.Errorf(
			"subject %q: schema is not compatible with previous version %d: %s",
			subjectName,
			version,
			strings.Join(r.Messages, ", "),
		)
	}
	return nil
}
