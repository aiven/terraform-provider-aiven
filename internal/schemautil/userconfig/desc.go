package userconfig

import (
	"fmt"
	"strconv"
	"strings"
)

// EntityType is a type that represents the type of an entity.
type EntityType int

const (
	// Resource is a constant that represents the resource entity type.
	Resource EntityType = iota
	// DataSource is a constant that represents the data source entity type.
	DataSource
	PossibleValuesPrefix        = "The possible value"
	EnumPrefix                  = "Enum: "
	LimitedAvailabilityMarker   = "limited availability stage and may change without notice"
	LimitedAvailabilityMessage  = "To enable this feature, contact the [sales team](http://aiven.io/contact)."
	LimitedAvailabilityText     = "This %[1]s is in the " + LimitedAvailabilityMarker + ". " + LimitedAvailabilityMessage
	BetaLimitedAvailabilityText = "This feature is in the limited availability stage and may change without notice. To enable this feature, contact the [sales team](http://aiven.io/contact). Once it's enabled, set the `PROVIDER_AIVEN_ENABLE_BETA` environment variable to use the %[1]s."
	BetaText                    = "This %[1]s is in the beta stage and may change without notice. Set the `PROVIDER_AIVEN_ENABLE_BETA` environment variable to use the %[1]s."

	// The titles open a callout box, see Callout.Wrap. Each takes the entity type.
	BetaTitle                    = "Beta %[1]s"
	LimitedAvailabilityTitle     = "Limited availability %[1]s"
	BetaLimitedAvailabilityTitle = "Beta %[1]s in limited availability"
)

// String is a function that returns the string representation of the entity type.
func (et EntityType) String() string {
	return [...]string{"resource", "data source"}[et]
}

// DescriptionBuilder is a helper to build complex descriptions in a consistent way.
type DescriptionBuilder struct {
	// entityType is the type of the entity that the description is for.
	entityType EntityType
	// base is the base of the description.
	base string
	// withBeta adds a beta availability warning.
	withBeta bool
	// withLimitedAvailability adds a limited availability warning.
	withLimitedAvailability bool
	// withPossibleValues is a flag that indicates if the possible values should be included.
	withPossibleValues []string
	// withMinLen is a flag that indicates if the minimum length should be included.
	withMinLen *int
	// withMaxLen is a flag that indicates if the maximum length should be included.
	withMaxLen *int
	// withMinimum is a flag that indicates if the minimum value should be included.
	withMinimum *int
	// withMaximum is a flag that indicates if the maximum value should be included.
	withMaximum *int
	// withPattern is the regular expression that string values must match.
	withPattern string
	// withFormatHint describes the expected value format.
	withFormatHint string
	// withDefaultValue is a flag that indicates if the default value should be included.
	withDefaultValue any
	// withExample is a sample value, shown only without a default value.
	withExample any
	// withUseReference is a flag that indicates if the reference should be used.
	withUseReference bool
	// withForceNew is a flag that indicates if the force new should be included.
	withForceNew bool

	// TF validators https://developer.hashicorp.com/terraform/plugin/framework/migrating/attributes-blocks/validators-predefined#background
	withRequiredWith, withConflictsWith, withExactlyOneOf, withAtLeastOneOf []string

	// withLookupID and withLookupComposedOf describe a data source lookup contract:
	// users must supply either `withLookupID` or all of `withLookupComposedOf`.
	withLookupID         string
	withLookupComposedOf []string

	// withRemoveMissing removes the resource from the state if it's missing (i.e., if Read() returns an avngen.IsNotFound error).
	withRemoveMissing bool

	deprecationMessage string
}

// Desc is a function that creates a new DescriptionBuilder.
func Desc(base string) *DescriptionBuilder {
	return &DescriptionBuilder{base: base}
}

// MarkAsDataSource is a function that marks the entity whose description is being built as a data source.
//
// All entities are considered resources by default, so this function is only needed when the entity is a data source.
//
// If you want to mark the entity as a resource, you don't need to call any additional functions, and you can proceed
// further with the description building.
func (db *DescriptionBuilder) MarkAsDataSource() *DescriptionBuilder {
	db.entityType = DataSource
	return db
}

func (db *DescriptionBuilder) Beta() *DescriptionBuilder {
	db.withBeta = true
	return db
}

func (db *DescriptionBuilder) LimitedAvailability() *DescriptionBuilder {
	db.withLimitedAvailability = true
	return db
}

func (db *DescriptionBuilder) PossibleValuesString(values ...string) *DescriptionBuilder {
	db.withPossibleValues = values
	return db
}

// RequiredWith is a function that sets the withRequiredWith flag.
// Also known as AlsoRequires in TF Plugin Framework.
func (db *DescriptionBuilder) RequiredWith(values ...string) *DescriptionBuilder {
	db.withRequiredWith = values
	return db
}

func (db *DescriptionBuilder) ConflictsWith(values ...string) *DescriptionBuilder {
	db.withConflictsWith = values
	return db
}

func (db *DescriptionBuilder) ExactlyOneOf(values ...string) *DescriptionBuilder {
	db.withExactlyOneOf = values
	return db
}

func (db *DescriptionBuilder) AtLeastOneOf(values ...string) *DescriptionBuilder {
	db.withAtLeastOneOf = values
	return db
}

// Lookup describes the data source lookup contract: callers must supply either `id`
// or all of `composedOf` together.
func (db *DescriptionBuilder) Lookup(id string, composedOf ...string) *DescriptionBuilder {
	db.withLookupID = id
	db.withLookupComposedOf = composedOf
	return db
}

func (db *DescriptionBuilder) MinLen(length int) *DescriptionBuilder {
	db.withMinLen = &length
	return db
}

func (db *DescriptionBuilder) MaxLen(length int) *DescriptionBuilder {
	db.withMaxLen = &length
	return db
}

func (db *DescriptionBuilder) Minimum(value int) *DescriptionBuilder {
	db.withMinimum = &value
	return db
}

func (db *DescriptionBuilder) Maximum(value int) *DescriptionBuilder {
	db.withMaximum = &value
	return db
}

// Pattern sets the regular expression that string values must match.
func (db *DescriptionBuilder) Pattern(pattern string) *DescriptionBuilder {
	db.withPattern = pattern
	return db
}

// FormatHint sets a sentence describing the expected value format, e.g. "Must be a valid UUID.".
func (db *DescriptionBuilder) FormatHint(text string) *DescriptionBuilder {
	db.withFormatHint = text
	return db
}

// DefaultValue is a function that sets the withDefaultValue flag.
func (db *DescriptionBuilder) DefaultValue(value any) *DescriptionBuilder {
	db.withDefaultValue = value
	return db
}

// Example sets a sample value, shown only without a default value.
func (db *DescriptionBuilder) Example(value any) *DescriptionBuilder {
	db.withExample = value
	return db
}

// Referenced is a function that sets the withUseReference flag.
func (db *DescriptionBuilder) Referenced() *DescriptionBuilder {
	db.withUseReference = true
	return db
}

// ForceNew is a function that sets the withForceNew flag.
func (db *DescriptionBuilder) ForceNew() *DescriptionBuilder {
	db.withForceNew = true
	return db
}

func (db *DescriptionBuilder) Deprecated(msg string) *DescriptionBuilder {
	db.deprecationMessage = msg
	return db
}

func (db *DescriptionBuilder) RemoveMissing() *DescriptionBuilder {
	db.withRemoveMissing = true
	return db
}

// Build is a function that builds the description.
// The limited availability warning is an inline sentence: a callout is a page
// element, which a schema description can't render. See BuildPage.
func (db *DescriptionBuilder) Build() string {
	return db.build(buildSchema)
}

// BuildPage builds the description for a documentation page, where the limited
// availability warning renders as a callout box.
func (db *DescriptionBuilder) BuildPage() string {
	return db.build(buildPage)
}

// BuildNeutral builds the description for any client: it leaves out Terraform's
// state, references, replacement and provider settings.
func (db *DescriptionBuilder) BuildNeutral() string {
	return db.build(buildNeutral)
}

type buildMode int

const (
	buildSchema buildMode = iota
	buildPage
	buildNeutral
)

func (db *DescriptionBuilder) build(mode buildMode) string {
	page := mode == buildPage
	neutral := mode == buildNeutral
	builder := new(strings.Builder)

	base := db.base
	if base != "" {
		base = formatText(base)
	}
	builder.WriteString(base)

	const availabilityCommonPart = `

**This %[1]s is in the %[2]s stage and may change without notice.** %[3]s`

	// A page closes with the availability callout, see the end of this function.
	switch {
	case page:
	case neutral && db.withBeta:
		msg := ""
		if db.withLimitedAvailability {
			msg = LimitedAvailabilityMessage
		}
		builder.WriteRune(' ')
		builder.WriteString(strings.TrimRight(fmt.Sprintf(availabilityCommonPart, db.entityType.String(), "beta", msg), " "))
	case db.withBeta && db.withLimitedAvailability:
		builder.WriteRune(' ')
		fmt.Fprintf(builder, BetaLimitedAvailabilityText, db.entityType.String())
	case db.withBeta:
		builder.WriteRune(' ')
		fmt.Fprintf(builder,
			availabilityCommonPart,
			db.entityType.String(),
			"beta",
			fmt.Sprintf("Set\nthe `PROVIDER_AIVEN_ENABLE_BETA` environment variable to use the %s.", db.entityType.String()))
	case db.withLimitedAvailability:
		builder.WriteRune(' ')
		fmt.Fprintf(builder,
			availabilityCommonPart,
			db.entityType.String(),
			"limited availability",
			LimitedAvailabilityMessage)
	}

	if db.withPossibleValues != nil {
		builder.WriteRune(' ')
		builder.WriteString(PossibleValuesPrefix)
		if len(db.withPossibleValues) == 1 {
			builder.WriteString(" is ")
		} else {
			builder.WriteString("s are ")
		}
		builder.WriteString(ListOfCodes("and", db.withPossibleValues...))
		builder.WriteRune('.')
	}

	// Adds validators information.
	validators := [][]string{
		db.withRequiredWith,
		db.withConflictsWith,
		db.withExactlyOneOf,
		db.withAtLeastOneOf,
	}

	validatorConjunctions := []string{"and", "and", "or", "or"}
	validatorTitles := []string{
		"The field is required with ",
		"The field conflicts with ",
		"Exactly one of the fields must be specified: ",
		"At least one of the fields must be specified: ",
	}

	for i, v := range validators {
		if len(v) > 0 {
			builder.WriteRune(' ')
			builder.WriteString(validatorTitles[i])
			builder.WriteString(ListOfCodes(validatorConjunctions[i], v...))
			builder.WriteRune('.')
		}
	}

	if db.withLookupID != "" && len(db.withLookupComposedOf) > 0 {
		builder.WriteRune(' ')
		switch len(db.withLookupComposedOf) {
		case 1:
			builder.WriteString("Exactly one of the fields must be specified: ")
			builder.WriteString(ListOfCodes("or", db.withLookupID, db.withLookupComposedOf[0]))
			builder.WriteRune('.')
		default:
			builder.WriteString("Provide either ")
			builder.WriteString(fmt.Sprintf("`%s`", db.withLookupID))
			builder.WriteString(", or all of ")
			builder.WriteString(ListOfCodes("and", db.withLookupComposedOf...))
			builder.WriteString(" together.")
		}
	}

	switch {
	case db.withMinLen != nil && db.withMaxLen != nil:
		builder.WriteRune(' ')
		if *db.withMinLen == *db.withMaxLen {
			builder.WriteString(fmt.Sprintf("Length must be exactly `%d`.", *db.withMinLen))
		} else {
			builder.WriteString(fmt.Sprintf("Length must be between `%d` and `%d`.", *db.withMinLen, *db.withMaxLen))
		}
	case db.withMinLen != nil:
		builder.WriteRune(' ')
		builder.WriteString(fmt.Sprintf("Minimum length: `%d`.", *db.withMinLen))
	case db.withMaxLen != nil:
		builder.WriteRune(' ')
		builder.WriteString(fmt.Sprintf("Maximum length: `%d`.", *db.withMaxLen))
	}

	if db.withFormatHint != "" {
		builder.WriteRune(' ')
		builder.WriteString(db.withFormatHint)
	}

	switch {
	case db.withMinimum != nil && db.withMaximum != nil:
		builder.WriteRune(' ')
		builder.WriteString(fmt.Sprintf("Value must be between `%d` and `%d`.", *db.withMinimum, *db.withMaximum))
	case db.withMinimum != nil:
		builder.WriteRune(' ')
		builder.WriteString(fmt.Sprintf("Minimum value: `%d`.", *db.withMinimum))
	case db.withMaximum != nil:
		builder.WriteRune(' ')
		builder.WriteString(fmt.Sprintf("Maximum value: `%d`.", *db.withMaximum))
	}

	if db.withPattern != "" {
		builder.WriteRune(' ')
		builder.WriteString(fmt.Sprintf("Must match pattern: `%s`.", db.withPattern))
	}

	switch {
	case db.withDefaultValue != nil:
		builder.WriteRune(' ')
		builder.WriteString(fmt.Sprintf("The default value is `%s`.", fmtValue(db.withDefaultValue)))
	case db.withExample != nil:
		builder.WriteRune(' ')
		builder.WriteString(fmt.Sprintf("Example: `%s`.", fmtValue(db.withExample)))
	}

	if db.withUseReference && !neutral {
		builder.WriteRune(' ')
		builder.WriteString("To set up proper dependencies please refer to this variable as a reference.")
	}

	switch {
	case db.withForceNew && neutral:
		builder.WriteString(" Can't be changed after creation.")
	case db.withForceNew:
		builder.WriteRune(' ')
		builder.WriteString(fmt.Sprintf(
			"Changing this property forces recreation of the %s.", db.entityType.String(),
		))
	}

	if db.withRemoveMissing && !neutral {
		builder.WriteRune(' ')
		builder.WriteString("If a refresh can't find this resource, it's removed from the state and a new create plan is generated.")
	}

	// Avoids redundant descriptions.
	s := strings.TrimSpace(builder.String())
	if s == "" || s == "." {
		return ""
	}

	if db.deprecationMessage != "" {
		s += fmt.Sprintf(" **Deprecated**: %s", formatText(db.deprecationMessage))
	}

	// The sentences appended to a callout would be pulled into its box, and after a code fence they'd keep it open
	if base = strings.TrimSpace(base); len(s) > len(base) && (HasCallout(lastParagraph(base)) || strings.HasSuffix(base, "```")) {
		s = base + "\n\n" + strings.TrimSpace(s[len(base):])
	}

	// A callout is a single paragraph, so the warning goes last:
	// anything appended after it would be pulled into the box.
	if page {
		if title, text := db.availabilityCallout(); title != "" {
			s += "\n\n" + CalloutYellow.Wrap(title, text)
		}
	}

	return s
}

// fmtValue renders a JSON number without the exponent, e.g., 1e+06 as 1000000.
func fmtValue(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func lastParagraph(s string) string {
	if i := strings.LastIndex(s, "\n\n"); i >= 0 {
		return s[i+2:]
	}
	return s
}

// availabilityCallout titles and words the warning for a documentation page.
// Beta and limited availability share a box: a callout can't span paragraphs.
func (db *DescriptionBuilder) availabilityCallout() (title, text string) {
	entity := db.entityType.String()
	switch {
	case db.withBeta && db.withLimitedAvailability:
		return fmt.Sprintf(BetaLimitedAvailabilityTitle, entity), fmt.Sprintf(BetaLimitedAvailabilityText, entity)
	case db.withLimitedAvailability:
		return fmt.Sprintf(LimitedAvailabilityTitle, entity), fmt.Sprintf(LimitedAvailabilityText, entity)
	case db.withBeta:
		return fmt.Sprintf(BetaTitle, entity), fmt.Sprintf(BetaText, entity)
	}
	return "", ""
}

// ListOfCodes turns ["a", "b", "c"] into "`a`, `b` and `c`".
func ListOfCodes(conj string, source ...string) string {
	lastOne := len(source) - 1
	items := make([]string, len(source))
	for i, v := range source {
		pre := ""
		switch i {
		case 0:
		case lastOne:
			pre = fmt.Sprintf(" %s ", conj)
		default:
			pre = ", "
		}

		items[i] = fmt.Sprintf("%s`%s`", pre, v)
	}

	return strings.Join(items, "")
}
