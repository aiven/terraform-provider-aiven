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
	"errors"
	"fmt"
	"hash/crc32"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/scanner"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"
	"github.com/hamba/avro/v2"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	DataSource.Read = readDataSource
}

const (
	// registeredKey identifies the version Create or Update registered. Read keeps the configured
	// schema while the API returns that version, which it may render differently, e.g., without comments.
	registeredKey = "registered_version"
	// sdkImportKey marks a state whose type SDKv2 never read, so the configured type may be wrong.
	sdkImportKey = "sdk_import_without_type"
	// Terraform passes this private plan value to the Create half of a replacement.
	replacementSourceKey = "replacement_source"
)

// equalSchemas reports whether the schemas are the same JSON, or the same Protobuf up to formatting.
func equalSchemas(a, b string) bool {
	var objA, objB any
	if json.Unmarshal([]byte(a), &objA) == nil && json.Unmarshal([]byte(b), &objB) == nil {
		return reflect.DeepEqual(objA, objB)
	}
	left, right := protobufScanner(a), protobufScanner(b)
	for {
		token := left.Scan()
		if token != right.Scan() || left.TokenText() != right.TokenText() {
			return false
		}
		if token == scanner.EOF {
			return true
		}
	}
}

// Compare token text so that whitespace inside a string or the end of a line comment stays significant.
func protobufScanner(source string) *scanner.Scanner {
	var s scanner.Scanner
	s.Init(strings.NewReader(strings.ReplaceAll(source, "\r\n", "\n")))
	s.Mode &^= scanner.SkipComments
	// Protobuf also allows single-quoted strings. The scanner returns their full text
	// even when Go's character-literal validation would reject them.
	s.Error = func(*scanner.Scanner, string) {}
	return &s
}

// expandReferences returns the references sorted, so sets compare regardless of order.
func expandReferences(v any) ([]kafkaschemaregistry.ReferenceIn, error) {
	var refs []kafkaschemaregistry.ReferenceIn
	if err := protocore.Remarshal(v, &refs); err != nil {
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
func schemaChanged(d protocore.ResourceData) (bool, error) {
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

func createView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	if err := postSchema(ctx, client, d); err != nil {
		return err
	}
	if err := putCompatibility(ctx, client, d); err != nil {
		return err
	}
	return d.Set("id", protocore.BuildResourceID(
		d.Get("project").(string),
		d.Get("service_name").(string),
		d.Get("subject_name").(string),
	))
}

// updateView may register a version and then fail. Terraform keeps the prior state, and the next apply
// registers the same schema again, which returns the existing version instead of adding one.
func updateView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	changed, err := schemaChanged(d)
	if err != nil {
		return err
	}
	if changed {
		// Registration uses the current policy. A saved plan can still carry
		// an older override, which the subsequent read would wait for forever.
		if !d.HasChange("compatibility_level") {
			subject := d.Get("subject_name").(string)
			level, err := subjectCompatibility(ctx, client, d.Get("project").(string), d.Get("service_name").(string), subject)
			if err != nil {
				return fmt.Errorf("unable to read subject compatibility before registering a version: %w", err)
			}
			if string(level) != d.Get("compatibility_level") {
				return fmt.Errorf("compatibility level changed for subject %q since planning. Create a new plan before registering a version", subject)
			}
		}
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
		return protocore.ErrNoChanges
	}
	return nil
}

// postSchema registers the schema as a new version, or gets the existing version of the same schema.
func postSchema(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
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
	return protocore.SetPrivate(ctx, registeredKey, registeredVersion(s))
}

// sdkReferenceKey is the order of SDKv2's references set.
func sdkReferenceKey(ref kafkaschemaregistry.ReferenceIn) string {
	// The SDKv2 string hash: a non-negative CRC32.
	hash := int(crc32.ChecksumIEEE(fmt.Appendf(nil, "name:%s;subject:%s;version:%d;", ref.Name, ref.Subject, ref.Version)))
	if hash < 0 {
		hash = max(-hash, 0)
	}
	return strconv.Itoa(hash)
}

func registeredVersion(s *kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut) []byte {
	return fmt.Appendf(nil, `"%d/%d/%x"`, s.Id, s.Version, sha256.Sum256([]byte(s.Schema)))
}

// putCompatibility sets the configured compatibility level. Removing it from the configuration keeps the current one.
func putCompatibility(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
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

func readDataSource(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	subjectName := d.Get("subject_name").(string)

	err := readView(ctx, client, d)
	if protocore.IsNotFound(err) {
		return fmt.Errorf("kafka schema subject %s/%s/%s not found: %w", project, serviceName, subjectName, err)
	}
	return err
}

// schemaRegistryEnabled calls ServiceGet on every use. It can't use the cached readiness check:
// the registry may have been enabled or disabled earlier in the same apply.
func schemaRegistryEnabled(ctx context.Context, client avngen.Client, project, serviceName string) (bool, error) {
	svc, err := client.ServiceGet(ctx, project, serviceName)
	if err != nil {
		return false, err
	}
	return svc.UserConfig["schema_registry"] == true, nil
}

// subjectCompatibility reads only the subject override. An inherited level
// and an explicit override equal to the global level are distinct in state.
func subjectCompatibility(ctx context.Context, client avngen.Client, project, serviceName, subjectName string) (kafkaschemaregistry.CompatibilityType, error) {
	level, err := client.ServiceSchemaRegistrySubjectConfigGet(
		ctx, project, serviceName, subjectName,
		kafkaschemaregistry.ServiceSchemaRegistrySubjectConfigGetGlobalDefaultFallback(false),
	)
	if avngen.IsNotFound(err) {
		return "", nil
	}
	return level, err
}

func readView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	subjectName := d.Get("subject_name").(string)

	enabled, err := schemaRegistryEnabled(ctx, client, project, serviceName)
	if err != nil {
		return err
	}
	if !enabled {
		return fmt.Errorf("%w: schema registry is disabled", protocore.ErrNotFound)
	}

	version := d.Get("version").(int)
	if version == 0 {
		// Import and the data source read the latest version.
		versions, err := client.ServiceSchemaRegistrySubjectVersionsGet(ctx, project, serviceName, subjectName)
		if err != nil {
			return err
		}
		if len(versions) == 0 {
			return fmt.Errorf("%w: subject %q has no versions", protocore.ErrNotFound, subjectName)
		}
		version = slices.Max(versions)
	}

	s, err := client.ServiceSchemaRegistrySubjectVersionGet(ctx, project, serviceName, subjectName, version)
	if err != nil {
		return err
	}

	compatibility, err := subjectCompatibility(ctx, client, project, serviceName, subjectName)
	if err != nil {
		return err
	}
	// The registry may return the previous level right after setting a new one.
	// With ignore_changes only the plan reflects the level we actually sent.
	if _, configured := d.GetConfigOk("compatibility_level"); d.HasPlan() && configured {
		if level, ok := d.GetOk("compatibility_level"); ok && level != string(compatibility) {
			return fmt.Errorf("%w: subject %q has compatibility %q, waiting for %q", protocore.ErrRefreshStateDesired, subjectName, compatibility, level)
		}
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
		registered, err := protocore.GetPrivate(ctx, registeredKey)
		if err != nil {
			return err
		}
		if !bytes.Equal(registered, registeredVersion(s)) && !equalSchemas(d.Get("schema").(string), s.Schema) {
			values["schema"] = s.Schema
			if err := protocore.SetPrivate(ctx, registeredKey, nil); err != nil {
				return err
			}
		}

		// A Read after Create or Update has a config, and an import has no version.
		var sdkImport []byte
		_, afterWrite := d.GetConfigOk("schema")
		_, hasVersion := d.GetStateOk("version")
		if t, _ := d.GetStateOk("schema_type"); t == "" && hasVersion && !afterWrite {
			sdkImport = []byte("true")
		}
		if err := protocore.SetPrivate(ctx, sdkImportKey, sdkImport); err != nil {
			return err
		}
	} else {
		values["schema"] = s.Schema
	}

	// SDKv2 string imports kept the spelling supplied by the user.
	if d.ID() == "" {
		values["id"] = protocore.BuildResourceID(project, serviceName, subjectName)
	}

	for k, v := range values {
		if err := d.Set(k, v); err != nil {
			return err
		}
	}
	return nil
}

// deleteView soft deletes the subject. A subject with references is hard deleted too,
// so the schemas it references can be deleted. Hard deletion requires a soft deletion first.
// Schemas without references stay soft deleted, as before hard deletion was introduced.
func deleteView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	subjectName := d.Get("subject_name").(string)

	enabled, err := schemaRegistryEnabled(ctx, client, project, serviceName)
	// A 404 for the parent can be transient. Let the subject endpoints confirm deletion.
	if !enabled && !avngen.IsNotFound(err) {
		return err
	}

	hasReferences, err := hasAnyVersionReferences(ctx, client, subjectVersion{
		Project: project, Service: serviceName, Subject: subjectName,
	})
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
		if err != nil && !avngen.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// A delete tolerates versions that have already disappeared. A replacement plan
// must see the stored version and all listed versions before assuming a soft delete.
func hasAnyVersionReferences(ctx context.Context, client avngen.Client, source subjectVersion) (bool, error) {
	versions, err := client.ServiceSchemaRegistrySubjectVersionsGet(ctx, source.Project, source.Service, source.Subject)
	if source.Version == 0 && avngen.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if source.Version != 0 && !slices.Contains(versions, source.Version) {
		return false, fmt.Errorf("version %d is missing from the subject history", source.Version)
	}

	for _, version := range versions {
		s, err := client.ServiceSchemaRegistrySubjectVersionGet(ctx, source.Project, source.Service, source.Subject, version)
		if source.Version == 0 && avngen.IsNotFound(err) {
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

type subjectVersion struct {
	Project, Service, Subject string
	Version                   int
	SchemaHash                [sha256.Size]byte
}

// modifyPlan validates schema edits and replacements before Terraform can delete the old subject.
func modifyPlan(ctx context.Context, client avngen.Client, d protocore.PlanData) error {
	// A new type is rarely compatible with the current version, and updateView registers a new
	// version only for a schema change. An empty state is an SDKv2 import, which never read the type.
	oldType, _ := d.GetStateOk("schema_type")
	replaceType := oldType != "" && d.HasChange("schema_type")
	if replaceType {
		sdkImport, err := protocore.GetPrivate(ctx, sdkImportKey)
		if err != nil {
			return err
		}
		if len(sdkImport) > 0 {
			return fmt.Errorf(
				"subject %q was imported by a provider version that ignored `schema_type`, and its type is %s. "+
					"Set `schema_type` to %[2]s or remove it. To replace the subject, run `terraform apply -refresh-only` and plan again",
				d.Get("subject_name"), oldType,
			)
		}
		d.RequiresReplace("schema_type")
	}

	stateVersion, hasVersion := d.GetStateOk("version")
	var source subjectVersion
	if hasVersion {
		source = subjectVersion{
			Project: d.GetState("project").(string), Service: d.GetState("service_name").(string),
			Subject: d.GetState("subject_name").(string), Version: stateVersion.(int),
		}
		// Terraform replans Create without prior state, including for -replace
		// and replace_triggered_by when the configuration itself hasn't changed.
		source.SchemaHash = sha256.Sum256([]byte(d.GetState("schema").(string)))
		pending, err := json.Marshal(source)
		if err != nil {
			return err
		}
		if err := protocore.SetPrivate(ctx, replacementSourceKey, pending); err != nil {
			return err
		}
		if replaceType || d.HasChange("project") || d.HasChange("service_name") || d.HasChange("subject_name") {
			// Check the actual Create inputs on the next pass, after ignore_changes is lifted.
			return nil
		}
	} else {
		pending, err := protocore.GetPrivate(ctx, replacementSourceKey)
		if err != nil {
			return err
		}
		if len(pending) > 0 {
			if err := json.Unmarshal(pending, &source); err != nil {
				return fmt.Errorf("read source of schema replacement: %w", err)
			}
			if err := protocore.SetPrivate(ctx, replacementSourceKey, nil); err != nil {
				return err
			}
		}
	}

	inputsKnown := !d.IsUnknown("schema") && !d.IsUnknown("references")
	if hasVersion && inputsKnown {
		changed, err := schemaChanged(d)
		if err != nil {
			return err
		}
		if !changed {
			// Otherwise the version stays unknown: the update registers a new one.
			return d.Set("version", stateVersion)
		}
	}

	return validateSchemaPlan(ctx, client, d, source, hasVersion, inputsKnown)
}

// Check the target name before a replacement. Keep existing subjects readable
// and importable, including names with a literal percent sign.
var registrationName = regexp.MustCompile(`^[\p{L}\p{N}_./-]+$`)

func validateSchemaPlan(ctx context.Context, client avngen.Client, d protocore.PlanData, source subjectVersion, updating, inputsKnown bool) error {
	subjectName := d.Get("subject_name").(string)
	if !updating && source.Version != 0 && !d.IsUnknown("subject_name") && !registrationName.MatchString(subjectName) {
		return fmt.Errorf("invalid subject name %q for replacement: use letters, numbers, underscores, dots, slashes or hyphens", subjectName)
	}

	// The compatibility request in our client cannot carry references,
	// and avro.Parse can't resolve the types they refer to.
	refs := d.Get("references").([]any)
	checkPayload := inputsKnown && len(refs) == 0
	schemaPayload := d.Get("schema").(string)
	// Unknown on create without a configured type, which the API defaults to AVRO.
	schemaType := cmp.Or(kafkaschemaregistry.SchemaType(d.Get("schema_type").(string)), kafkaschemaregistry.SchemaTypeAvro)
	if checkPayload && schemaType == kafkaschemaregistry.SchemaTypeAvro {
		if _, err := avro.Parse(schemaPayload); err != nil {
			return fmt.Errorf("schema validation error: %w", err)
		}
	}

	if source.Version == 0 || updating && !checkPayload {
		return nil
	}
	if !checkPayload {
		return guardReplacement(ctx, client, source)
	}

	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	request := &kafkaschemaregistry.ServiceSchemaRegistryCompatibilityIn{Schema: schemaPayload, SchemaType: schemaType}
	version := source.Version
	requireCompatible := true
	var destinationVersions []int
	if d.IsUnknown("project") || d.IsUnknown("service_name") || d.IsUnknown("subject_name") {
		// Terraform can delete the source before the destination is known. Its registry
		// can already reject an invalid payload, but its policy doesn't govern the move.
		project, serviceName, subjectName = source.Project, source.Service, source.Subject
		requireCompatible = false
	} else if project != source.Project || serviceName != source.Service || subjectName != source.Subject {
		versions, available, err := replacementDestinationVersions(ctx, client, project, serviceName, subjectName)
		if err != nil {
			return err
		}
		switch {
		case len(versions) > 0:
			destinationVersions = versions
			version = slices.Max(versions)
		case available && (project != source.Project || serviceName != source.Service):
			if err := validateNewSubject(ctx, client, project, serviceName, subjectName, request); err != nil {
				return err
			}
			return guardReplacement(ctx, client, source)
		default:
			// The source can validate a rename or a move to a registry
			// that Terraform will create during apply.
			requireCompatible = false
			project, serviceName, subjectName = source.Project, source.Service, source.Subject
		}
	}

	r, err := client.ServiceSchemaRegistryCompatibility(ctx, project, serviceName, subjectName, version, request)
	if err != nil {
		enabled, checkErr := schemaRegistryEnabled(ctx, client, project, serviceName)
		if checkErr != nil {
			return fmt.Errorf("unable to check schema registry status: %w", checkErr)
		}
		if !enabled && updating {
			return nil
		}
		return fmt.Errorf("unable to check schema validity: %w", err)
	}

	if !updating {
		if err := guardReplacement(ctx, client, source); err != nil {
			return err
		}
	}
	if requireCompatible && !r.IsCompatible {
		if len(destinationVersions) > 1 {
			found, err := hasRegisteredSchema(ctx, client, d, schemaType, destinationVersions, source)
			if err != nil || found {
				return err
			}
		}
		return fmt.Errorf(
			"subject %q: schema is not compatible with previous version %d: %s",
			subjectName,
			version,
			strings.Join(r.Messages, ", "),
		)
	}
	return nil
}

// An older version with references makes deleting the entire subject permanent,
// even if the current version has none. A compatible destination cannot preserve it.
func guardReplacement(ctx context.Context, client avngen.Client, source subjectVersion) error {
	permanent, err := hasAnyVersionReferences(ctx, client, source)
	if err != nil {
		return fmt.Errorf("cannot verify the history of subject %q before replacement, retry the plan: %w", source.Subject, err)
	}
	if permanent {
		return fmt.Errorf("replacing subject %q would permanently delete its history because a version has references. "+
			"Register and verify the new subject separately. Review dependencies before explicitly deleting the old subject", source.Subject)
	}
	return nil
}

// Check the payload in the destination registry. A new subject has no version 1.
// Propagate all other errors, including a missing service or registry.
func validateNewSubject(ctx context.Context, client avngen.Client, project, serviceName, subjectName string, request *kafkaschemaregistry.ServiceSchemaRegistryCompatibilityIn) error {
	_, err := client.ServiceSchemaRegistryCompatibility(ctx, project, serviceName, subjectName, 1, request)
	if err == nil {
		return fmt.Errorf("versions of destination subject %q changed, retry the plan", subjectName)
	}
	if e, ok := errors.AsType[avngen.Error](err); ok && e.Status == http.StatusNotFound && e.Message == "Version 1 not found." {
		return nil
	}
	return fmt.Errorf("unable to validate schema at destination %s/%s/%s: %w", project, serviceName, subjectName, err)
}

// The second result distinguishes an empty subject from an unavailable registry.
func replacementDestinationVersions(ctx context.Context, client avngen.Client, project, serviceName, subjectName string) ([]int, bool, error) {
	versions, err := client.ServiceSchemaRegistrySubjectVersionsGet(ctx, project, serviceName, subjectName)
	if err != nil && !avngen.IsNotFound(err) {
		return nil, false, fmt.Errorf("unable to read versions of destination subject %q: %w", subjectName, err)
	}
	if len(versions) > 0 {
		return versions, true, nil
	}
	// A 404 can also mean a missing registry or an existing subject whose versions are not yet visible.
	subjects, err := client.ServiceSchemaRegistrySubjects(ctx, project, serviceName)
	if err != nil {
		// The service or its registry may be created or enabled later in the same apply.
		if avngen.IsNotFound(err) {
			return nil, false, nil
		}
		if enabled, checkErr := schemaRegistryEnabled(ctx, client, project, serviceName); checkErr == nil && !enabled {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("unable to read destination registry %q in project %q: %w", serviceName, project, err)
	}
	if slices.Contains(subjects, subjectName) {
		return nil, false, fmt.Errorf("versions of destination subject %q are not yet visible, retry the plan", subjectName)
	}
	return nil, true, nil
}

// Registration reuses a schema already in the destination history even if it is
// incompatible with the latest version. Only a rejected move needs this lookup.
func hasRegisteredSchema(ctx context.Context, client avngen.Client, d protocore.ResourceData, kind kafkaschemaregistry.SchemaType, versions []int, source subjectVersion) (bool, error) {
	project, serviceName := d.Get("project").(string), d.Get("service_name").(string)
	subjectName, payload := d.Get("subject_name").(string), d.Get("schema").(string)
	rendered := payload
	// Within one registry, an unchanged source gives us its actual registered spelling.
	if source.Project == project && source.Service == serviceName && source.SchemaHash == sha256.Sum256([]byte(payload)) {
		registered, err := client.ServiceSchemaRegistrySubjectVersionGet(ctx, project, serviceName, source.Subject, source.Version)
		if err != nil && !avngen.IsNotFound(err) {
			return false, err
		}
		if err == nil && len(registered.References) == 0 && cmp.Or(registered.SchemaType, kafkaschemaregistry.SchemaTypeAvro) == kind {
			rendered = registered.Schema
		}
	}
	for _, v := range versions {
		s, err := client.ServiceSchemaRegistrySubjectVersionGet(ctx, project, serviceName, subjectName, v)
		if avngen.IsNotFound(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if len(s.References) == 0 && cmp.Or(s.SchemaType, kafkaschemaregistry.SchemaTypeAvro) == kind && (s.Schema == payload || s.Schema == rendered) {
			return true, nil
		}
	}
	return false, nil
}
