package kafkaschema

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// TestGetSchemaVersion_NotFoundIsRetried covers the registry being eventually consistent:
// right after the POST, the subject (or one of its versions) can still return 404.
func TestGetSchemaVersion_NotFoundIsRetried(t *testing.T) {
	t.Parallel()

	const (
		project     = "test-project"
		serviceName = "test-service"
		subjectName = "test-subject"
		schemaID    = 42
	)

	ctx := context.Background()
	mockClient := avngen.NewMockClient(t)
	notFound := avngen.Error{Status: http.StatusNotFound, Message: "Subject not found."}

	// The first poll doesn't see the subject yet
	mockClient.EXPECT().
		ServiceSchemaRegistrySubjectVersionsGet(ctx, project, serviceName, subjectName).
		Return(nil, notFound).
		Once()
	mockClient.EXPECT().
		ServiceSchemaRegistrySubjectVersionsGet(ctx, project, serviceName, subjectName).
		Return([]int{1, 3, 2}, nil).
		Once()
	// Versions are checked newest first, and one that isn't readable yet is skipped.
	// Version 1 is never read: the mock fails on unexpected calls.
	mockClient.EXPECT().
		ServiceSchemaRegistrySubjectVersionGet(ctx, project, serviceName, subjectName, 3).
		Return(nil, notFound).
		Once()
	mockClient.EXPECT().
		ServiceSchemaRegistrySubjectVersionGet(ctx, project, serviceName, subjectName, 2).
		Return(&kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut{Id: schemaID, Version: 2}, nil).
		Once()

	s, err := getSchemaVersion(ctx, mockClient, project, serviceName, subjectName, schemaID)
	require.NoError(t, err)
	require.Equal(t, 2, s.Version)
}

// TestGetSchemaVersion_OtherErrorsFail makes sure only 404 is retried.
func TestGetSchemaVersion_OtherErrorsFail(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mockClient := avngen.NewMockClient(t)
	forbidden := avngen.Error{Status: http.StatusForbidden, Message: "Forbidden"}

	mockClient.EXPECT().
		ServiceSchemaRegistrySubjectVersionsGet(ctx, "p", "s", "subj").
		Return(nil, forbidden).
		Once()

	_, err := getSchemaVersion(ctx, mockClient, "p", "s", "subj", 1)
	require.ErrorIs(t, err, forbidden)
}

func TestEqualSchemas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{
			name: "json same different whitespace and key order",
			a:    `{"fields":[],"type":"record"}`,
			b:    `{ "type": "record", "fields": [] }`,
			want: true,
		},
		{
			name: "json different content",
			a:    `{"type":"string"}`,
			b:    `{"type":"int"}`,
			want: false,
		},
		{
			name: "json different whitespace in a string",
			a:    `{"type":"record","doc":"a b"}`,
			b:    `{"type":"record","doc":"a  b"}`,
			want: false,
		},
		{
			name: "protobuf whitespace only",
			a:    "syntax = proto3;\n\nmessage M { string f = 1; }",
			b:    "syntax=proto3;message M{string f=1;}",
			want: true,
		},
		{
			name: "protobuf spacing around punctuation",
			a:    "message M{string f=1;}",
			b:    "message M {\n  string f = 1;\n}\n",
			want: true,
		},
		{
			name: "protobuf words joined",
			a:    "message M { string f = 1; }",
			b:    "message M { stringf = 1; }",
			want: false,
		},
		{
			name: "protobuf preserves spaces and comment markers inside strings",
			a:    `option java_package = "a//b: c";`,
			b:    `option java_package = "a//b:c";`,
			want: false,
		},
		{
			name: "protobuf keeps line endings interchangeable inside comments",
			a:    "// Orders\r\nmessage M { string f = 1; }",
			b:    "// Orders\nmessage M { string f = 1; }",
			want: true,
		},
		{
			name: "protobuf different content",
			a:    "syntax = proto3;\nmessage M { string f = 1; }",
			b:    "syntax = proto3;\nmessage M { int32 f = 1; }",
			want: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, equalSchemas(tc.a, tc.b))
		})
	}
}

func newModifyPlanData(t *testing.T, plan, state map[string]any) *protocore.Data {
	t.Helper()

	opts := []protocore.DataOpt{protocore.WithPreservePlanValues(), protocore.WithPlan(plan)}
	if state != nil {
		opts = append(opts, protocore.WithState(state))
	}
	d, err := protocore.NewData(resourceSchemaInternal(), Resource.IdentityFields, opts...)
	require.NoError(t, err)
	if state != nil {
		// Terraform marks the unconfigured computed attributes of a changed resource unknown.
		require.NoError(t, d.SetUnknown("version"))
	}
	return d
}

func TestModifyPlan(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	const (
		proj    = "p"
		svc     = "s"
		subj    = "subj"
		schemaA = `{"type":"string"}`
		schemaB = `{ "type": "string" }`
	)

	existing := func(schemaPlan, schemaState string, refsPlan, refsState any) (map[string]any, map[string]any) {
		base := map[string]any{
			"id":           fmt.Sprintf("%s/%s/%s", proj, svc, subj),
			"project":      proj,
			"service_name": svc,
			"subject_name": subj,
			"version":      3,
			"schema_type":  "AVRO",
		}
		plan := make(map[string]any, len(base)+2)
		state := make(map[string]any, len(base)+2)
		for k, v := range base {
			plan[k], state[k] = v, v
		}
		plan["schema"], state["schema"] = schemaPlan, schemaState
		if refsPlan != nil {
			plan["references"] = refsPlan
		}
		if refsState != nil {
			state["references"] = refsState
		}
		return plan, state
	}

	// Terraform passes private data, but no prior state, to the replacement Create plan.
	checkReplacementPlan := func(ctx context.Context, t *testing.T, client avngen.Client, plan map[string]any) error {
		t.Helper()
		pending, err := protocore.GetPrivate(ctx, replacementSourceKey)
		require.NoError(t, err)
		require.NotEmpty(t, pending)
		create := maps.Clone(plan)
		delete(create, "id")
		delete(create, "version")
		next := newModifyPlanData(t, create, nil)
		private := protocore.PrivateValues{replacementSourceKey: pending}
		planErr := modifyPlan(protocore.WithPrivateState(ctx, private), client, next)
		require.Empty(t, private[replacementSourceKey])
		return planErr
	}

	t.Run("formatting only unchanged version", func(t *testing.T) {
		t.Parallel()
		plan, state := existing(schemaB, schemaA, nil, nil)
		d := newModifyPlanData(t, plan, state)
		require.NoError(t, modifyPlan(ctx, nil, d))
		require.Equal(t, 3, d.Get("version"))
	})

	t.Run("references changed version unknown", func(t *testing.T) {
		t.Parallel()
		refsState := []any{map[string]any{"name": "a", "subject": "s", "version": 1}}
		refsPlan := []any{map[string]any{"name": "b", "subject": "t", "version": 2}}
		plan, state := existing(schemaA, schemaA, refsPlan, refsState)
		d := newModifyPlanData(t, plan, state)
		require.NoError(t, modifyPlan(ctx, nil, d))
		require.Equal(t, 0, d.Get("version"))
	})

	unknownVersionRefs := []any{map[string]any{
		"name":    "a",
		"subject": "s",
		"version": protocore.Unknown,
	}}

	t.Run("unknown reference version on create", func(t *testing.T) {
		t.Parallel()
		plan := map[string]any{
			"project":      proj,
			"service_name": svc,
			"subject_name": subj,
			"schema_type":  "AVRO",
			"schema":       schemaA,
			"references":   unknownVersionRefs,
		}
		d := newModifyPlanData(t, plan, nil)
		require.NoError(t, modifyPlan(ctx, nil, d))
	})

	t.Run("unknown reference version on update", func(t *testing.T) {
		t.Parallel()
		refsState := []any{map[string]any{"name": "a", "subject": "s", "version": 1}}
		plan, state := existing(schemaA, schemaA, unknownVersionRefs, refsState)
		d := newModifyPlanData(t, plan, state)
		require.NoError(t, modifyPlan(ctx, nil, d))
		require.Equal(t, 0, d.Get("version"))
	})

	t.Run("new resource invalid avro", func(t *testing.T) {
		t.Parallel()
		plan := map[string]any{
			"project":      proj,
			"service_name": svc,
			"subject_name": subj,
			"schema_type":  "AVRO",
			"schema":       `{"type": "nope"}`,
		}
		d := newModifyPlanData(t, plan, nil)
		require.ErrorContains(t, modifyPlan(ctx, nil, d), "schema validation error")
	})

	t.Run("incompatible schema", func(t *testing.T) {
		t.Parallel()
		plan, state := existing(`{"type":"int"}`, schemaA, nil, nil)
		mockClient := avngen.NewMockClient(t)
		mockClient.EXPECT().
			ServiceSchemaRegistryCompatibility(mock.Anything, proj, svc, subj, 3, mock.Anything).
			Return(&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{
				IsCompatible: false,
				Messages:     []string{"boom"},
			}, nil).
			Once()
		d := newModifyPlanData(t, plan, state)
		require.EqualError(
			t,
			modifyPlan(ctx, mockClient, d),
			`subject "subj": schema is not compatible with previous version 3: boom`,
		)
	})

	withoutReferences := func(t *testing.T) *avngen.MockClient {
		t.Helper()
		client := avngen.NewMockClient(t)
		client.EXPECT().ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, svc, subj).Return([]int{3}, nil).Once()
		client.EXPECT().ServiceSchemaRegistrySubjectVersionGet(mock.Anything, proj, svc, subj, 3).
			Return(&kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut{Schema: schemaA}, nil).Once()
		return client
	}

	t.Run("move to a free subject validates the payload against the source", func(t *testing.T) {
		t.Parallel()
		plan, state := existing(`{"type":"int"}`, schemaA, nil, nil)
		plan["subject_name"] = "событие-1.0/_a"
		client := withoutReferences(t)
		client.EXPECT().ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, svc, "событие-1.0/_a").
			Return(nil, avngen.Error{Status: http.StatusNotFound}).Once()
		client.EXPECT().ServiceSchemaRegistrySubjects(mock.Anything, proj, svc).Return([]string{subj}, nil).Once()
		client.EXPECT().ServiceSchemaRegistryCompatibility(mock.Anything, proj, svc, subj, 3, mock.Anything).
			Return(&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{IsCompatible: false}, nil).Once()
		d := newModifyPlanData(t, plan, state)
		ctx := protocore.WithPrivateState(ctx, protocore.PrivateValues{})
		require.NoError(t, modifyPlan(ctx, client, d))
		require.NoError(t, checkReplacementPlan(ctx, t, client, plan))
		require.Empty(t, d.Get("version"))
	})

	for _, tc := range []struct {
		name    string
		result  error
		wantErr string
	}{
		{"valid", avngen.Error{Status: http.StatusNotFound, Message: "Version 1 not found."}, ""},
		{"unrelated 404", avngen.Error{Status: http.StatusNotFound, Message: "Service does not exist"}, "Service does not exist"},
		{"invalid at destination", avngen.Error{Status: http.StatusUnprocessableEntity, Message: "destination rejected the schema"}, "destination rejected the schema"},
		{"subject appeared", nil, "retry the plan"},
	} {
		t.Run("move to a free subject in another project/"+tc.name, func(t *testing.T) {
			t.Parallel()
			const payload = "syntax = \"proto3\";\nmessage Order { string id = 1; }"
			plan, state := existing(payload, payload, nil, nil)
			plan["project"] = "other"
			plan["schema_type"], state["schema_type"] = "PROTOBUF", "PROTOBUF"
			var client *avngen.MockClient
			if tc.wantErr == "" {
				client = withoutReferences(t)
			} else {
				client = avngen.NewMockClient(t)
			}
			api := client.EXPECT()
			api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, "other", svc, subj).
				Return(nil, avngen.Error{Status: http.StatusNotFound}).Once()
			api.ServiceSchemaRegistrySubjects(mock.Anything, "other", svc).Return([]string{}, nil).Once()
			var rsp *kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut
			if tc.result == nil {
				rsp = &kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{IsCompatible: true}
			}
			api.ServiceSchemaRegistryCompatibility(mock.Anything, "other", svc, subj, 1,
				&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityIn{
					Schema: payload, SchemaType: kafkaschemaregistry.SchemaTypeProtobuf,
				}).Return(rsp, tc.result).Once()
			ctx := protocore.WithPrivateState(ctx, protocore.PrivateValues{})
			require.NoError(t, modifyPlan(ctx, client, newModifyPlanData(t, plan, state)))
			err := checkReplacementPlan(ctx, t, client, plan)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}

	for _, field := range []string{"project", "service_name", "subject_name"} {
		t.Run("move with unknown "+field+" validates the payload without enforcing source compatibility", func(t *testing.T) {
			t.Parallel()
			plan, state := existing(`{"type":"int"}`, schemaA, nil, nil)
			plan[field] = protocore.Unknown
			client := withoutReferences(t)
			client.EXPECT().ServiceSchemaRegistryCompatibility(mock.Anything, proj, svc, subj, 3, mock.Anything).
				Return(&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{IsCompatible: false}, nil).Once()
			d := newModifyPlanData(t, plan, state)
			ctx := protocore.WithPrivateState(ctx, protocore.PrivateValues{})
			require.NoError(t, modifyPlan(ctx, client, d))
			require.NoError(t, checkReplacementPlan(ctx, t, client, plan))
		})
	}

	for _, tc := range []struct {
		name        string
		field       string
		value       any
		destination string
	}{
		{"unknown subject", "subject_name", protocore.Unknown, ""},
		{"unknown type", "schema_type", protocore.Unknown, ""},
		{"unknown payload", "schema", protocore.Unknown, ""},
		{"dynamic references", "references", protocore.Unknown, ""},
		{"referenced schema", "references", unknownVersionRefs, ""},
		{"registry not available", "service_name", "missing", "missing"},
		{"known free subject", "subject_name", "new-subject", "free"},
		{"new subject in another registry", "service_name", "other", "empty registry"},
		{"known compatible subject", "subject_name", "new-subject", "compatible"},
		{"forced replacement", "subject_name", subj, ""},
	} {
		t.Run("protect history before replacement with "+tc.name, func(t *testing.T) {
			t.Parallel()
			plan, state := existing(schemaA, schemaA, nil, nil)
			if tc.field != "schema_type" {
				plan["subject_name"] = "new-subject"
			}
			plan[tc.field] = tc.value
			client := avngen.NewMockClient(t)
			api := client.EXPECT()
			switch tc.destination {
			case "missing":
				missing := avngen.Error{Status: http.StatusNotFound}
				api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, "missing", "new-subject").Return(nil, missing).Once()
				api.ServiceSchemaRegistrySubjects(mock.Anything, proj, "missing").Return(nil, missing).Once()
			case "empty registry":
				api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, "other", "new-subject").Return([]int{}, nil).Once()
				api.ServiceSchemaRegistrySubjects(mock.Anything, proj, "other").Return([]string{}, nil).Once()
				api.ServiceSchemaRegistryCompatibility(mock.Anything, proj, "other", "new-subject", 1, mock.Anything).
					Return(nil, avngen.Error{Status: http.StatusNotFound, Message: "Version 1 not found."}).Once()
			case "free":
				api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, svc, "new-subject").Return(nil, avngen.Error{Status: http.StatusNotFound}).Once()
				api.ServiceSchemaRegistrySubjects(mock.Anything, proj, svc).Return([]string{subj}, nil).Once()
			case "compatible":
				api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, svc, "new-subject").Return([]int{5}, nil).Once()
				api.ServiceSchemaRegistryCompatibility(mock.Anything, proj, svc, "new-subject", 5, mock.Anything).
					Return(&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{IsCompatible: true}, nil).Once()
			}
			api.ServiceSchemaRegistryCompatibility(mock.Anything, proj, svc, subj, 3, mock.Anything).
				Return(&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{IsCompatible: true}, nil).Maybe()
			api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, svc, subj).Return([]int{3, 1}, nil).Once()
			api.ServiceSchemaRegistrySubjectVersionGet(mock.Anything, proj, svc, subj, 3).
				Return(&kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut{Schema: schemaA}, nil).Once()
			api.ServiceSchemaRegistrySubjectVersionGet(mock.Anything, proj, svc, subj, 1).
				Return(&kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut{
					References: []kafkaschemaregistry.ReferenceOut{{Name: "ref", Subject: "dependency", Version: 1}},
				}, nil).Once()
			ctx := protocore.WithPrivateState(ctx, protocore.PrivateValues{})
			require.NoError(t, modifyPlan(ctx, client, newModifyPlanData(t, plan, state)))
			require.ErrorContains(t, checkReplacementPlan(ctx, t, client, plan), "permanently delete")
		})
	}

	t.Run("an unknown type does not bypass destination compatibility", func(t *testing.T) {
		t.Parallel()
		plan, state := existing(schemaA, schemaA, nil, nil)
		plan["subject_name"] = "destination"
		plan["schema_type"] = protocore.Unknown
		client := withoutReferences(t)
		api := client.EXPECT()
		api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, svc, "destination").Return([]int{1}, nil).Once()
		api.ServiceSchemaRegistryCompatibility(mock.Anything, proj, svc, "destination", 1, mock.Anything).
			Return(&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{IsCompatible: false}, nil).Once()
		ctx := protocore.WithPrivateState(ctx, protocore.PrivateValues{})
		require.NoError(t, modifyPlan(ctx, client, newModifyPlanData(t, plan, state)))
		require.ErrorContains(t, checkReplacementPlan(ctx, t, client, plan), "schema is not compatible")
	})

	t.Run("incomplete source history cannot prove deletion is reversible", func(t *testing.T) {
		t.Parallel()
		plan, state := existing("", schemaA, nil, nil)
		plan["subject_name"] = "new-subject"
		plan["schema"] = protocore.Unknown
		client := avngen.NewMockClient(t)
		client.EXPECT().ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, svc, subj).Return([]int{1}, nil).Once()
		ctx := protocore.WithPrivateState(ctx, protocore.PrivateValues{})
		require.NoError(t, modifyPlan(ctx, client, newModifyPlanData(t, plan, state)))
		require.ErrorContains(t, checkReplacementPlan(ctx, t, client, plan), "cannot verify the history")
	})

	t.Run("move reuses an older version at the destination", func(t *testing.T) {
		t.Parallel()
		plan, state := existing(schemaA, schemaA, nil, nil)
		plan["subject_name"] = "destination"
		client := avngen.NewMockClient(t)
		api := client.EXPECT()
		api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, svc, "destination").Return([]int{1, 4}, nil).Once()
		api.ServiceSchemaRegistryCompatibility(mock.Anything, proj, svc, "destination", 4, mock.Anything).
			Return(&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{IsCompatible: false}, nil).Once()
		// The registry renders the same payload differently from the configuration.
		registered := &kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut{Schema: schemaB, SchemaType: kafkaschemaregistry.SchemaTypeAvro}
		api.ServiceSchemaRegistrySubjectVersionsGet(mock.Anything, proj, svc, subj).Return([]int{3}, nil).Once()
		api.ServiceSchemaRegistrySubjectVersionGet(mock.Anything, proj, svc, subj, 3).Return(registered, nil).Twice()
		api.ServiceSchemaRegistrySubjectVersionGet(mock.Anything, proj, svc, "destination", 1).Return(registered, nil).Once()
		d := newModifyPlanData(t, plan, state)
		ctx := protocore.WithPrivateState(ctx, protocore.PrivateValues{})
		require.NoError(t, modifyPlan(ctx, client, d))
		require.NoError(t, checkReplacementPlan(ctx, t, client, plan))
		require.Empty(t, d.Get("version"))
	})

	t.Run("known empty Avro schema is invalid", func(t *testing.T) {
		t.Parallel()
		plan, state := existing("", schemaA, nil, nil)
		d := newModifyPlanData(t, plan, state)
		require.ErrorContains(t, modifyPlan(ctx, nil, d), "schema validation error")
	})

	t.Run("unknown schema defers validation", func(t *testing.T) {
		t.Parallel()
		plan, state := existing("", schemaA, nil, nil)
		plan["schema"] = protocore.Unknown
		d := newModifyPlanData(t, plan, state)
		require.NoError(t, modifyPlan(ctx, nil, d))
		require.Equal(t, 0, d.Get("version"))
	})

	t.Run("unknown payload with references can be registered", func(t *testing.T) {
		refs := []any{map[string]any{"name": "a", "subject": "s", "version": 1}}
		plan, state := existing("", schemaA, refs, nil)
		plan["schema"] = protocore.Unknown
		plan["schema_type"] = "JSON"
		d := newModifyPlanData(t, plan, state)
		ctx := protocore.WithPrivateState(ctx, protocore.PrivateValues{})
		require.NoError(t, modifyPlan(ctx, nil, d))
		require.NoError(t, checkReplacementPlan(ctx, t, withoutReferences(t), plan))
	})

	for _, tc := range []struct {
		name, planType, stateType string
		sdkImport, replace        bool
		wantErr, replacementErr   string
	}{
		{name: "configured type change replaces", planType: "AVRO", stateType: "PROTOBUF", replace: true},
		{name: "incompatible type change preserves the subject", planType: "AVRO", stateType: "PROTOBUF", replace: true, replacementErr: "schema is not compatible"},
		{name: "SDKv2 import without a type stays", planType: "PROTOBUF", stateType: ""},
		{name: "first type change of an SDKv2 import fails", planType: "AVRO", stateType: "PROTOBUF", sdkImport: true, wantErr: "refresh-only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plan, state := existing(schemaA, schemaA, nil, nil)
			plan["schema_type"], state["schema_type"] = tc.planType, tc.stateType
			d := newModifyPlanData(t, plan, state)
			private := protocore.PrivateValues{}
			if tc.sdkImport {
				private[sdkImportKey] = []byte("true")
			}
			ctx := protocore.WithPrivateState(ctx, private)
			client := avngen.NewMockClient(t)
			if tc.replace {
				client = withoutReferences(t)
				client.EXPECT().ServiceSchemaRegistryCompatibility(mock.Anything, proj, svc, subj, 3, &kafkaschemaregistry.ServiceSchemaRegistryCompatibilityIn{
					Schema: schemaA, SchemaType: kafkaschemaregistry.SchemaTypeAvro,
				}).Return(&kafkaschemaregistry.ServiceSchemaRegistryCompatibilityOut{IsCompatible: tc.replacementErr == ""}, nil).Once()
			}
			err := modifyPlan(ctx, client, d)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.replace, slices.Contains(d.RequiresReplaceKeys(), "schema_type"))
			if tc.replace {
				err := checkReplacementPlan(ctx, t, client, plan)
				if tc.replacementErr != "" {
					require.ErrorContains(t, err, tc.replacementErr)
				} else {
					require.NoError(t, err)
				}
			}
		})
	}
}

func TestExpandReferences(t *testing.T) {
	t.Parallel()

	// Get drops values unknown at plan time, like the version of "c".
	refs, err := expandReferences([]any{
		map[string]any{"name": "b", "subject": "s", "version": 1},
		map[string]any{"name": "a", "subject": "s", "version": 2},
		map[string]any{"name": "c", "subject": "s"},
	})
	require.NoError(t, err)
	require.Equal(
		t,
		[]kafkaschemaregistry.ReferenceIn{
			{Name: "a", Subject: "s", Version: 2},
			{Name: "b", Subject: "s", Version: 1},
			{Name: "c", Subject: "s"},
		},
		refs,
	)
}

func TestCreateView(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := avngen.NewMockClient(t)
	post := client.EXPECT().
		ServiceSchemaRegistrySubjectVersionPost(ctx, "p", "s", "subj", mock.Anything).
		Return(7, nil).
		Once()
	client.EXPECT().
		ServiceSchemaRegistrySubjectVersionsGet(ctx, "p", "s", "subj").
		Return([]int{1}, nil).
		Once()
	client.EXPECT().
		ServiceSchemaRegistrySubjectVersionGet(ctx, "p", "s", "subj", 1).
		Return(&kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut{Id: 7, Version: 1}, nil).
		Once()
	client.EXPECT().
		ServiceSchemaRegistrySubjectConfigPut(
			ctx,
			"p",
			"s",
			"subj",
			&kafkaschemaregistry.ServiceSchemaRegistrySubjectConfigPutIn{Compatibility: kafkaschemaregistry.CompatibilityTypeFull},
		).
		Return(kafkaschemaregistry.CompatibilityTypeFull, nil).
		Once().
		NotBefore(post)

	d, err := protocore.NewData(
		resourceSchemaInternal(),
		Resource.IdentityFields, protocore.WithPlan(map[string]any{
			"project":             "p",
			"service_name":        "s",
			"subject_name":        "subj",
			"schema_type":         "AVRO",
			"schema":              `{"type":"string"}`,
			"compatibility_level": "FULL",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, createView(ctx, client, d))
	require.Equal(t, 1, d.Get("version"))
	require.Equal(t, "p/s/subj", d.ID())
}

func TestUpdateView(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	// newData returns an existing resource whose plan sets the schema and compatibility level.
	newData := func(t *testing.T, schema, compatibility string) *protocore.Data {
		t.Helper()
		state := map[string]any{
			"id":                  "p/s/subj",
			"project":             "p",
			"service_name":        "s",
			"subject_name":        "subj",
			"version":             3,
			"schema_type":         "AVRO",
			"schema":              `{"type":"string"}`,
			"compatibility_level": "FORWARD",
		}
		plan := maps.Clone(state)
		plan["schema"] = schema
		plan["compatibility_level"] = compatibility
		// Unknown, as when the schema was unknown at plan time.
		delete(plan, "version")
		d, err := protocore.NewData(
			resourceSchemaInternal(),
			Resource.IdentityFields, protocore.WithPlan(plan), protocore.WithState(state),
		)
		require.NoError(t, err)
		return d
	}

	t.Run("formatting only", func(t *testing.T) {
		t.Parallel()
		d := newData(t, `{ "type": "string" }`, "FORWARD")
		require.ErrorIs(t, updateView(ctx, nil, d), protocore.ErrNoChanges)
	})

	t.Run("compatibility only", func(t *testing.T) {
		t.Parallel()
		// The mock fails on any other call, e.g., registering a new version.
		client := avngen.NewMockClient(t)
		client.EXPECT().
			ServiceSchemaRegistrySubjectConfigPut(
				ctx,
				"p",
				"s",
				"subj",
				&kafkaschemaregistry.ServiceSchemaRegistrySubjectConfigPutIn{Compatibility: kafkaschemaregistry.CompatibilityTypeFull},
			).
			Return(kafkaschemaregistry.CompatibilityTypeFull, nil).
			Once()
		d := newData(t, `{"type":"string"}`, "FULL")
		require.NoError(t, updateView(ctx, client, d))
		require.Equal(t, 3, d.Get("version"))
	})
}

// A saved plan can outlive the subject override under which it was checked.
// A new schema version cannot be rolled back by restoring the old level.
func TestUpdateViewPolicyDrift(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, level string
		readErr     error
		want        string
	}{
		{name: "changed level", level: "FULL", want: "compatibility level changed"},
		{name: "new override", want: "compatibility level changed"},
		{name: "read failed", level: "FULL", readErr: avngen.Error{Status: http.StatusServiceUnavailable}, want: "unable to read subject compatibility"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			state := map[string]any{
				"id": "p/s/orders", "project": "p", "service_name": "s", "subject_name": "orders",
				"schema_type": "AVRO", "version": 1,
				"schema": `{"name":"Order","type":"record","fields":[{"name":"id","type":"string"}]}`,
			}
			if tc.level != "" {
				state["compatibility_level"] = tc.level
			}
			plan := maps.Clone(state)
			plan["schema"] = `{"name":"Order","type":"record","fields":[{"name":"id","type":"string"},{"name":"amount","type":"long","default":0}]}`
			delete(plan, "version")
			d, err := Resource.NewData(protocore.WithState(state), protocore.WithPlan(plan))
			require.NoError(t, err)
			client := avngen.NewMockClient(t)
			client.EXPECT().ServiceSchemaRegistrySubjectConfigGet(ctx, "p", "s", "orders",
				[][2]string{kafkaschemaregistry.ServiceSchemaRegistrySubjectConfigGetGlobalDefaultFallback(false)}).
				Return(kafkaschemaregistry.CompatibilityType("NONE"), tc.readErr).Once()
			client.EXPECT().ServiceSchemaRegistrySubjectVersionPost(ctx, "p", "s", "orders", mock.Anything).
				Return(0, avngen.Error{Status: http.StatusForbidden}).Maybe()
			err = updateView(ctx, client, d)
			client.AssertNumberOfCalls(t, "ServiceSchemaRegistrySubjectVersionPost", 0)
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestReadViewPlannedCompatibility(t *testing.T) {
	t.Parallel()

	const payload = `{"type":"string"}`
	client := avngen.NewMockClient(t)
	api := client.EXPECT()
	api.ServiceGet(mock.Anything, "p", "kafka").
		Return(&service.ServiceGetOut{UserConfig: map[string]any{"schema_registry": true}}, nil).Maybe()
	api.ServiceSchemaRegistrySubjectVersionGet(mock.Anything, "p", "kafka", "orders", 2).
		Return(&kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut{Schema: payload, Version: 2}, nil).Twice()
	api.ServiceSchemaRegistrySubjectConfigGet(mock.Anything, "p", "kafka", "orders", mock.Anything).
		Return(kafkaschemaregistry.CompatibilityType("FULL"), nil).Twice()

	config := map[string]any{"compatibility_level": "NONE", "schema": payload}
	for _, planned := range []string{"FULL", "NONE"} {
		d, err := Resource.NewData(protocore.WithConfig(config, config), protocore.WithPlan(map[string]any{
			"project": "p", "service_name": "kafka", "subject_name": "orders",
			"schema": payload, "version": 2, "compatibility_level": planned,
		}))
		require.NoError(t, err)
		ctx := protocore.WithPrivateState(t.Context(), protocore.PrivateValues{})
		err = readView(ctx, client, d)
		if planned == "FULL" {
			// ignore_changes kept FULL even though the raw config contains NONE.
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, protocore.ErrRefreshStateDesired)
			require.Equal(t, "NONE", d.Get("compatibility_level"))
		}
	}
}

func TestReadView_preservesConfiguredSchemaFormatting(t *testing.T) {
	t.Parallel()

	const (
		project     = "test-project-kafkaschema-readview"
		serviceName = "test-service-kafkaschema-readview"
		subjectName = "orders/v1"
		importID    = project + "/" + serviceName + "/" + subjectName
	)
	ctx := context.Background()
	mockClient := avngen.NewMockClient(t)
	notFound := avngen.Error{Status: http.StatusNotFound, Message: "not found"}

	mockClient.EXPECT().
		ServiceGet(ctx, project, serviceName).
		Return(&service.ServiceGetOut{UserConfig: map[string]any{"schema_registry": true}}, nil).
		Maybe()
	mockClient.EXPECT().
		ServiceSchemaRegistrySubjectVersionGet(ctx, project, serviceName, subjectName, 3).
		Return(&kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut{
			Schema:  `{"type":"string"}`,
			Version: 3,
		}, nil).
		Once()
	mockClient.EXPECT().
		ServiceSchemaRegistrySubjectConfigGet(mock.Anything, project, serviceName, subjectName, mock.Anything).
		Return(kafkaschemaregistry.CompatibilityType(""), notFound).
		Once()

	stateSchema := `{ "type": "string" }`
	d, err := protocore.NewData(
		resourceSchemaInternal(),
		Resource.IdentityFields, protocore.WithState(map[string]any{
			"id":           importID,
			"project":      project,
			"service_name": serviceName,
			"subject_name": subjectName,
			"version":      3,
			"schema":       stateSchema,
		}),
	)
	require.NoError(t, err)
	require.NoError(t, readView(ctx, mockClient, d))
	require.Equal(t, stateSchema, d.Get("schema"))
	require.Equal(t, importID, d.ID())
	require.Equal(t, "AVRO", d.Get("schema_type"))
	require.Empty(t, d.Get("compatibility_level"))
	require.Empty(t, d.Get("references"))
}

func TestReadView_registeredVersion(t *testing.T) {
	t.Parallel()

	const (
		configured = "syntax = \"proto3\";\n// An order.\nmessage Order { string id = 1; }"
		rendered   = "syntax = \"proto3\";\n\nmessage Order {\n  string id = 1;\n}\n"
	)
	registered := &kafkaschemaregistry.ServiceSchemaRegistrySubjectVersionGetOut{
		Id: 7, Version: 3, Schema: rendered, SchemaType: kafkaschemaregistry.SchemaTypeProtobuf,
	}
	stale := *registered
	stale.Schema = configured
	for _, tc := range []struct {
		name       string
		registered []byte
		stateType  string
		wantSchema string
		sdkImport  bool
	}{
		{name: "keeps the configured schema of the registered version", registered: registeredVersion(registered), stateType: "PROTOBUF", wantSchema: configured},
		{name: "reads a schema registered elsewhere", stateType: "PROTOBUF", wantSchema: rendered},
		{name: "forgets the previous registration when refresh replaces the text", registered: registeredVersion(&stale), stateType: "PROTOBUF", wantSchema: rendered},
		{name: "marks an SDKv2 state without a type", registered: registeredVersion(registered), wantSchema: configured, sdkImport: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			private := protocore.PrivateValues{registeredKey: tc.registered}
			ctx := protocore.WithPrivateState(t.Context(), private)
			client := avngen.NewMockClient(t)
			client.EXPECT().
				ServiceGet(ctx, "p", "s").
				Return(&service.ServiceGetOut{UserConfig: map[string]any{"schema_registry": true}}, nil).
				Once()
			client.EXPECT().
				ServiceSchemaRegistrySubjectVersionGet(ctx, "p", "s", "subj", 3).
				Return(registered, nil).
				Once()
			client.EXPECT().
				ServiceSchemaRegistrySubjectConfigGet(ctx, "p", "s", "subj", mock.Anything).
				Return(kafkaschemaregistry.CompatibilityTypeFull, nil).
				Once()

			d, err := protocore.NewData(
				resourceSchemaInternal(),
				Resource.IdentityFields, protocore.WithState(map[string]any{
					"id":           "p/s/subj",
					"project":      "p",
					"service_name": "s",
					"subject_name": "subj",
					"version":      3,
					"schema_type":  tc.stateType,
					"schema":       configured,
				}),
			)
			require.NoError(t, err)
			require.NoError(t, readView(ctx, client, d))
			require.Equal(t, tc.wantSchema, d.Get("schema"))
			if tc.wantSchema == rendered {
				require.Empty(t, private[registeredKey])
			}
			require.Equal(t, "PROTOBUF", d.Get("schema_type"))
			require.Equal(t, tc.sdkImport, len(private[sdkImportKey]) > 0)
		})
	}
}
