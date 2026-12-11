package common

import (
	"os"
	"strconv"
)

// IncludeSecretsEnv set to false makes the reads return redacted secrets.
const IncludeSecretsEnv = "AIVEN_INCLUDE_SECRETS"

// ReadSecrets tells if Terraform reads secrets: true unless IncludeSecretsEnv is false.
func ReadSecrets() bool {
	v, err := strconv.ParseBool(os.Getenv(IncludeSecretsEnv))
	return err != nil || v
}
