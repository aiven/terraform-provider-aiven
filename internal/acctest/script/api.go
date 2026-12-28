package script

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aiven/aiven-go-client/v2"
	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
)

// call is a write the API accepted, made by the resource operation numbered change.
type call struct {
	operation, method, path string
	body                    []byte
	change                  int64
}

// recorder records the writes the API accepted. It wraps the transport, below the client's
// retries, so it skips failed attempts: a retried write is recorded once.
type recorder struct {
	mu      sync.Mutex
	calls   []call
	changes atomic.Int64
}

type changeKey struct{}

// numbered gives each resource's create, update or delete a number in its context, which its
// writes carry, as Terraform runs them in parallel. It hides the optional servers, e.g. list
// resources or actions, which the provider doesn't have yet.
type numbered struct {
	tfprotov6.ProviderServer
	rec *recorder
}

func (s numbered) ApplyResourceChange(
	ctx context.Context,
	req *tfprotov6.ApplyResourceChangeRequest,
) (*tfprotov6.ApplyResourceChangeResponse, error) {
	ctx = context.WithValue(ctx, changeKey{}, s.rec.changes.Add(1))
	return s.ProviderServer.ApplyResourceChange(ctx, req)
}

func (r *recorder) wrap(next http.RoundTripper) http.RoundTripper {
	return roundTripper(func(req *http.Request) (*http.Response, error) {
		op, _ := req.Context().Value(avngen.OperationIDKey{}).(string)
		if (format.Call{Method: req.Method, Operation: op}).IsRead() {
			return next.RoundTrip(req)
		}
		var body []byte
		if req.Body != nil {
			var err error
			body, err = io.ReadAll(req.Body)
			_ = req.Body.Close()
			if err != nil {
				return nil, err
			}
			req = req.Clone(req.Context())
			req.Body = io.NopCloser(bytes.NewReader(body))
		}
		rsp, err := next.RoundTrip(req)
		if err != nil || rsp.StatusCode < 200 || rsp.StatusCode > 299 {
			return rsp, err
		}
		// The client adds "limit" to every request.
		q := req.URL.Query()
		q.Del("limit")
		path := req.URL.Path
		if len(q) > 0 {
			path += "?" + q.Encode()
		}
		r.mu.Lock()
		change, _ := req.Context().Value(changeKey{}).(int64)
		r.calls = append(r.calls, call{
			operation: op,
			method:    req.Method,
			path:      path,
			body:      body,
			change:    change,
		})
		r.mu.Unlock()
		return rsp, nil
	})
}

// take returns the writes recorded since the last take.
func (r *recorder) take() []call {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := r.calls
	r.calls = nil
	return calls
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// SDKClient connects a legacy resource to RunUnit. The handwritten client has no
// operation IDs, so the fixture names its routes by "METHOD /path".
func SDKClient(t *testing.T, transport http.RoundTripper, operations map[string]string) *aiven.Client {
	t.Helper()
	t.Setenv("AIVEN_CA_CERT", "")
	t.Setenv("AIVEN_WEB_URL", "https://aiven.invalid")
	client, err := aiven.NewTokenClient("local-test", "script")
	require.NoError(t, err)
	// Replacing client.Client.Transport would disable the SDK client's retry policy.
	retry, ok := client.Client.Transport.(*retryablehttp.RoundTripper)
	require.True(t, ok, "unexpected SDK client transport %T", client.Client.Transport)
	retry.Client.RetryWaitMin, retry.Client.RetryWaitMax = 0, 0
	retry.Client.HTTPClient.Transport = roundTripper(func(req *http.Request) (*http.Response, error) {
		op := operations[req.Method+" "+req.URL.Path]
		if op == "" {
			t.Errorf("missing operation name for SDK %s request", req.Method)
		}
		ctx := context.WithValue(req.Context(), avngen.OperationIDKey{}, op)
		return transport.RoundTrip(req.WithContext(ctx))
	})
	return client
}

// NoAPICalls fails the test on any request sent to this handler.
func NoAPICalls(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("expected no API calls, got a %s request", r.Method)
		w.WriteHeader(http.StatusBadRequest)
	}
}

// localTransport routes requests to an in-memory handler and records them by script step.
type localTransport struct {
	t       *testing.T
	handler http.Handler
	mu      sync.Mutex
	steps   []format.TraceStep
}

func (tr *localTransport) start(s *format.Step) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.steps = append(tr.steps, format.TraceStep{Line: s.Line, Title: s.Title, Command: s.Verb, Calls: []format.Call{}})
}

func (tr *localTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	op, _ := req.Context().Value(avngen.OperationIDKey{}).(string)
	tr.mu.Lock()
	if len(tr.steps) == 0 {
		tr.mu.Unlock()
		err := fmt.Errorf("unexpected API request before the first step")
		tr.t.Error(err)
		return nil, err
	}
	s := &tr.steps[len(tr.steps)-1]
	s.Calls = append(s.Calls, format.Call{Method: req.Method, Operation: op})
	tr.mu.Unlock()
	w := httptest.NewRecorder()
	tr.handler.ServeHTTP(w, req)
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	resp := w.Result()
	resp.Request = req // Both clients check the request when deciding whether to retry.
	return resp, nil
}

// Only successful comparisons provide request counts. Keep a reason for
// missing coverage without copying a diagnostic or a partial request log.
func (tr *localTransport) writeTrace(out string) {
	require.NoError(tr.t, os.MkdirAll(filepath.Dir(out), 0o755))
	tr.mu.Lock()
	defer tr.mu.Unlock()
	invalid := slices.ContainsFunc(tr.steps, func(s format.TraceStep) bool { return !s.Valid() })
	if tr.t.Failed() || tr.t.Skipped() || invalid {
		status := "skipped"
		if tr.t.Failed() {
			status = "failed"
		}
		require.NoError(tr.t, os.WriteFile(strings.TrimSuffix(out, ".json")+".status", []byte(status), 0o600))
		return
	}
	data, err := json.MarshalIndent(tr.steps, "", "  ")
	require.NoError(tr.t, err)
	require.NoError(tr.t, os.WriteFile(out, data, 0o600))
}

// callOutOfBand calls the API behind Terraform's back, then waits until the change shows: a
// deleted path answers 404, another path's GET has the body's strings. It retries a 404 or a
// 409 from the call: a new object can be not yet available.
func callOutOfBand(ctx context.Context, method, path, body string) error {
	host := strings.TrimSuffix(cmp.Or(os.Getenv("AIVEN_WEB_URL"), "https://api.aiven.io"), "/")
	deadline := time.Now().Add(5 * time.Minute)
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	do := func(method, body string) (int, string, error) {
		req, err := http.NewRequestWithContext(ctx, method, host+path, strings.NewReader(body))
		if err != nil {
			return 0, "", err
		}
		req.Header.Set("Authorization", "aivenv1 "+os.Getenv("AIVEN_TOKEN"))
		req.Header.Set("Content-Type", "application/json")
		rsp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, "", err
		}
		defer rsp.Body.Close()
		b, err := io.ReadAll(rsp.Body)
		return rsp.StatusCode, string(b), err
	}

	done := false
	for ; time.Now().Before(deadline); time.Sleep(5 * time.Second) {
		if !done {
			status, got, err := do(method, body)
			switch {
			case err != nil:
				return err
			case status >= 200 && status <= 299:
				done = true
			case status != http.StatusNotFound && status != http.StatusConflict:
				// Only the message: the body can echo values of the request.
				var e struct{ Message string }
				_ = json.Unmarshal([]byte(got), &e)
				return fmt.Errorf("the API answered %d: %s", status, cmp.Or(e.Message, http.StatusText(status)))
			}
		}
		if done {
			status, got, err := do(http.MethodGet, "")
			switch {
			case err != nil:
				return err
			case method == http.MethodDelete && status == http.StatusNotFound,
				method != http.MethodDelete && status >= 200 && status <= 299 && hasStrings(got, body):
				return nil
			}
		}
	}
	return fmt.Errorf("the change didn't show in 5 minutes")
}

// hasStrings reports whether got holds every string value of the JSON body. A GET answers in
// another shape, e.g. "compatibilityLevel" for a PUT's "compatibility", so keys and numbers
// aren't compared.
func hasStrings(got, body string) bool {
	var want, have any
	if body == "" || json.Unmarshal([]byte(body), &want) != nil {
		return true
	}
	if json.Unmarshal([]byte(got), &have) != nil {
		return false
	}
	values := jsonStrings(have)
	for _, w := range jsonStrings(want) {
		if !slices.ContainsFunc(values, func(v string) bool { return strings.Contains(v, w) }) {
			return false
		}
	}
	return true
}

// jsonStrings returns the decoded string values of v, without the keys.
func jsonStrings(v any) []string {
	var out []string
	switch v := v.(type) {
	case string:
		out = append(out, v)
	case map[string]any:
		for _, e := range v {
			out = append(out, jsonStrings(e)...)
		}
	case []any:
		for _, e := range v {
			out = append(out, jsonStrings(e)...)
		}
	}
	return out
}
