// Copyright (c) 2026 Aiven, Helsinki, Finland. https://aiven.io/

package validators

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var reAivenName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// AivenName validates a project or service name in a resource reference.
func AivenName() validator.String {
	return stringvalidator.RegexMatches(reAivenName, "must be non-empty and contain only ASCII letters, digits, hyphens and underscores")
}
