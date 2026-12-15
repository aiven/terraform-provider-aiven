package main

import (
	"fmt"
	"maps"
	"slices"

	"github.com/dave/jennifer/jen"
)

const schemaSuffix = "Schema"

func genSchema(def *Definition, entity entityType, item *Item) (jen.Code, error) {
	attrs, err := genAttributes(def, entity, item)
	if err != nil {
		return nil, err
	}

	// We use DeprecationMessage instead of DeprecationMessage
	// to render links and use Markdown formatting
	if item.DeprecationMessage != "" {
		attrs[jen.Id("DeprecationMessage")] = jen.Lit(item.DeprecationMessage)
	}

	desc := fmtDescription(def, entity, item)
	attrs[jen.Id("MarkdownDescription")] = jen.Lit(desc)

	if entity.isResource() && def.Version != nil {
		// Only resources have Version field
		attrs[jen.Id("Version")] = jen.Lit(*def.Version)
	}

	// Schema package depends on the entity type.
	pkg := entityImport(entity.isResource(), schemaPackageFmt)
	funcName := string(entity) + schemaSuffix
	return jen.
		Line().
		Func().
		Id(funcName).
		Params(jen.Id("ctx").Qual("context", "Context")).
		Qual(pkg, "Schema").
		Block(jen.Return(jen.Qual(pkg, "Schema").Values(attrs))), nil
}

// genTimeoutsField generates the timeouts field for the schema.
// The result depends on the entity type and whether legacy timeouts are used.
func genTimeoutsField(isResource bool, def *Definition) jen.Code {
	pkg := entityImport(isResource, timeoutsPackageFmt)
	method := "Block"
	if isResource {
		method = "BlockAll"
		if def.LegacyTimeouts {
			pkg = legacyTimeoutsPackage
		}
	}
	return jen.Qual(pkg, method).Call(jen.Id("ctx"))
}

// genAttributes generates the Attributes field value (map).
func genAttributes(def *Definition, entity entityType, item *Item) (jen.Dict, error) {
	pkg := entity.Import(schemaPackageFmt)
	attrs := make(jen.Dict)
	blocks := make(jen.Dict)

	properties := item.PropertiesByEntity(entity)
	for _, k := range sortedKeys(properties) {
		v := properties[k]
		key := jen.Lit(k)
		switch {
		case v.IsMapNested():
			// There is no Map Block thing, only Map Attribute.
			// https://developer.hashicorp.com/terraform/plugin/framework/handling-data/attributes/map-nested
			value, err := genMapNestedAttribute(def, entity, v)
			if err != nil {
				return nil, err
			}
			attrs[key] = value
		case v.RendersAsAttribute(def, entity):
			value, err := genSetNestedAttribute(def, entity, v)
			if err != nil {
				return nil, err
			}
			attrs[key] = value
		case v.IsNested():
			value, err := genSetNestedBlock(def, entity, v)
			if err != nil {
				return nil, err
			}
			blocks[key] = value
		default:
			var value *jen.Statement
			if v.Items != nil {
				value = jen.Qual(typesPackage, v.Items.TFType()+"Type")
			}

			values, err := genAttributeValues(def, entity, v)
			if err != nil {
				return nil, err
			}

			if value != nil {
				values["ElementType"] = value
			}

			attrs[key] = jen.Qual(pkg, v.TFType()+"Attribute").Values(dictFromMap(values, false))
		}
	}

	if item.IsRoot() && def != nil {
		blocks[jen.Lit("timeouts")] = genTimeoutsField(entity.isResource(), def)
	}

	nested := make(jen.Dict)
	if len(blocks) > 0 {
		nested[jen.Id("Blocks")] = jen.Map(jen.String()).Qual(pkg, "Block").Values(blocks)
	}

	if len(attrs) > 0 {
		nested[jen.Id("Attributes")] = jen.Map(jen.String()).Qual(pkg, "Attribute").Values(attrs)
	}

	return nested, nil
}

func genMapNestedAttribute(def *Definition, entity entityType, item *Item) (jen.Code, error) {
	pkg := entity.Import(schemaPackageFmt)
	values, err := genAttributeValues(def, entity, item)
	if err != nil {
		return nil, err
	}

	nested, err := genAttributes(def, entity, item.Items)
	if err != nil {
		return nil, err
	}
	values["NestedObject"] = jen.Qual(pkg, "NestedAttributeObject").Values(nested)
	return jen.Qual(pkg, "MapNestedAttribute").Values(dictFromMap(values, false)), nil
}

// genSetNestedAttribute renders a read-only collection as a computed attribute,
// see Item.RendersAsAttribute.
func genSetNestedAttribute(def *Definition, entity entityType, item *Item) (jen.Code, error) {
	pkg := entity.Import(schemaPackageFmt)
	values, err := genAttributeValues(def, entity, item)
	if err != nil {
		return nil, err
	}

	// Renders item or array item
	elem := item.Items
	if elem == nil {
		elem = item
	}

	nested, err := genAttributes(def, entity, elem)
	if err != nil {
		return nil, err
	}

	t := "SetNestedAttribute"
	if item.IsObject() || item.IsList() {
		// todo: SingleNestedAttribute for objects in v5.0.0, see Item.TFType.
		t = "ListNestedAttribute"
	}

	// An update plans the whole collection unknown, the nested modifiers can't keep it
	if entity.isResource() && item.UsesStateForUnknown() {
		typedPlanmodifier := fmt.Sprintf(string(planmodifierTypedImport), item.GoType())
		values["PlanModifiers"] = jen.Index().Qual(entity.Import(planmodifierPackageFmt), item.TFType()).
			Values(jen.Qual(typedPlanmodifier, "UseStateForUnknown").Call())
	}

	values["Computed"] = jen.True()
	values["NestedObject"] = jen.Qual(pkg, "NestedAttributeObject").Values(nested)
	return jen.Qual(pkg, t).Values(dictFromMap(values, false)), nil
}

func genSetNestedBlock(def *Definition, entity entityType, item *Item) (jen.Code, error) {
	pkg := entity.Import(schemaPackageFmt)
	values, err := genAttributeValues(def, entity, item)
	if err != nil {
		return nil, err
	}

	// Renders item or array item
	elem := item.Items
	if elem == nil {
		elem = item
	}

	nested, err := genAttributes(def, entity, elem)
	if err != nil {
		return nil, err
	}

	t := "SetNestedBlock"
	if item.IsObject() || item.IsList() {
		t = "ListNestedBlock"
	}

	if entity.isResource() && isUserConfigItems(item) {
		// The schema lives in the service package, the modifier in its tf subpackage.
		schemaInternal := jen.Func().Params().Op("*").Qual(protocorePackage, "Schema").
			Block(jen.Return(jen.Qual(def.Import(), "Resource").Dot("Schema")))
		values["PlanModifiers"] = jen.Index().Qual(entity.Import(planmodifierPackageFmt), item.TFType()).
			Values(jen.Qual(adapterPackage, "UserConfigItemsPlanModifier").Call(schemaInternal))
	}

	// Blocks can't be sensitive, their attributes are (see recalcDeep)
	delete(values, "Sensitive")
	values["NestedObject"] = jen.Qual(pkg, "NestedBlockObject").Values(nested)
	return jen.Qual(pkg, t).Values(dictFromMap(values, false)), nil
}

func genAttributeValues(def *Definition, entity entityType, item *Item) (map[string]jen.Code, error) {
	values := make(map[string]jen.Code)
	description := fmtDescription(def, entity, item)
	if description != "" {
		values["MarkdownDescription"] = jen.Lit(description)
	}

	if item.DeprecationMessage != "" {
		values["DeprecationMessage"] = jen.Lit(item.DeprecationMessage)
	}

	if item.Sensitive {
		values["Sensitive"] = jen.True()
	}

	if entity.isResource() && item.WriteOnly {
		values["WriteOnly"] = jen.True()
	}

	if !item.IsNested() {
		if entity.isResource() {
			// By TFType, as maps are objects too
			typedPlanmodifier := fmt.Sprintf(string(planmodifierTypedImport), item.GoType())
			planModifiers := make([]jen.Code, 0)
			switch {
			case item.ForceNew && item.InUserConfig():
				// An option is unknown when not configured, e.g., admin_password of a new user config block
				planModifiers = append(planModifiers, jen.Qual(typedPlanmodifier, "RequiresReplaceIfConfigured").Call())
			case item.ForceNew:
				planModifiers = append(planModifiers, jen.Qual(typedPlanmodifier, "RequiresReplace").Call())
			}

			if item.UsesStateForUnknown() {
				planModifiers = append(planModifiers, jen.Qual(typedPlanmodifier, "UseStateForUnknown").Call())
			}

			if isUserConfigSet(item) {
				planModifiers = append(planModifiers, jen.Qual(adapterPackage, "IPFilterPlanModifier").Call())
			}

			if item.EmptyIsNull {
				planModifiers = append(planModifiers, jen.Qual(adapterPackage, "EmptyIsNullPlanModifier").Call())
			}

			if len(planModifiers) > 0 {
				values["PlanModifiers"] = jen.Index().Qual(entity.Import(planmodifierPackageFmt), item.TFType()).
					Values(planModifiers...)
			}

		}

		if item.IsRequired(def, entity) {
			values["Required"] = jen.True()
		}

		if item.IsOptional(def, entity) {
			values["Optional"] = jen.True()
		}

		if item.IsComputed(def, entity) {
			values["Computed"] = jen.True()
		}
	}

	if validatesConfig(def, entity, item) && entity.isResource() && item.Default != nil {
		value, err := genDefault(item)
		if err != nil {
			return nil, err
		}
		values["Default"] = value
	}

	if validatesConfig(def, entity, item) && !entity.isResource() {
		if v := newItemRules(def, entity, item).groupValidators(item); len(v) > 0 {
			values["Validators"] = jen.Index().Qual(validatorPackage, item.TFType()).Values(v...)
		}
	}

	return values, nil
}

// genDefault renders a static default. A collection of scalars can only default to empty, e.g., "default: []".
func genDefault(item *Item) (jen.Code, error) {
	pkg := getTypedImport(item.Type, defaultsTypedImport)
	if !item.IsArray() {
		return jen.Qual(pkg, "Static"+item.TFType()).Call(jen.Lit(item.Default)), nil
	}

	if !isEmpty(item.Default) || item.Items.IsNested() {
		return nil, fmt.Errorf("%s: only an empty default of scalars is supported, got %v", item.Name, item.Default)
	}
	elem := jen.Qual(typesPackage, item.Items.TFType()+"Type")
	value := jen.Qual(typesPackage, item.TFType()+"ValueMust").Call(elem, jen.Index().Qual(attrPackage, "Value").Values())
	return jen.Qual(pkg, "StaticValue").Call(value), nil
}

const schemaInternalFmt = "%sSchemaInternal"

func genSchemaInternal(def *Definition, entity entityType, item *Item) (jen.Code, error) {
	var kind string
	switch item.Type {
	case SchemaTypeObject:
		kind = "SchemaTypeObject"
		if item.IsMap() {
			kind = "SchemaTypeMap"
		}
	case SchemaTypeArray:
		kind = "SchemaTypeSet"
	case SchemaTypeArrayOrdered:
		kind = "SchemaTypeList"
	case SchemaTypeString:
		kind = "SchemaTypeString"
	case SchemaTypeInteger:
		kind = "SchemaTypeInt"
	case SchemaTypeNumber:
		kind = "SchemaTypeFloat"
	case SchemaTypeBoolean:
		kind = "SchemaTypeBool"
	}

	params := jen.Dict{
		jen.Id("Type"): jen.Qual(protocorePackage, kind),
	}
	if item.Items != nil {
		items, err := genSchemaInternal(def, entity, item.Items)
		if err != nil {
			return nil, err
		}
		params[jen.Id("Items")] = items
	}

	if entity.isResource() && max(numberToInt(item.Minimum, true), item.MinItems, item.MinLength) > 0 {
		params[jen.Id("ZeroNotAllowed")] = jen.True()
	}

	if entity.isResource() && item.IsRequired(def, entity) {
		params[jen.Id("Required")] = jen.True()
		if item.Nullable {
			params[jen.Id("Nullable")] = jen.True()
		}
	}

	if entity.isResource() && item.IsScalar() && !item.Required && item.DocDefault != nil && inUserConfigItem(item) {
		value := item.DocDefault
		if f, ok := value.(float64); ok && item.Type == SchemaTypeInteger {
			value = int(f)
		}
		params[jen.Id("Default")] = jen.Lit(value)
	}

	properties := make(jen.Dict)
	for k, v := range item.PropertiesByEntity(entity) {
		prop, err := genSchemaInternal(def, entity, v)
		if err != nil {
			return nil, err
		}
		properties[jen.Lit(k)] = prop
	}

	// The API doesn't set an emptyIsNull field: removing it is a change, see ResourceData.Expand
	if item.IsComputed(def, entity) && !(entity.isResource() && item.EmptyIsNull) {
		params[jen.Id("Computed")] = jen.True()
	}

	if entity.isResource() && item.IsComputed(def, entity) && item.IsReadOnly(def, entity) {
		params[jen.Id("ReadOnly")] = jen.True()
	}

	if item.RendersAsAttribute(def, entity) {
		params[jen.Id("IsAttribute")] = jen.True()
	}

	if item.HoistedFrom != "" {
		params[jen.Id("HoistedFrom")] = jen.Lit(item.HoistedFrom)
	}

	if entity.isResource() && item.CreateOnly {
		params[jen.Id("CreateOnly")] = jen.True()
	}

	if entity.isResource() && item.WriteOnly {
		params[jen.Id("WriteOnly")] = jen.True()
	}

	s := jen.Op("&").Qual(protocorePackage, "Schema")
	p := jen.Map(jen.String()).Op("*").Qual(protocorePackage, "Schema")
	if len(properties) > 0 {
		if item.IsRoot() {
			timeout := s.Clone().Values(jen.Dict{
				jen.Id("Type"): jen.Qual(protocorePackage, "SchemaTypeString"),
			})
			timeouts := jen.Dict{
				jen.Lit("read"): timeout,
			}
			if entity.isResource() {
				timeouts[jen.Lit("create")] = timeout
				timeouts[jen.Lit("update")] = timeout
				timeouts[jen.Lit("delete")] = timeout

				if def.LegacyTimeouts {
					timeouts[jen.Lit("default")] = timeout
				}
			}

			properties[jen.Lit("timeouts")] = s.Clone().Values(jen.Dict{
				jen.Id("Type"):       jen.Qual(protocorePackage, "SchemaTypeObject"),
				jen.Id("Properties"): p.Clone().Values(timeouts),
			})
		}
		params[jen.Id("Properties")] = p.Clone().Values(properties)
	}

	if !item.IsRoot() && item.IsObject() && !item.Parent.IsArray() && !item.Parent.IsMap() {
		params = jen.Dict{
			jen.Id("Type"):     jen.Qual(protocorePackage, "SchemaTypeList"),
			jen.Id("Items"):    s.Clone().Values(params),
			jen.Id("IsObject"): jen.True(),
		}

		if item.IsComputed(def, entity) {
			params[jen.Id("Computed")] = jen.True()
		}

		if entity.isResource() && item.IsComputed(def, entity) && item.IsReadOnly(def, entity) {
			params[jen.Id("ReadOnly")] = jen.True()
		}

		if item.RendersAsAttribute(def, entity) {
			params[jen.Id("IsAttribute")] = jen.True()
		}

		if entity.isResource() && item.UserConfigType != "" {
			params[jen.Id("IsUserConfig")] = jen.True()
		}
	}

	// See terraform.ExpandUserConfig
	if item.InUserConfig() && item.UserConfigType == "" && item.Parent.Items != item {
		if item.JSONName != item.Name {
			params[jen.Id("JSONName")] = jen.Lit(item.JSONName)
		}
		if item.ForceNew {
			params[jen.Id("CreateOnly")] = jen.True()
		}
	}

	// Set on the field, i.e., the list of a single object, not on its items
	isItems := item.Parent != nil && item.Parent.Items == item
	if !isItems {
		if desc := descriptionBuilder(def, entity, item, false).BuildNeutral(); desc != "" {
			params[jen.Id("Description")] = jen.Lit(desc)
		}
	}

	if !item.IsRoot() && !isItems {
		var rules itemRules
		if validatesConfig(def, entity, item) {
			rules = newItemRules(def, entity, item)
		}
		siblings := item.Parent.PropertiesByEntity(entity)
		for _, name := range slices.Concat(rules.conflictsWith, rules.exactlyOneOf, rules.atLeastOneOf, rules.alsoRequires) {
			if _, ok := siblings[name]; !ok {
				return nil, fmt.Errorf("%s: a field group names %q, which isn't a sibling field", item.Name, name)
			}
		}
		if !entity.isResource() {
			// A data source lookup is Terraform's only: its groups are validators, see groupValidators.
			rules.conflictsWith, rules.exactlyOneOf, rules.atLeastOneOf, rules.alsoRequires = nil, nil, nil, nil
		}
		for _, name := range rules.alsoRequires {
			if terraformOnly(siblings[name]) && !terraformOnly(item) {
				return nil, fmt.Errorf("%s: requires %q, which only Terraform has", item.Name, name)
			}
		}
		maps.Copy(params, rules.schemaParams())
		if terraformOnly(item) {
			params[jen.Id("TerraformOnly")] = jen.True()
		}
	}

	scalarItems := isItems && item.Parent.IsArray() && item.IsScalar() && item.Type != SchemaTypeBoolean
	if scalarItems && len(item.Enum) > 0 && validatesConfig(def, entity, item.Parent) {
		params[jen.Id("Enum")] = enumValues(item.Enum)
	}

	if entity.isResource() && item.ForceNew && !item.InUserConfig() && !item.IsNested() && !isItems {
		params[jen.Id("ForceNew")] = jen.True()
	}

	if item.Sensitive {
		params[jen.Id("Sensitive")] = jen.True()
	}

	sch := s.Clone().Values(params)
	if !item.IsRoot() {
		return sch, nil
	}

	f := jen.Func().
		Id(fmt.Sprintf(schemaInternalFmt, entity)).
		Params().Op("*").Qual(protocorePackage, "Schema").
		Block(jen.Return(sch))
	return f, nil
}
