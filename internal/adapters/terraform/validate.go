package terraform

import (
	"errors"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// addValidateErrors reports the error of Hub.Validate: a broken schema rule on its attribute, which the
// message names too, as Terraform can't always point at it, e.g. at an absent field.
func addValidateErrors(diags *diag.Diagnostics, sch *protocore.Schema, err error) {
	if err == nil {
		return
	}
	var rules protocore.RuleErrors
	if !errors.As(err, &rules) {
		diags.AddError("failed to validate config", err.Error())
		return
	}
	for _, e := range rules {
		if e.Path == "" {
			diags.AddError("Invalid Configuration", e.Message)
		} else {
			p := attributePath(sch, e.Path)
			diags.AddAttributeError(p, "Invalid Attribute Value", p.String()+": "+e.Message)
		}
	}
}

// attributePath converts a protocore path, e.g. "block.0.name", to a Terraform one.
// A set element has no index, so a path into a set stops at the set.
func attributePath(sch *protocore.Schema, key string) path.Path {
	p := path.Empty()
	for _, part := range strings.Split(key, ".") {
		if sch == nil {
			return p
		}
		switch sch.Type {
		case protocore.SchemaTypeSet:
			return p
		case protocore.SchemaTypeList:
			i, _ := strconv.Atoi(part)
			p, sch = p.AtListIndex(i), sch.Items
		case protocore.SchemaTypeMap:
			p, sch = p.AtMapKey(part), sch.Items
		default:
			p, sch = p.AtName(part), sch.Properties[part]
		}
	}
	return p
}
