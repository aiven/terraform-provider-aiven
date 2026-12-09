package kafkaquota

import (
	"context"
	"errors"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafka"
	"github.com/avast/retry-go/v4"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/adapters/terraform"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

var errRatesNotUpdated = errors.New("the API returns the previous quota rates")

func createView(ctx context.Context, client avngen.Client, d terraform.ResourceData) error {
	return upsert(ctx, client, d)
}

func updateView(ctx context.Context, client avngen.Client, d terraform.ResourceData) error {
	// E.g., only the timeouts have changed.
	if !d.HasChange("consumer_byte_rate") && !d.HasChange("producer_byte_rate") && !d.HasChange("request_percentage") {
		return terraform.ErrNoChanges
	}
	return upsert(ctx, client, d)
}

// setID keeps the SDK format: escaped parts, an unset client_id or user is an empty one.
func setID(d terraform.ResourceData) error {
	return d.Set("id", schemautil.BuildResourceID(
		d.Get("project").(string),
		d.Get("service_name").(string),
		d.Get("client_id").(string),
		d.Get("user").(string),
	))
}

// upsert creates or replaces the quota, then waits until Describe returns the new rates.
func upsert(ctx context.Context, client avngen.Client, d terraform.ResourceData) error {
	req := new(kafka.ServiceKafkaQuotaCreateIn)
	if v, ok := d.GetOk("user"); ok {
		req.User = lo.ToPtr(v.(string))
	}
	if v, ok := d.GetOk("client_id"); ok {
		req.ClientId = lo.ToPtr(v.(string))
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

	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	if err := client.ServiceKafkaQuotaCreate(ctx, project, serviceName, req); err != nil {
		return err
	}

	// The API has accepted the quota: a failed wait must keep it in the state.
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
	if want == nil {
		return got == nil
	}
	return *want == lo.FromPtr(got)
}

// quotaParams selects the quota by user and client ID, either of which can be empty.
func quotaParams(d terraform.ResourceData, user, clientID func(string) [2]string) [][2]string {
	var params [][2]string
	if v := d.Get("user").(string); v != "" {
		params = append(params, user(v))
	}
	if v := d.Get("client_id").(string); v != "" {
		params = append(params, clientID(v))
	}
	return params
}

func readView(ctx context.Context, client avngen.Client, d terraform.ResourceData) error {
	rsp, err := client.ServiceKafkaQuotaDescribe(
		ctx,
		d.Get("project").(string),
		d.Get("service_name").(string),
		quotaParams(d, kafka.ServiceKafkaQuotaDescribeUser, kafka.ServiceKafkaQuotaDescribeClientId)...,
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
			}
		}
		if err := d.Set(k, value); err != nil {
			return err
		}
	}
	return setID(d)
}

func deleteView(ctx context.Context, client avngen.Client, d terraform.ResourceData) error {
	return client.ServiceKafkaQuotaDelete(
		ctx,
		d.Get("project").(string),
		d.Get("service_name").(string),
		quotaParams(d, kafka.ServiceKafkaQuotaDeleteUser, kafka.ServiceKafkaQuotaDeleteClientId)...,
	)
}
