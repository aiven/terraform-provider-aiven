package common

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/aiven/aiven-go-client/v2"
	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const (
	// DefaultStateChangeDelay is the default delay between state change checks.
	DefaultStateChangeDelay = 10 * time.Second

	// DefaultStateChangeMinTimeout is the default minimum timeout for state change checks.
	DefaultStateChangeMinTimeout = 5 * time.Second
)

// NewAivenClient returns handwritten client
func NewAivenClient(opts ...ClientOpt) (*aiven.Client, error) {
	o, err := newClientOpts(opts...)
	if err != nil {
		return nil, err
	}
	return aiven.NewTokenClient(o.token, o.userAgent)
}

// NewAivenGenClient Returns generated client
func NewAivenGenClient(opts ...ClientOpt) (avngen.Client, error) {
	o, err := newClientOpts(opts...)
	if err != nil {
		return nil, err
	}
	genOpts := make([]avngen.Option, 0, 2+len(o.genOpts))
	genOpts = append(genOpts, avngen.TokenOpt(o.token), avngen.UserAgentOpt(o.userAgent))
	return avngen.NewClient(append(genOpts, o.genOpts...)...)
}

var (
	genClientCache      avngen.Client
	genClientCacheError error
	genClientCacheOnce  sync.Once
	errTokenRequired    = fmt.Errorf("token is required for Aiven client")
)

// CachedGenAivenClient runs once
func CachedGenAivenClient(opts ...ClientOpt) error {
	genClientCacheOnce.Do(func() {
		genClientCache, genClientCacheError = NewAivenGenClient(opts...)
	})
	return genClientCacheError
}

// GenClient returns cached client.
func GenClient() (avngen.Client, error) {
	if genClientCache == nil {
		return nil, fmt.Errorf("the generated client is not ready")
	}
	return genClientCache, nil
}

type CrudHandler func(context.Context, *schema.ResourceData, avngen.Client) error

// WithGenClient wraps CRUD handlers and runs with avngen.Client
func WithGenClient(handler CrudHandler) func(context.Context, *schema.ResourceData, any) diag.Diagnostics {
	return func(ctx context.Context, d *schema.ResourceData, _ any) diag.Diagnostics {
		var diags diag.Diagnostics

		if timeoutWarning := CheckDeprecatedTimeoutDefault(d); timeoutWarning.Severity != 0 {
			diags = append(diags, timeoutWarning)
		}

		if err := handler(ctx, d, genClientCache); err != nil {
			diags = append(diags, diag.FromErr(err)...)
		}

		return diags
	}
}

// WithGenClientDiag wraps the CRUD handlers and runs with avngen.Client, but returns diag.Diagnostics instead of error
func WithGenClientDiag(f func(context.Context, *schema.ResourceData, avngen.Client) diag.Diagnostics) func(
	context.Context,
	*schema.ResourceData,
	any,
) diag.Diagnostics {
	return func(ctx context.Context, d *schema.ResourceData, _ any) diag.Diagnostics {
		var diags diag.Diagnostics

		if timeoutWarning := CheckDeprecatedTimeoutDefault(d); timeoutWarning.Severity != 0 {
			diags = append(diags, timeoutWarning)
		}

		handlerDiags := f(ctx, d, genClientCache)
		diags = append(diags, handlerDiags...)

		return diags
	}
}

type (
	ClientOpt  func(o *clientOpts)
	clientOpts struct {
		token        string
		tfVersion    string // User-Agent part: TF CLI version
		buildVersion string // User-Agent part: Aiven Provider build version
		userAgent    string
		genOpts      []avngen.Option
	}
)

func newClientOpts(opts ...ClientOpt) (*clientOpts, error) {
	o := &clientOpts{
		token: os.Getenv("AIVEN_TOKEN"),
		// Terraform 0.12 introduced this field to the protocol
		// We can therefore assume that if it's missing, it's 0.10 or 0.11
		tfVersion:    "0.11+compatible",
		buildVersion: "dev",
	}

	for _, v := range opts {
		v(o)
	}

	if o.token == "" {
		return nil, errTokenRequired
	}

	o.userAgent = fmt.Sprintf("terraform-provider-aiven/%s/%s", o.tfVersion, o.buildVersion)
	return o, nil
}

// TFVersionOpt TF CLI version
func TFVersionOpt(v string) ClientOpt {
	return func(o *clientOpts) {
		o.tfVersion = v
	}
}

// BuildVersionOpt Aiven Provider build version
func BuildVersionOpt(v string) ClientOpt {
	return func(o *clientOpts) {
		o.buildVersion = v
	}
}

// GenOpts adds options to the generated client, e.g. a transport.
func GenOpts(opts ...avngen.Option) ClientOpt {
	return func(o *clientOpts) {
		o.genOpts = append(o.genOpts, opts...)
	}
}

func TokenOpt(v string) ClientOpt {
	return func(o *clientOpts) {
		o.token = v
	}
}
