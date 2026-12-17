package kafkaquota

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafka"
	"github.com/avast/retry-go/v4"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

var (
	errRatesNotUpdated = errors.New("the API returns the previous quota rates")
	errMissingSelector = errors.New("either user or client_id must be set")
)

// The generator omits zero lower bounds and floating-point limits.
// Check the planned rates before replacing an existing quota.
func modifyPlan(_ context.Context, _ avngen.Client, d protocore.PlanData) error {
	positive := false
	for _, field := range []string{"consumer_byte_rate", "producer_byte_rate"} {
		rate := d.Get(field).(int)
		positive = positive || rate > 0 || d.IsUnknown(field)
		if rate < 0 {
			return fmt.Errorf("%s must be non-negative", field)
		}
	}
	percentage := d.Get("request_percentage").(float64)
	if percentage < 0 || percentage > 100 {
		return errors.New("request_percentage must be between 0 and 100")
	}
	// A zero rate is valid only alongside a positive rate.
	if !positive && percentage == 0 && !d.IsUnknown("request_percentage") {
		return errors.New("a Kafka quota requires at least one positive rate")
	}
	return nil
}

func createView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return upsert(ctx, client, d)
}

func updateView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	// E.g., only the timeouts have changed.
	if !d.HasChange("consumer_byte_rate") && !d.HasChange("producer_byte_rate") && !d.HasChange("request_percentage") {
		return protocore.ErrNoChanges
	}
	return upsert(ctx, client, d)
}

// setID keeps the SDK format: escaped parts, an unset client_id or user is an empty one.
func setID(d protocore.ResourceData) error {
	return d.Set("id", protocore.BuildResourceID(
		d.Get("project").(string),
		d.Get("service_name").(string),
		d.Get("client_id").(string),
		d.Get("user").(string),
	))
}

// upsert creates or replaces the quota, then waits until Describe returns the new rates.
func upsert(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	req := new(kafka.ServiceKafkaQuotaCreateIn)
	if v := d.Get("user").(string); v != "" {
		req.User = &v
	}
	if v := d.Get("client_id").(string); v != "" {
		req.ClientId = &v
	}
	if v, ok := d.GetOk("consumer_byte_rate"); ok {
		req.ConsumerByteRate = lo.ToPtr(float64(v.(int)))
	}
	if v, ok := d.GetOk("producer_byte_rate"); ok {
		req.ProducerByteRate = lo.ToPtr(float64(v.(int)))
	}
	if v, ok := d.GetOk("request_percentage"); ok {
		req.RequestPercentage = lo.ToPtr(v.(float64))
	}

	if req.User == nil && req.ClientId == nil {
		return errMissingSelector
	}
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	if err := client.ServiceKafkaQuotaCreate(ctx, project, serviceName, req); err != nil {
		return err
	}

	// Keep the ID for diagnostics. A failed upsert is retried in place.
	if err := setID(d); err != nil {
		return err
	}

	params := quotaParams(d, kafka.ServiceKafkaQuotaDescribeUser, kafka.ServiceKafkaQuotaDescribeClientId)
	return retry.Do(
		func() error {
			rsp, err := client.ServiceKafkaQuotaDescribe(ctx, project, serviceName, params...)
			if err != nil {
				return err
			}
			if !sameRate(req.ConsumerByteRate, rsp.ConsumerByteRate) ||
				!sameRate(req.ProducerByteRate, rsp.ProducerByteRate) ||
				!sameRate(req.RequestPercentage, rsp.RequestPercentage) {
				return errRatesNotUpdated
			}
			return nil
		},
		retry.Context(ctx),
		retry.Attempts(0),
		retry.Delay(time.Second),
		retry.DelayType(retry.FixedDelay),
		retry.LastErrorOnly(true),
		retry.WrapContextErrorWithLastError(true),
		retry.RetryIf(func(err error) bool {
			return avngen.IsNotFound(err) || errors.Is(err, errRatesNotUpdated)
		}),
	)
}

// sameRate compares the rate sent with the rate the API returns.
// A rate that wasn't sent must be unset, e.g., a zero rate removed from the configuration.
func sameRate(want, got *float64) bool {
	if want == nil || got == nil {
		return want == got
	}
	// Allow floating-point roundoff without equating zero to a small positive rate.
	return math.Abs(*want-*got) <= math.Abs(*want)*1e-14
}

// quotaParams selects the quota by user and client ID, either of which can be empty.
func quotaParams(d protocore.ResourceData, user, clientID func(string) [2]string) [][2]string {
	var params [][2]string
	if v := d.Get("user").(string); v != "" {
		params = append(params, user(v))
	}
	if v := d.Get("client_id").(string); v != "" {
		params = append(params, clientID(v))
	}
	return params
}

func readView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	// A quota ID must select a specific user or client.
	params := quotaParams(d, kafka.ServiceKafkaQuotaDescribeUser, kafka.ServiceKafkaQuotaDescribeClientId)
	if len(params) == 0 {
		return errMissingSelector
	}
	rsp, err := client.ServiceKafkaQuotaDescribe(
		ctx,
		d.Get("project").(string),
		d.Get("service_name").(string),
		params...,
	)
	if err != nil {
		return err
	}

	// The API returns null for unset rates.
	rates := map[string]*float64{
		"consumer_byte_rate": rsp.ConsumerByteRate,
		"producer_byte_rate": rsp.ProducerByteRate,
		"request_percentage": rsp.RequestPercentage,
	}
	for k, v := range rates {
		var value any
		if v != nil {
			value = *v
			if k != "request_percentage" {
				value = int(*v)
			} else if previous, ok := d.GetOk(k); ok {
				if percentage, ok := previous.(float64); ok && sameRate(&percentage, v) {
					value = percentage
				}
			}
		}
		if err := d.Set(k, value); err != nil {
			return err
		}
	}
	return setID(d)
}

func deleteView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	params := quotaParams(d, kafka.ServiceKafkaQuotaDeleteUser, kafka.ServiceKafkaQuotaDeleteClientId)
	if len(params) == 0 {
		return errMissingSelector
	}
	return client.ServiceKafkaQuotaDelete(
		ctx,
		d.Get("project").(string),
		d.Get("service_name").(string),
		params...,
	)
}
