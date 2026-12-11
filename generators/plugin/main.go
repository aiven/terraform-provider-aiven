package main

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dave/jennifer/jen"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/samber/lo"
	"golang.org/x/tools/imports"
	"gopkg.in/yaml.v3"
)

func init() {
	imports.LocalPrefix = projectPackagePrefix
}

const (
	openAPIPath      = "openapi.json"
	definitionsPath  = "./definitions"
	openAPIPatchPath = definitionsPath + "/.openapi_patch.yml"
	examplesDir      = "examples"
	importFileName   = "import.sh" // Terraform import command for the documentation page
)

// sensitiveFields is a list of field names that should be marked as sensitive by default
// even if not marked in the definitions list.
var sensitiveFields = []string{
	"access_cert",
	"access_key",
	"private_key",
	"password",
	"password_wo",
	"service_uri",
}

// serviceTypes groups Aiven service identifiers (and their aliases) for
// pruneCrossGroupFields: e.g. `mysql_grants` is dropped from aiven_pg_user.
var serviceTypes = [][]string{
	{"cassandra"},
	{"clickhouse"},
	{"flink"},
	{"grafana"},
	{"influxdb"},
	{"kafka"},
	{"m3aggregator"},
	{"m3db"},
	{"mysql"},
	{"opensearch", "os", "elasticsearch", "es"},
	{"pg", "postgres", "postgresql"},
	{"redis"},
	{"thanos"},
	{"valkey"},
}

// cloudTypes groups cloud providers (with aliases) for pruneCrossGroupFields:
// e.g. an `azure_*` field is dropped from aiven_aws_privatelink.
var cloudTypes = [][]string{
	{"aws", "amazon"},
	{"azure"},
	{"digitalocean", "do"},
	{"gcp", "google"},
	{"oracle", "oci"},
}

func main() {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: ""})

	err := exec()
	if err != nil {
		println(err.Error())
		os.Exit(1)
	}
}

func exec() error {
	// Loads OpenAPIDoc with the patch
	doc, err := readOpenAPIDoc(openAPIPath, openAPIPatchPath)
	if err != nil {
		return err
	}

	// Loads the definitions (yaml files)
	definitions, err := listDefinitionFiles(definitionsPath)
	switch {
	case err != nil:
		return fmt.Errorf("could not list definitions: %w", err)
	case len(definitions) == 0:
		return fmt.Errorf("no definitions found in %s", definitionsPath)
	}

	// Ref targets are generated first, so their examples are cached for the dependents.
	ordered, err := resolveRefs(definitions)
	if err != nil {
		return err
	}

	// Generates files
	for _, def := range ordered {
		log.Info().Str("file", def.fileName).Msg("generating")
		err := genDefinition(doc, def)
		if err != nil {
			return fmt.Errorf("could not generate package %q: %w", def.fileName, err)
		}
	}

	// Generates constructor for the provider
	provider := newFile(providerFilePkg)
	for _, entity := range listEntityTypes() {
		// Tells the generator to not assign redundant alias to the import
		provider.ImportName(entity.Import(entityPackage), string(entity))
		genEntityProvider(provider, entity, definitions)
	}

	providerPath := genFilePath(providerFilePath, providerFileName)
	err = saveGoFile(provider, providerPath)
	if err != nil {
		return fmt.Errorf("could not save file %s: %w", providerPath, err)
	}

	registryPath := genFilePath(registryFilePath, registryFileName)
	err = os.MkdirAll(registryFilePath, os.ModePerm)
	if err != nil {
		return fmt.Errorf("could not create directory %s: %w", registryFilePath, err)
	}

	err = saveGoFile(genRegistry(definitions), registryPath)
	if err != nil {
		return fmt.Errorf("could not save file %s: %w", registryPath, err)
	}

	return nil
}

const (
	// typeName resource and datasource name, e.g. typeName = "aiven_foo_bar"
	typeName = "typeName"

	// typeNamePrefix is a prefix for the resource and datasource names: aiven_pg, aiven_kafka, etc.
	typeNamePrefix = "aiven_"

	viewFileName     = "view"
	schemaFileName   = "schema"
	providerFilePkg  = "plugin"
	providerFileName = "provider"
	providerFilePath = "internal/plugin"
	registryFilePkg  = "registry"
	registryFileName = "registry"
	registryFilePath = "internal/protocore/registry"

	// tfDir is the subpackage of a service package with its Terraform half.
	tfDir = "tf"
)

// genDefinition generates the tool-neutral zz_view.go and zz_schema.go in the service package,
// and the Terraform zz_resource.go and zz_datasource.go in its tf subpackage.
func genDefinition(doc *OpenAPIDoc, def *Definition) error {
	if def.Resource == nil && def.Datasource == nil {
		return fmt.Errorf("resource %q has no resource or datasource defined", def.fileName)
	}

	// Stores datasource and resource functions in separate files because they have different imports
	files := map[entityType]*SchemaMeta{
		resourceType:   def.Resource,
		datasourceType: def.Datasource,
	}

	// Some operations must be done once: when either resource or datasource is generated
	doOnce := true

	// The neutral schemas of both entities share a file
	pkgName := goPkgName(def.Location())
	schemaFile := newFile(pkgName)

	// The Terraform options and validators of each entity, rendered by genViews
	var tfCodes map[entityType][]jen.Code
	for _, entity := range sortedKeys(files) {
		resDat := files[entity]
		if resDat == nil {
			// Resource or datasource is not defined
			continue
		}

		scope := &Scope{
			OpenAPI:     doc,
			Definition:  def,
			CurrentMeta: resDat,
		}

		root, err := createRootItem(scope)
		if err != nil {
			return err
		}

		root.Name = def.ShortName()

		// Datasource-only schema overlay. Applied on a deep copy of the root
		// (which has already had base-schema merged and recalcDeep run) so
		// schema rendering and examples see the override-aware tree without
		// touching the base root used for shared view generation.
		renderRoot, err := applySchemaOverride(def, resDat, root)
		if err != nil {
			return fmt.Errorf("apply schemaOverride: %w", err)
		}

		schema, err := genSchema(def, entity, renderRoot)
		if err != nil {
			return err
		}

		schemaSimple, err := genSchemaInternal(def, entity, renderRoot)
		if err != nil {
			return err
		}

		location := def.Location()
		tfLocation := filepath.Join(location, tfDir)
		err = os.MkdirAll(tfLocation, os.ModePerm)
		if err != nil {
			return fmt.Errorf("could not create directory %s: %w", tfLocation, err)
		}

		if doOnce {
			doOnce = false
			var codes []jen.Code

			// Renders the resourceName constant
			codes = append(codes, jen.Const().Id(typeName).Op("=").Lit(def.typeName))

			// Generates views
			if def.ClientHandler != "" {
				var views []jen.Code
				views, tfCodes, err = genViews(def, root)
				if err != nil {
					return fmt.Errorf("could not generate views: %w", err)
				}

				codes = append(codes, views...)
			}

			viewFile := newFile(
				pkgName,
				avnGenHandlerPackage+def.ClientHandler,
				entity.Import(entityValidatorPkgFmt),
			)
			for _, v := range codes {
				viewFile.Add(v).Line()
			}

			viewFilePath := genFilePath(location, viewFileName)
			err = saveGoFile(viewFile, viewFilePath)
			if err != nil {
				return fmt.Errorf("could not save file %s: %w", viewFilePath, err)
			}
		}

		isResource := entity.isResource()
		if isResource {
			def.resourceRoot = renderRoot
			if !resDat.DisableExample {
				def.refExample, err = newRefExample(def, renderRoot, resDat.RefDepth)
				if err != nil {
					return fmt.Errorf("could not generate ref example: %w", err)
				}
			}
		} else {
			def.datasourceRoot = renderRoot
		}

		schemaFile.Add(schemaSimple)

		filePath := genFilePath(tfLocation, entity)
		file := newFile(
			tfDir,
			entity.Import(schemaPackageFmt),
			entity.Import(planmodifierPackageFmt),
			entity.Import(timeoutsPackageFmt),
		)
		file.ImportName(def.Import(), pkgName)
		file.Add(schema)
		for _, v := range tfCodes[entity] {
			file.Add(v).Line()
		}
		err = saveGoFile(file, filePath)
		if err != nil {
			return fmt.Errorf("could not save file %s: %w", filePath, err)
		}

		// The docs and the examples belong to the SDK resource until it is migrated
		isSDK, err := isSDKEntity(entity, def.typeName)
		if err != nil {
			return err
		}
		if isSDK {
			continue
		}

		// Generates import.sh file
		if isResource {
			importDir := filepath.Join(examplesDir, "resources", def.typeName)
			err := os.MkdirAll(importDir, os.ModePerm)
			if err != nil {
				return fmt.Errorf("could not create directory %s: %w", importDir, err)
			}

			importData := importCommand(def, root)

			err = os.WriteFile(filepath.Join(importDir, importFileName), []byte(importData), 0o644)
			if err != nil {
				return fmt.Errorf("could not write file %s: %w", filepath.Join(importDir, importFileName), err)
			}

		}

		if !resDat.DisableExample {
			// Datasource examples are located in "data-source"
			entityString := strings.ReplaceAll(entity.String(), "data", "data-")

			exampleDir := filepath.Join(examplesDir, entityString+"s", def.typeName)
			err := os.MkdirAll(exampleDir, os.ModePerm)
			if err != nil {
				return fmt.Errorf("could not create directory %s: %w", exampleDir, err)
			}
			exampleBytes, err := exampleRoot(def, entity, renderRoot)
			if err != nil {
				return fmt.Errorf("could not generate example: %w", err)
			}

			filePath := filepath.Join(exampleDir, entityString+".tf")
			err = os.WriteFile(filePath, exampleBytes, 0o644)
			if err != nil {
				return fmt.Errorf("could not write file %s: %w", filePath, err)
			}
		}

		docBytes, err := genDoc(def, entity, renderRoot, resDat)
		if err != nil {
			return fmt.Errorf("could not generate documentation for %q: %w", def.typeName, err)
		}
		if docBytes != nil {
			docDir := docOutputDir(entity)
			if err := os.MkdirAll(docDir, os.ModePerm); err != nil {
				return fmt.Errorf("could not create directory %s: %w", docDir, err)
			}
			docPath := filepath.Join(docDir, docFileName(def))
			if err := os.WriteFile(docPath, docBytes, 0o644); err != nil {
				return fmt.Errorf("could not write file %s: %w", docPath, err)
			}
		}
	}

	schemaPath := genFilePath(def.Location(), schemaFileName)
	if err := saveGoFile(schemaFile, schemaPath); err != nil {
		return fmt.Errorf("could not save file %s: %w", schemaPath, err)
	}

	// Persist cross-group drops into the YAML's `remove:` so they are
	// visible and the regular remove-list path handles them next run.
	if err := persistPrunedRemoves(def); err != nil {
		return fmt.Errorf("could not persist pruned removes for %q: %w", def.fileName, err)
	}

	return nil
}

// generatedFileFormat file prefix similar to Kubebuilder for Kubernetes.
// This pushes them down in file listings and makes them easier to identify visually.
const generatedFileFormat = "zz_%s.go"

// genFilePath generates prefixed file name
func genFilePath[T ~string](location string, name T) string {
	return filepath.Join(location, fmt.Sprintf(generatedFileFormat, name))
}

var reNonAlphaNum = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func goPkgName(s string) string {
	return reNonAlphaNum.ReplaceAllString(strings.ToLower(filepath.Base(s)), "")
}

// saveGoFile renders a jennifer file, formats imports with goimports, and writes it.
func saveGoFile(file *jen.File, path string) error {
	src, err := imports.Process("", []byte(file.GoString()), nil)
	if err != nil {
		return fmt.Errorf("format imports: %w", err)
	}

	return os.WriteFile(path, src, 0o644)
}

// newFile creates a new file with the given package name, imports, and copyrights.
func newFile(pkgName string, extraImports ...string) *jen.File {
	file := jen.NewFile(pkgName)
	file.HeaderComment(fmt.Sprintf("Copyright (c) %d Aiven, Helsinki, Finland. https://aiven.io/", time.Now().Year()))
	file.HeaderComment("Code generated by user config generator. DO NOT EDIT.")

	// Generic imports
	imports := getUntypedImports()
	imports = append(imports, extraImports...)

	// Go-imports will remove unused imports
	for _, imp := range getTypedImports() {
		for k := range typingMapping() {
			imports = append(imports, getTypedImport(k, imp))
		}
	}

	// This is unnecessary, but it removes aliases in the imports
	for _, p := range imports {
		file.ImportName(p, filepath.Base(p))
	}
	// avngen is alias we use for go-client-codegen
	file.ImportAlias(avnGenPackage, "avngen")
	return file
}

func createRootItem(scope *Scope) (*Item, error) {
	pkg := scope.Definition
	root := &Item{
		Properties: make(map[string]*Item),
		Required:   true,
		Type:       SchemaTypeObject,
	}

	// Initializes the map
	for _, op := range pkg.Operations {
		err := fromOperationID(scope, op, root)
		if err != nil {
			return nil, fmt.Errorf("operationID %s: %w", op.ID, err)
		}
	}

	err := addUserConfigs(scope, root)
	if err != nil {
		return nil, err
	}

	// Overwrites the fields with the ones from the config
	if scope.CurrentMeta != nil {
		root.Description = or(scope.CurrentMeta.Description, root.Description)
		root.TerraformDescription = or(scope.CurrentMeta.TerraformDescription, root.TerraformDescription)
		root.DeprecationMessage = or(scope.CurrentMeta.DeprecationMessage, root.DeprecationMessage)
	}

	// Resources can be protected against deletion.
	if scope.Definition.Resource != nil {
		_, ok := root.Properties["termination_protection"]
		if ok {
			// If spec comes with termination_protection, it means it exists in the API.
			// But we can still add a client-side protection for early feedback.
			scope.Definition.Resource.TerminationProtection = true
		} else if scope.Definition.Resource.TerminationProtection {
			// Field is not defined in the schema.
			// This means, it is a client-side protection against deletion.
			// Adds it to the schema user has not defined it.
			_, ok := scope.Definition.Schema["termination_protection"]
			if !ok {
				if scope.Definition.Schema == nil {
					scope.Definition.Schema = make(map[string]*Item)
				}

				scope.Definition.Schema["termination_protection"] = &Item{
					Type:               SchemaTypeBoolean,
					Optional:           true,
					Default:            false,
					DeprecationMessage: "Instead, use [`prevent_destroy`](https://developer.hashicorp.com/terraform/tutorials/state/resource-lifecycle#prevent-resource-deletion)",
					Description:        "Client-side deletion protection that prevents the resource from being deleted by Terraform. **Resource can still be deleted in the Aiven Console**",
				}
			}
		}
	}

	// Patches the schema and creates new properties
	for k, v := range scope.Definition.Schema {
		err = fillOptionalFields(root, v, k)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		root.Properties[k], err = mergeItem(root, root.Properties[k], v)
		if err != nil {
			return nil, fmt.Errorf("can't create item %q: %w", k, err)
		}
	}

	// The user can't change a fixed value, the state keeps the one read back
	for _, v := range root.Properties {
		if fixed, ok := scope.Definition.FixedValue(v.JSONName); ok {
			v.Example = fixed
			v.OverrideRequired = or(v.OverrideRequired, new(false))
			v.OverrideOptional = or(v.OverrideOptional, new(false))
			v.OverrideComputed = or(v.OverrideComputed, new(true))
			v.OverrideForceNew = or(v.OverrideForceNew, new(false))
			v.OverrideUseStateForUnknown = or(v.OverrideUseStateForUnknown, new(true))
		}
	}

	// Adds the 'id' field if missing
	idField, idExists := root.Properties["id"]
	if !idExists {
		if len(pkg.IdentityFields) == 0 {
			return nil, fmt.Errorf("no 'id' field found and no identityFields defined")
		}

		idField = &Item{
			Name:       "id",
			JSONName:   "id",
			Type:       SchemaTypeString,
			Properties: make(map[string]*Item),
			Virtual:    true,
			Computed:   true,
			Parent:     root,
		}
		root.Properties["id"] = idField
	}

	idField.IDAttribute = true
	if idField.Description == "" && len(pkg.IdentityFields) != 0 {
		if len(pkg.IdentityFields) > 1 {
			idField.Description = fmt.Sprintf("Resource ID composed as: `%s`", filepath.Join(pkg.IdentityFields...))
		} else {
			idField.Description = fmt.Sprintf("Resource ID, equal to `%s`.", pkg.IdentityFields[0])
		}
	}

	err = recalcDeep(scope.Definition, root)
	if err != nil {
		return nil, err
	}
	keepUserConfigState(root)

	// Marks ID fields.
	// The virtual "id" is not inferred by UsesStateForUnknown, so it is set here.
	idField.OverrideUseStateForUnknown = or(idField.OverrideUseStateForUnknown, new(true))
	for i, v := range pkg.IdentityFields {
		if _, ok := root.Properties[v]; !ok {
			keys := sortedKeys(root.Properties)
			return nil, fmt.Errorf("ID field %q not found in: %s", v, strings.Join(keys, ", "))
		}
		root.Properties[v].IDAttribute = true
		root.Properties[v].IDAttributePosition = i

		// When a part of the ID can be updated, we can't use "state for unknown" plan modifier,
		// because we don't know its new value beforehand.
		// This applies to virtual ID only,
		// because custom id (e.g. "organization_id") has already been calculated
		// or modified using "UseStateForUnknown" field.
		if scope.Definition.Operations.AppearsInHandler(root.Properties[v].AppearsIn, OperationUpdate, RequestBody) {
			idField.OverrideUseStateForUnknown = new(false)
		}
	}

	// Skip cross-cloud pruning on service-owned resources: they may legitimately
	// expose cloud-prefixed fields (e.g. `aws_*` on an `aiven_pg_*` resource).
	if !pruneCrossGroupFields(scope.Definition, root, serviceTypes) {
		pruneCrossGroupFields(scope.Definition, root, cloudTypes)
	}

	return root, nil
}

// pruneCrossGroupFields drops root properties whose name tokens belong
// to a different group than def.typeName. Each inner slice is one group
// of aliases. ID-participating fields are left alone. Dropped entries
// are recorded on def.prunedFields (first non-empty description wins,
// so resource and datasource passes merge cleanly). Returns true iff
// anything was pruned.
func pruneCrossGroupFields(def *Definition, root *Item, groups [][]string) bool {
	tokenGroup := make(map[string]int)
	for i, g := range groups {
		for _, tok := range g {
			tokenGroup[tok] = i
		}
	}

	own := make(map[int]bool)
	for _, tok := range strings.Split(def.typeName, "_") {
		if gi, ok := tokenGroup[tok]; ok {
			own[gi] = true
		}
	}
	if len(own) == 0 {
		return false
	}

	pruned := false
	for name, item := range root.Properties {
		if item.IDAttribute {
			continue
		}
		for _, tok := range strings.Split(name, "_") {
			gi, ok := tokenGroup[tok]
			if !ok {
				continue
			}
			if !own[gi] {
				if def.prunedFields == nil {
					def.prunedFields = map[string]string{}
				}
				if def.prunedFields[item.JSONPath()] == "" {
					def.prunedFields[item.JSONPath()] = item.Description
				}
				delete(root.Properties, name)
				pruned = true
				break
			}
		}
	}
	// Local flag, not len(def.prunedFields): datasource runs before
	// resource, so a cumulative check would skip resource's cloudTypes
	// pass if its serviceTypes pass drops nothing.
	return pruned
}

// persistPrunedRemoves appends def.prunedFields (deduped) to the
// definition's top-level `remove:` list.
func persistPrunedRemoves(def *Definition) error {
	if len(def.prunedFields) == 0 {
		return nil
	}
	path := filepath.Join(definitionsPath, def.fileName)
	return writeBackYAMLFile(path, func(root *yaml.Node) error {
		appendUniqueScalars(findOrCreateSeq(root, "remove"), def.prunedFields)
		return nil
	})
}

// validateResultToKey fails when the client returns the response as an object:
// it unwraps single-property responses only.
func validateResultToKey(operation *Operation, response *OASchema) error {
	if operation.ResultToKey == "" {
		return nil
	}
	if n := len(response.Properties); n != 1 {
		return fmt.Errorf("resultToKey: the response has %d properties, the client returns it as an object; remove resultToKey", n)
	}
	return nil
}

func fromOperationID(scope *Scope, operation *Operation, root *Item) error {
	path, err := getOperationPath(scope, operation.ID)
	if err != nil {
		return err
	}

	// If the operation is experimental and user has not overridden the beta flag.
	if path.Experimental && scope.Definition.Beta == nil {
		scope.Definition.Beta = lo.ToPtr(true)
	}

	root.Description = path.Summary
	err = fromParameter(scope, operation, root, path)
	if err != nil {
		return err
	}

	if path.Request.Content.ApplicationJSON.Schema.Ref != "" {
		request, err := scope.OpenAPI.getComponentRef(path.Request.Content.ApplicationJSON.Schema.Ref)
		if err != nil {
			return fmt.Errorf("request schema: %w", err)
		}

		ap := scope.Definition.Operations.AppearsInID(operation.ID, operation.Type, RequestBody)
		err = fromSchema(scope, operation, root, request, ap)
		if err != nil {
			return err
		}

		err = loadExamples(root, path.Request.Content.ApplicationJSON.Example)
		if err != nil {
			return err
		}

		operation.Request = request
	}

	if path.Response.OK.Content.ApplicationJSON.Schema.Ref != "" {
		response, err := scope.OpenAPI.getComponentRef(path.Response.OK.Content.ApplicationJSON.Schema.Ref)
		if err != nil {
			return fmt.Errorf("response schema: %w", err)
		}

		// These fields are reserved for errors
		delete(response.Properties, "message")
		delete(response.Properties, "errors")

		response, err = resolvePagination(scope, path, operation, response)
		if err != nil {
			return err
		}

		err = validateResultToKey(operation, response)
		if err != nil {
			return err
		}

		if operation.ResultKey != "" {
			for _, key := range strings.Split(operation.ResultKey, "/") {
				rsp, ok := response.Properties[key]
				if !ok {
					return fmt.Errorf("resultKey %q not found", operation.ResultKey)
				}
				if rsp.Type == SchemaTypeArray {
					rsp = rsp.Items
				}
				response = rsp
			}
		}

		// Ops with resultIDField only resolve the primary id, so their response shape must
		// not pollute the root schema; we still record operation.Response for the view.
		if operation.ResultIDField == "" {
			ap := scope.Definition.Operations.AppearsInID(operation.ID, operation.Type, ResponseBody)
			err = fromSchema(scope, operation, root, response, ap)
			if err != nil {
				return err
			}

			err = loadExamples(root, path.Response.OK.Content.ApplicationJSON.Example)
			if err != nil {
				return err
			}
		}

		operation.Response = response
	}
	return nil
}

// reTFName allows only TF acceptable characters
var reTFName = regexp.MustCompile(`[^a-zA-Z0-9_]+`)

func newItem(scope *Scope, parent *Item, name string, s *OASchema, required bool, appearsIn AppearsIn, hoistedFrom string) (*Item, error) {
	// Item bounds are ints. Integer bounds round inward, which is exact,
	// number bounds round outward, so no valid value is rejected.
	isInteger := s.Type == SchemaTypeInteger
	item := &Item{
		Parent: parent,
		// Adds "AppearsIn" from the parent to the item.
		// A field appears in the parent, and must inherit its properties.
		// So a ForceNew field won't be Computed at the same time.
		AppearsIn: parent.AppearsIn | appearsIn,

		// Keeps TF names consistent
		Name:                reTFName.ReplaceAllString(name, "_"),
		JSONName:            or(s.jsonName, name),
		HoistedFrom:         hoistedFrom,
		DeprecationMessage:  s.deprecation,
		ConflictsWith:       s.conflictsWith,
		Type:                s.Type,
		Description:         s.Description,
		DescriptionConflict: s.descriptionConflict,
		Default:             s.Default,
		DocExample:          s.Example,
		MinItems:            s.MinItems,
		MaxItems:            s.MaxItems,
		MinLength:           s.MinLength,
		MaxLength:           s.MaxLength,
		Minimum:             numberToInt(s.Minimum, isInteger),
		Maximum:             numberToInt(s.Maximum, !isInteger),
		Format:              s.Format,
		Pattern:             s.Pattern,
		ForceNew:            s.CreateOnly || s.CreateOnlyExt,
		Sensitive:           s.Sensitive || s.SensitiveExt,
		Nullable:            s.Nullable,
		Required:            required,
		Properties:          make(map[string]*Item),
		Enum: lo.Filter(s.Enum, func(item any, _ int) bool {
			switch fmt.Sprint(item) {
			case "", "null", "<nil>":
				return false
			}
			return true
		}),
	}

	if parent.InUserConfig() && isLegacyUserConfigName(name) {
		item.Name = strings.ReplaceAll(name, ".", "__dot__")
	}

	// Renames it to match the definition.
	newName, ok := scope.Definition.Rename[item.JSONPath()]
	switch {
	case ok && hoistedFrom != "":
		return nil, fmt.Errorf("rename: hoisted field %q can't be renamed", item.JSONPath())
	case ok:
		item.Name = newName
	}

	// User configs flag secrets with "x-_secure", as SDKv2 does
	if !parent.InUserConfig() && slices.Contains(sensitiveFields, item.Name) {
		item.Sensitive = true
	}

	if parent.InUserConfig() {
		item.Description = userConfigDescription(s)

		// A default would reset the options removed from the config, which SDKv2 never did
		item.DocDefault, item.Default = item.Default, nil

		// SDKv2 user configs have lists
		if item.Type == SchemaTypeArray && !isUserConfigSet(item) {
			item.Type = SchemaTypeArrayOrdered
		}

		// Lets older provider versions manage new versions
		if strings.HasSuffix(item.Name, "_version") {
			item.DocEnum, item.Enum = item.Enum, nil
		}
	}

	// A user config description might be the title already
	if description, deprecation, ok := cutDeprecated(s.Description, s.Title); ok {
		item.Description = description
		item.DeprecationMessage = deprecation
	}

	return item, nil
}

func fromSchemaProperty(scope *Scope, operation *Operation, parent *Item, thisName string, thisSchema *OASchema, appearsIn AppearsIn, hoistedFrom string, required bool) error {
	thisItem, err := newItem(scope, parent, thisName, thisSchema, required, appearsIn, hoistedFrom)
	if err != nil {
		return err
	}

	// With the patching workaround we have,
	// it is important to not rely on the schema,
	// but on the type explicitly.
	var thisItemsSchema *OASchema
	switch thisSchema.Type {
	case SchemaTypeArray, SchemaTypeArrayOrdered:
		thisItemsSchema = thisSchema.Items
	case SchemaTypeObject:
		additional := thisSchema.AdditionalProperties
		if additional != nil && additional.Schema != nil {
			// If additional properties for maps
			thisItemsSchema = additional.Schema
		} else if v, ok := thisSchema.Properties[anyField]; ok {
			// ANY is a special case is additional properties
			thisItemsSchema = v
		} else if len(thisSchema.Properties) > 0 {
			// A regular object with properties
			err := fromSchema(scope, operation, thisItem, thisSchema, appearsIn)
			if err != nil {
				return err
			}
			if err := setItemVariants(thisItem, thisSchema); err != nil {
				return fmt.Errorf("%s: %w", thisName, err)
			}
		} else if additional == nil || additional.Allowed {
			// A free-form map, or a map with invalid schema
			thisItemsSchema = &OASchema{Type: SchemaTypeString}
		}
		// Otherwise, "additionalProperties: false" leaves an object without fields
	}

	// Either array item or additional properties
	thisItemsSchema, err = scope.OpenAPI.resolveSchema(thisItemsSchema)
	if err != nil {
		return fmt.Errorf("%s items: %w", thisName, err)
	}
	if thisItemsSchema != nil {
		// Array or Map items
		thisItem.Items, err = newItem(scope, thisItem, thisItem.Name, thisItemsSchema, thisItem.Required, appearsIn, "")
		if err != nil {
			return err
		}
		err = fromSchema(scope, operation, thisItem.Items, thisItemsSchema, appearsIn)
		if err != nil {
			return err
		}
		if err := setItemVariants(thisItem.Items, thisItemsSchema); err != nil {
			return fmt.Errorf("%s items: %w", thisName, err)
		}
	}

	return addProperty(scope, parent, thisItem)
}

func fromSchema(scope *Scope, operation *Operation, parent *Item, parentSchema *OASchema, appearsIn AppearsIn) error {
	properties := parentSchema.Properties
	if parent.InUserConfig() {
		properties = userConfigProperties(properties)
	}

	for _, thisName := range sortedKeys(properties) {
		thisSchema, err := scope.OpenAPI.resolveRef(properties[thisName])
		if err != nil {
			return fmt.Errorf("%s: %w", thisName, err)
		}

		if len(thisSchema.OneOf) > 0 && scope.Definition.UserConfigDiscriminator != "" && parent.IsRoot() {
			scope.userConfigs = append(scope.userConfigs, &userConfigSource{
				operation: operation,
				name:      thisName,
				schema:    thisSchema,
				appearsIn: appearsIn,
			})
			continue
		}

		// Skips the removed fields before merging their variants, which may not merge,
		// e.g., the service types of "services/user_config" of aiven_service_list
		probe := &Item{Parent: parent, Name: thisName, JSONName: or(thisSchema.jsonName, thisName)}
		removed, err := scope.Definition.IsRemoved(probe.JSONPath())
		if err != nil {
			return err
		}
		if removed {
			continue
		}

		// Other "oneOf" are merged or free-form objects
		thisSchema, err = scope.OpenAPI.resolveSchema(thisSchema)
		if err != nil {
			return fmt.Errorf("%s: %w", thisName, err)
		}

		if parent.IsRoot() {
			if _, ok := scope.Definition.Hoist[thisName]; ok {
				if thisSchema.Type != SchemaTypeObject || len(thisSchema.Properties) == 0 {
					return fmt.Errorf("hoist %q: schema must be an object with properties", thisName)
				}
				objRequired := slices.Contains(parentSchema.Required, thisName)
				for _, childName := range sortedKeys(thisSchema.Properties) {
					match, err := scope.Definition.IsHoisted(thisName, childName)
					if err != nil {
						return err
					}
					if !match {
						continue
					}
					childSchema, err := scope.OpenAPI.resolveRef(thisSchema.Properties[childName])
					if err != nil {
						return fmt.Errorf("%s: %w", childName, err)
					}
					childSchema, err = scope.OpenAPI.resolveSchema(childSchema)
					if err != nil {
						return fmt.Errorf("%s: %w", childName, err)
					}
					childRequired := operation.Type == OperationCreate && appearsIn&RequestBody > 0 && objRequired && slices.Contains(thisSchema.Required, childName)
					if err := fromSchemaProperty(scope, operation, parent, childName, childSchema, appearsIn, thisName, childRequired); err != nil {
						return err
					}
				}
				continue
			}
		}

		required := operation.Type == OperationCreate && appearsIn&RequestBody > 0 && slices.Contains(parentSchema.Required, thisName)
		if err := fromSchemaProperty(scope, operation, parent, thisName, thisSchema, appearsIn, "", required); err != nil {
			return err
		}
	}

	return nil
}

// setItemVariants sets the variants of the merged schema, see OpenAPIDoc.mergeVariants,
// with the names of the attributes the item has.
func setItemVariants(item *Item, s *OASchema) error {
	names := make(map[string]string, len(item.Properties))
	for _, v := range item.Properties {
		names[v.JSONName] = v.Name
	}
	attrs := func(keys []string) []string {
		return slices.Sorted(slices.Values(lo.FilterMap(keys, func(k string, _ int) (string, bool) {
			n, ok := names[k]
			return n, ok
		})))
	}

	for _, v := range s.variants {
		if a := attrs(v.properties); len(a) > 0 {
			item.Variants = append(item.Variants, &Variant{Title: v.title, Attributes: a, Required: attrs(v.required)})
		}
	}

	// One variant is a plain object
	if len(item.Variants) < 2 {
		item.Variants = nil
		return nil
	}
	item.AnyVariant = s.anyVariant

	// No configuration fits exactly one of two equal variants
	vs := item.Variants
	for i, a := range lo.Ternary(s.anyVariant, nil, vs) {
		for _, b := range vs[i+1:] {
			if slices.Equal(a.Attributes, b.Attributes) && slices.Equal(a.Required, b.Required) {
				return fmt.Errorf("%s and %s have the same attributes", a.Title, b.Title)
			}
		}
	}

	// The attributes all variants have and none requires don't tell them apart,
	// so the docs list them once. Unless a variant would have none left
	shared := lo.Without(
		lo.Intersect(lo.Map(vs, func(v *Variant, _ int) []string { return v.Attributes })...),
		lo.FlatMap(vs, func(v *Variant, _ int) []string { return v.Required })...,
	)
	if lo.EveryBy(vs, func(v *Variant) bool { return len(lo.Without(v.Attributes, shared...)) > 0 }) {
		for _, v := range vs {
			v.Attributes = lo.Without(v.Attributes, shared...)
		}
	}
	return nil
}

func fromParameter(scope *Scope, operation *Operation, parent *Item, path *OAPath) error {
	appearsIn := scope.Definition.Operations.AppearsInID(operation.ID, operation.Type, PathParameter)
	queryParams := make(map[string]bool)
	for _, param := range path.Parameters {
		p, err := scope.OpenAPI.getParameterRef(param.Ref)
		if err != nil {
			return err
		}

		if p.In != "path" {
			// Query parameters aren't fields, but can be set with Operation.QueryParams
			queryParams[p.Name] = p.In == "query"
			continue
		}

		p.Schema.Description = p.Description
		prop, err := newItem(scope, parent, p.Name, p.Schema, p.Required, appearsIn, "")
		if err != nil {
			return err
		}
		err = addProperty(scope, parent, prop)
		if err != nil {
			return err
		}
	}

	for _, k := range sortedKeys(operation.QueryParams) {
		if !queryParams[k] {
			return fmt.Errorf("queryParams: %q is not a query parameter", k)
		}
	}
	if _, ok := operation.QueryParams["include_secrets"]; ok {
		return fmt.Errorf("queryParams: use includeSecrets instead of include_secrets")
	}
	if operation.IncludeSecrets && !queryParams["include_secrets"] {
		return fmt.Errorf("includeSecrets: the operation has no include_secrets query parameter")
	}
	return nil
}

func getOperationPath(scope *Scope, operationID OperationID) (*OAPath, error) {
	for _, pathKey := range sortedKeys(scope.OpenAPI.Paths) {
		path := scope.OpenAPI.Paths[pathKey]
		for _, methodKey := range sortedKeys(path) {
			method := path[methodKey]
			if method.OperationID == string(operationID) {
				return method, nil
			}
		}
	}

	return nil, fmt.Errorf("operationID %s not found", operationID)
}

func addProperty(scope *Scope, parent, prop *Item) error {
	removed, err := scope.Definition.IsRemoved(prop.JSONPath())
	if err != nil {
		return err
	}

	if removed {
		return nil
	}

	// Definition items have nil properties
	if parent.Properties == nil {
		parent.Properties = make(map[string]*Item)
	}

	existing := parent.Properties[prop.Name]
	if existing != nil && existing.HoistedFrom != prop.HoistedFrom {
		return fmt.Errorf("field %q: hoisted from %q collides with root field", prop.Name, prop.HoistedFrom)
	}

	parent.Properties[prop.Name], err = mergeItem(parent, parent.Properties[prop.Name], prop)
	return err
}

// listDefinitionFiles returns go file names
func listDefinitionFiles(dir string) ([]*Definition, error) {
	pattern := regexp.MustCompile(`^aiven_[a-z_]+\.yml$`)
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	defs := make([]*Definition, 0)
	for _, file := range files {
		name := file.Name()
		if file.IsDir() || !pattern.MatchString(name) {
			continue
		}

		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("could not open definition file %q: %w", name, err)
		}

		// "include: .service_user.yml" puts the definition on top of the shared one, see mergeYAML
		var doc map[string]any
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("could not parse definition file %q: %w", name, err)
		}
		if include, ok := doc["include"].(string); ok {
			delete(doc, "include")
			baseData, err := os.ReadFile(filepath.Join(dir, include))
			if err != nil {
				return nil, fmt.Errorf("definition %q: could not open include %q: %w", name, include, err)
			}
			var base map[string]any
			if err := yaml.Unmarshal(baseData, &base); err != nil {
				return nil, fmt.Errorf("definition %q: could not parse include %q: %w", name, include, err)
			}
			if base == nil {
				return nil, fmt.Errorf("definition %q: include %q must contain a YAML map", name, include)
			}
			data, err = yaml.Marshal(mergeYAML(base, doc))
			if err != nil {
				return nil, err
			}
		}

		// Marshals yaml files with a little validation
		def := new(Definition)
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		err = dec.Decode(def)
		if err != nil {
			return nil, fmt.Errorf("could not parse definition file %q: %w", name, err)
		}
		def.fileName = name
		def.typeName = strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))

		// At most one datasourceLookup read op so DatasourceLookupOp stays a single-op getter.
		var lookupOp *Operation
		for _, op := range def.Operations {
			if op.Type != OperationRead || op.DisableView || !op.DatasourceLookup {
				continue
			}
			if lookupOp != nil {
				return nil, fmt.Errorf(
					"definition %q: multiple datasourceLookup read operations are not supported (found %q and %q)",
					name, lookupOp.ID, op.ID,
				)
			}
			lookupOp = op
		}

		defs = append(defs, def)
	}

	return defs, nil
}

// mergeYAML puts src on top of dst: maps are merged, lists appended, other values replaced, e.g.
//
//	dst: {remove: [a], schema: {plan: {computed: true}}, version: 1}
//	src: {remove: [b], schema: {plan: {optional: true}}, version: 2}
//	out: {remove: [a, b], schema: {plan: {computed: true, optional: true}}, version: 2}
func mergeYAML(dst, src map[string]any) map[string]any {
	for k, v := range src {
		switch v := v.(type) {
		case map[string]any:
			if d, ok := dst[k].(map[string]any); ok {
				dst[k] = mergeYAML(d, v)
				continue
			}
		case []any:
			if d, ok := dst[k].([]any); ok {
				dst[k] = append(d, v...)
				continue
			}
		}
		dst[k] = v
	}
	return dst
}

// deepCopyItem returns a deep copy of item via a yaml round-trip. Every Item
// field carries a yaml tag — user-facing names for user-settable fields and
// underscore-prefixed names for runtime state — so the round-trip preserves
// the full state without enumerating fields by hand. Parent is the only field
// excluded from serialization (it forms a cycle) and is re-wired after
// unmarshal by setParents.
func deepCopyItem(item *Item) (*Item, error) {
	if item == nil {
		return nil, nil
	}
	data, err := yaml.Marshal(item)
	if err != nil {
		return nil, fmt.Errorf("deep copy marshal: %w", err)
	}
	cp := &Item{}
	if err := yaml.Unmarshal(data, cp); err != nil {
		return nil, fmt.Errorf("deep copy unmarshal: %w", err)
	}
	setParents(cp, nil)
	return cp, nil
}

// setParents walks the (newly-copied) tree and re-wires the Parent pointers
// to point at the parents within the new tree.
func setParents(item, parent *Item) {
	if item == nil {
		return
	}
	item.Parent = parent
	for _, child := range item.Properties {
		setParents(child, item)
	}
	setParents(item.Items, item)
	setParents(item.AdditionalProperties, item)
}

// applySchemaOverride deep-copies root, merges meta.SchemaOverride entries on
// top of the copy and re-runs recalcDeep so override-introduced values settle.
// Every touched attribute (whether newly added or re-declaring a base-schema /
// API entry) is tagged with the internal FromSchemaOverride flag so the
// datasource branch of Item.IsRequired/IsOptional/IsComputed honours the
// user-set values rather than the entity-aware default rules. The original
// root is left untouched. When meta or its SchemaOverride is empty, root is
// returned as-is.
func applySchemaOverride(def *Definition, meta *SchemaMeta, root *Item) (*Item, error) {
	if meta == nil || len(meta.SchemaOverride) == 0 {
		return root, nil
	}

	root, err := deepCopyItem(root)
	if err != nil {
		return nil, fmt.Errorf("deep copy root: %w", err)
	}
	for k, v := range meta.SchemaOverride {
		if err := fillOptionalFields(root, v, k); err != nil {
			return nil, fmt.Errorf("schemaOverride %s: %w", k, err)
		}
		merged, err := mergeItem(root, root.Properties[k], v)
		if err != nil {
			return nil, fmt.Errorf("can't merge schemaOverride %q: %w", k, err)
		}
		merged.FromSchemaOverride = true
		root.Properties[k] = merged
	}

	if err := recalcDeep(def, root); err != nil {
		return nil, fmt.Errorf("recalc after schemaOverride: %w", err)
	}
	return root, nil
}

func mergeItem(parent, a, b *Item) (*Item, error) {
	switch {
	case a == nil && b == nil:
		return nil, nil // Both are nil, nothing to merge
	case b == nil:
		a.Parent = parent
		return a, nil
	case a == nil:
		// For creating items from the definition
		a = &Item{
			Name:        b.Name,
			JSONName:    b.JSONName,
			HoistedFrom: b.HoistedFrom,
			Type:        b.Type,
			Properties:  make(map[string]*Item),
		}
	}

	var err error
	for k, v := range b.Properties {
		a.Properties[k], err = mergeItem(a, a.Properties[k], v)
		if err != nil {
			return nil, err
		}
	}

	a.Items, err = mergeItem(a, a.Items, b.Items)
	if err != nil {
		return nil, err
	}

	// Takes min/max from the request body if not present in 'a'
	// Must be done before AppearsIn is merged
	if !a.AppearsIn.Contains(RequestBody) && b.AppearsIn.Contains(RequestBody) {
		a.Minimum = b.Minimum
		a.Maximum = b.Maximum
	} else if b.AppearsIn == 0 {
		// User defined values in definition.yml
		if b.Minimum != 0 {
			a.Minimum = b.Minimum
		}
		if b.Maximum != 0 {
			a.Maximum = b.Maximum
		}
	}

	// Prefers user description from the definition file
	if b.Description != "" && b.AppearsIn == 0 {
		a.Description, a.DescriptionConflict = b.Description, ""
	} else {
		a.Description = orLonger(a.Description, b.Description)
		a.DescriptionConflict = cmp.Or(a.DescriptionConflict, b.DescriptionConflict)
	}

	a.TerraformDescription = or(b.TerraformDescription, a.TerraformDescription)

	a.Parent = parent
	a.AppearsIn |= b.AppearsIn
	if b.HoistedFrom != "" {
		a.HoistedFrom = b.HoistedFrom
	}
	a.Type = or(b.Type, a.Type) // In case user overrides the type
	a.Required = a.Required || b.Required
	a.Optional = a.Optional || b.Optional
	a.Computed = a.Computed || b.Computed
	a.ForceNew = a.ForceNew || b.ForceNew
	a.Sensitive = a.Sensitive || b.Sensitive
	if b.DeprecationMessage != "" && b.AppearsIn == 0 {
		a.DeprecationMessage = b.DeprecationMessage
	} else {
		a.DeprecationMessage = orLonger(a.DeprecationMessage, b.DeprecationMessage)
	}
	if len(b.Enum) > 0 && b.AppearsIn == 0 {
		// User defined values in definition.yml replace the OpenAPI enum
		a.Enum = b.Enum
	} else {
		a.Enum = mergeSlices(a.Enum, b.Enum)
	}
	for _, v := range b.EnumExclude {
		// Fails on a typo, or when the API drops the value and the definition can drop it too
		if !slices.Contains(a.Enum, v) {
			return nil, fmt.Errorf("%s: enumExclude value %q is not in the enum", a.Name, v)
		}
	}
	a.Enum = lo.Without(a.Enum, b.EnumExclude...)
	a.DocEnum = mergeSlices(a.DocEnum, b.DocEnum)
	a.MinItems = max(a.MinItems, b.MinItems)
	a.MaxItems = max(a.MaxItems, b.MaxItems)
	a.MinLength = max(a.MinLength, b.MinLength)
	a.MaxLength = max(a.MaxLength, b.MaxLength)
	a.Format = or(b.Format, a.Format)
	a.Pattern = or(b.Pattern, a.Pattern)

	// An empty collection is a default too, e.g., "default: []"
	if _, ok := b.Default.([]any); ok || !isEmpty(b.Default) {
		a.Default = b.Default
	}

	// The merged item must not carry a default the generator is about to drop.
	// todo: drop in v5.0.0 with Item.DropDefault.
	a.DropDefault = a.DropDefault || b.DropDefault
	if a.DropDefault {
		a.Default = nil
	}

	if !isEmpty(b.Example) {
		a.Example = b.Example
	}
	a.DisableExample = a.DisableExample || b.DisableExample
	a.MinimalExample = a.MinimalExample || b.MinimalExample
	if !isEmpty(b.DocDefault) {
		a.DocDefault = b.DocDefault
	}
	if !isEmpty(b.DocExample) {
		a.DocExample = b.DocExample
	}
	a.Ref = or(b.Ref, a.Ref)
	a.UserConfigType = or(b.UserConfigType, a.UserConfigType)

	// Validators
	a.ConflictsWith = mergeSlices(a.ConflictsWith, b.ConflictsWith)
	a.ExactlyOneOf = mergeSlices(a.ExactlyOneOf, b.ExactlyOneOf)
	a.AtLeastOneOf = mergeSlices(a.AtLeastOneOf, b.AtLeastOneOf)
	a.AlsoRequires = mergeSlices(a.AlsoRequires, b.AlsoRequires)

	// The operations share the schema, so they have the same variants
	switch {
	case len(b.Variants) == 0:
	case len(a.Variants) == 0:
		a.Variants = b.Variants
	case len(a.Variants) != len(b.Variants):
		return nil, fmt.Errorf("%s: the operations have %d and %d variants", a.Name, len(a.Variants), len(b.Variants))
	default:
		for i, v := range a.Variants {
			v.Attributes = slices.Sorted(slices.Values(lo.Union(v.Attributes, b.Variants[i].Attributes)))
			v.Required = slices.Sorted(slices.Values(lo.Union(v.Required, b.Variants[i].Required)))
		}
	}
	a.AnyVariant = a.AnyVariant || b.AnyVariant

	// User overrides that can set "false" values
	a.OverrideSensitive = or(b.OverrideSensitive, a.OverrideSensitive)
	a.OverrideRequired = or(b.OverrideRequired, a.OverrideRequired)
	a.OverrideComputed = or(b.OverrideComputed, a.OverrideComputed)
	a.OverrideOptional = or(b.OverrideOptional, a.OverrideOptional)
	a.OverrideForceNew = or(b.OverrideForceNew, a.OverrideForceNew)
	a.OverrideNullable = or(b.OverrideNullable, a.OverrideNullable)
	a.OverrideUseStateForUnknown = or(b.OverrideUseStateForUnknown, a.OverrideUseStateForUnknown)
	a.EmptyIsNull = a.EmptyIsNull || b.EmptyIsNull
	a.CreateOnly = a.CreateOnly || b.CreateOnly
	a.WriteOnly = a.WriteOnly || b.WriteOnly
	a.FromSchemaOverride = a.FromSchemaOverride || b.FromSchemaOverride

	if a.Name == "" {
		return nil, fmt.Errorf("node doesn't have name set, parent: %q", parent.Name)
	}

	if a.Type == "" {
		return nil, fmt.Errorf("node has empty type, parent: %q", parent.Name)
	}

	return a, nil
}

// recalcDeep sets Computed, Required, Optional, ForceNew, and Sensitive fields
// WARNING: never re-inherit Item.AppearsIn - a parent might exist both in Request and Response.
// But the child might appear only in the Response (as computed field).
// It is OK to inherit AppearsIn from the parent when you create a child node.
// But shouldn't do that after all nodes are merged.
func recalcDeep(def *Definition, item *Item) error {
	if item.DescriptionConflict != "" {
		return fmt.Errorf("%s, set the description in the definition", item.DescriptionConflict)
	}

	in := func(a AppearsIn) bool {
		return item.AppearsIn.Contains(a)
	}
	inOp := func(handler OperationType, source AppearsIn) bool {
		return def.Operations.AppearsInHandler(item.AppearsIn, handler, source)
	}

	item.Required = inOp(OperationCreate, PathParameter) || item.Required && inOp(OperationCreate, RequestBody) // Sometimes field required in GET
	item.Optional = item.Optional || !item.Required && in(RequestBody)
	// Settle ForceNew before AutoComputed to preserve the meaning of config removal:
	// adding Computed can retain prior state where removal previously caused replacement.
	// Explicit Computed and UseStateForUnknown overrides remain valid for ForceNew
	// fields whose contract requires retaining server values, such as Flink parallelism.
	// The OverrideForceNew pass covers the inverse case: fields the generator
	// infers as ForceNew because no declared Update op accepts them, but which
	// are updatable out-of-band (e.g. aiven_mysql_user.authentication is
	// changed via ServiceUserCredentialsModify).
	item.ForceNew = item.ForceNew || (item.Optional || item.Required) && in(CreateHandler) && !inOp(OperationUpdate, RequestBody)
	item.ForceNew = ptrOrDefault(item.OverrideForceNew, item.ForceNew)
	// Order: after Required (isAutoComputedShape reads it) and after ForceNew,
	// before Computed (responseEcho reads AutoComputed). E.g. an enum string the
	// user sets on Create and the server echoes on Read qualifies, so it needs
	// USFU to avoid flapping on refresh.
	item.AutoComputed = item.isAutoComputedShape() &&
		!item.ForceNew &&
		inOp(OperationCreate, RequestBody) &&
		inOp(OperationRead, ResponseBody)
	// Promote to Computed when the server either sets the value (response-only
	// field or schema default) or echoes a scalar the user may configure.
	responseEcho := !item.Required && in(ResponseBody) && (!in(RequestBody) || item.AutoComputed)
	item.Computed = item.Computed || item.Default != nil || responseEcho

	// Overrides that come from the user config
	item.Optional = ptrOrDefault(item.OverrideOptional, item.Optional)
	item.Required = ptrOrDefault(item.OverrideRequired, item.Required)

	// Optional field can't be required
	// If user has set both Required and Optional, TF will complain about it.
	if item.Optional && item.OverrideRequired == nil {
		item.Required = false
	}

	if item.Required {
		// Required field can't be optional
		if item.OverrideOptional == nil {
			item.Optional = false
		}

		// Required field can't be computed
		if item.OverrideComputed == nil {
			item.Computed = false
		}
	}

	item.Sensitive = ptrOrDefault(item.OverrideSensitive, item.Sensitive)
	item.Computed = ptrOrDefault(item.OverrideComputed, item.Computed)
	item.Nullable = ptrOrDefault(item.OverrideNullable, item.Nullable)

	// The plan modifier needs Computed to plan "" for a null config
	if item.EmptyIsNull {
		if item.Type != SchemaTypeString {
			return fmt.Errorf("%s: emptyIsNull needs a string, got %s", item.Name, item.Type)
		}
		item.Computed = true
	}

	if item.CreateOnly && !item.IsRootProperty() {
		return fmt.Errorf("%s: createOnly needs a root field, see the user config ForceNew options", item.Name)
	}

	// The Plugin Framework rejects a default on a non-computed attribute, and an
	// attribute cannot be both required and computed. Some OpenAPI schemas mark a
	// field as required while also giving it a default (e.g. Kafka-native ACL
	// pattern_type/permission_type). Honor the "required" contract and drop the
	// unusable default rather than silently downgrading the field to optional.
	if item.Required && !item.Computed {
		item.Default = nil
	}

	// todo: drop in v5.0.0 with Item.DropDefault.
	if item.DropDefault {
		item.Default = nil
	}

	for k, v := range item.Properties {
		// If parent is computed (sensitive), child must be computed (sensitive) too
		v.Computed = v.Computed || item.Computed
		v.Sensitive = v.Sensitive || item.Sensitive
		v.OverrideUseStateForUnknown = or(v.OverrideUseStateForUnknown, item.OverrideUseStateForUnknown)
		err := recalcDeep(def, v)
		if err != nil {
			return fmt.Errorf("%s property: %w", k, err)
		}
	}

	if item.Items != nil {
		// If parent is computed (sensitive), child must be computed (sensitive) too
		item.Items.Computed = item.Items.Computed || item.Computed
		item.Items.Sensitive = item.Items.Sensitive || item.Sensitive
		item.Items.OverrideUseStateForUnknown = or(item.Items.OverrideUseStateForUnknown, item.OverrideUseStateForUnknown)
		err := recalcDeep(def, item.Items)
		if err != nil {
			return fmt.Errorf("%s items: %w", item.Name, err)
		}
	}

	return nil
}

// fillOptionalFields the definition files have most of the fields optional.
// Fills the gaps.
func fillOptionalFields(parent *Item, item *Item, name string) error {
	item.Parent = parent
	item.Name = or(item.Name, name)
	item.JSONName = or(item.JSONName, name)

	for k, v := range item.Properties {
		err := fillOptionalFields(item, v, k)
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}

	// A map uses "Items" to store the additional properties.
	if item.AdditionalProperties != nil {
		item.Items = item.AdditionalProperties
		item.AdditionalProperties = nil
	}

	if item.Items != nil {
		err := fillOptionalFields(item, item.Items, name)
		if err != nil {
			return fmt.Errorf("%s items: %w", item.Name, err)
		}
	}
	return nil
}

// loadExamples parses examples from the OpenAPI spec and assigns them to the item.
func loadExamples(item *Item, exampleSrc any) error {
	example, ok := castSafely(item.Type, exampleSrc)
	if !ok || isEmpty(example) {
		return nil
	}

	item.Example = example

	switch {
	case len(item.Properties) > 0:
		exampleObject := example.(map[string]any)
		for _, child := range item.Properties {
			err := loadExamples(child, exampleObject[child.JSONName])
			if err != nil {
				return err
			}
		}
	case item.Items != nil:
		exampleList := example.([]any)
		if len(exampleList) > 0 {
			err := loadExamples(item.Items, exampleList[0])
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func castSafely(kind SchemaType, value any) (any, bool) {
	var v any
	var ok bool
	switch kind {
	case SchemaTypeString:
		v, ok = value.(string)
	case SchemaTypeInteger:
		v, ok = value.(int)
	case SchemaTypeNumber:
		v, ok = value.(float64)
	case SchemaTypeBoolean:
		v, ok = value.(bool)
	case SchemaTypeArray, SchemaTypeArrayOrdered:
		v, ok = value.([]any)
	case SchemaTypeObject:
		v, ok = value.(map[string]any)
	}
	return v, ok
}
