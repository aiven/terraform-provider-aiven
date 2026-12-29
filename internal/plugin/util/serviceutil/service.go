// Package serviceutil is the logic the service resources share, e.g., aiven_pg and aiven_kafka.
package serviceutil

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/aiven/go-client-codegen/handler/staticip"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/modifiers"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

type operation = func(context.Context, avngen.Client, protocore.ResourceData) error

type planOperation = func(context.Context, avngen.Client, protocore.PlanData) error

// Service is the logic of a service type. Its methods are the hooks the generated code calls:
//
//	var svc = serviceutil.Service{Type: "pg"}
//	var expandModifier = svc.ExpandModifier
type Service struct {
	Type string
}

// userConfig is the user config block, e.g., "pg_user_config".
func (s Service) userConfig() string {
	return s.Type + "_user_config"
}

// Wrap adds the steps around the generated operations, see resetComputed, waitCreate, waitUpdate, waitDelete
// and checkRedactedCreds.
func (s Service) Wrap(r, ds *protocore.Resource) {
	r.ModifyPlan = s.resetComputed(r.ModifyPlan, computedOnly(r))
	r.Create = waitCreate(r.Create)
	r.Update = waitUpdate(r.Update)
	r.Delete = waitDelete(r.Delete)
	r.Read = s.checkRedactedCreds(s.readImportedConfig(r.Read))
	ds.Read = s.checkRedactedCreds(ds.Read)
}

// readImportedConfig restores the service options on the first resource read after import.
// The read flattens no user config on import, and it sets the ID, so the import is checked before it.
func (s Service) readImportedConfig(read operation) operation {
	return func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
		imported := d.IsNewResource()
		if err := read(ctx, client, d); err != nil || !imported {
			return err
		}
		rsp, err := client.ServiceGet(ctx, d.Get("project").(string), d.Get("service_name").(string))
		if err != nil {
			return err
		}
		return s.restoreImportedConfig(d, rsp.UserConfig)
	}
}

func (s Service) restoreImportedConfig(d protocore.ResourceData, options map[string]any) error {
	// Terraform applies ignore_changes to the imported state before planning. With
	// no block it can apply even an ignored major version on the very first update.
	sch := d.Schema().Properties[s.userConfig()].Items
	config := importedOptions(sch, options)
	for key, value := range modifiers.ServiceForkOptions(options) {
		if sch.Properties[key] != nil {
			config[key] = value
		}
	}
	if len(config) == 0 {
		return nil
	}
	return d.Set(s.userConfig(), []any{config})
}

// Import readable settings and single nested blocks. Leave out secrets and
// lists of objects that require the configured item identities. Guessing the
// IP filter alias would turn its omission into a request to clear the filter.
func importedOptions(sch *protocore.Schema, options map[string]any) map[string]any {
	result := make(map[string]any)
	for key, field := range sch.Properties {
		name := cmp.Or(field.JSONName, key)
		value := options[name]
		if value == nil || name == "ip_filter" || field.CreateOnly || field.Sensitive || field.WriteOnly || field.ReadOnly {
			continue
		}
		switch {
		case field.IsObject:
			nested, _ := protocore.AsAnyMap(value)
			if config := importedOptions(field.Items, nested); len(config) > 0 {
				result[key] = config
			}
		case field.Type.IsPrimitive(), field.Items != nil && field.Items.Type.IsPrimitive() && !field.Items.Sensitive:
			result[key] = value
		}
	}
	return result
}

// computedOnly returns the computed-only attributes, e.g., service_host and disk_space_used. The ID and service_type never change.
func computedOnly(r *protocore.Resource) []string {
	var computed []string
	for k, v := range r.Schema.Properties {
		if v.ReadOnly && k != "id" && k != "service_type" {
			computed = append(computed, k)
		}
	}
	return computed
}

// endpoints are the hosts and credentials. Other resources and providers use them, so they stay known when they can.
var endpoints = []string{"service_host", "service_port", "service_uri", "service_username", "service_password"}

// accessOptions are the user config options that can change the endpoints, e.g., a public access route.
var accessOptions = []string{"public_access", "private_access", "privatelink_access", "kafka_authentication_methods"}

// The backup schedule alone leaves PG's connection block unchanged.
var pgBackupSchedule = []string{"backup_hour", "backup_minute"}

// pgStableOptions leave a running PG's components, node URIs and connection limit unchanged.
var pgStableOptions = slices.Concat(pgBackupSchedule, []string{"additional_backup_regions", "service_log"})

// resetComputed marks the computed-only values unknown on a change that can reset them.
func (s Service) resetComputed(modifyPlan planOperation, computed []string) planOperation {
	return func(ctx context.Context, client avngen.Client, d protocore.PlanData) error {
		if err := modifyPlan(ctx, client, d); err != nil || d.IsNewResource() {
			return err
		}

		migrated := d.HasChange("cloud_name") || d.HasChange("project_vpc_id")

		// These change the disks, the components, etc. Only kafka has karapace.
		resized := slices.ContainsFunc([]string{"plan", "disk_space", "additional_disk_space", "karapace"}, func(k string) bool {
			_, ok := d.Schema().Properties[k]
			return ok && d.HasChange(k)
		})

		// Removed options and blocks keep the API value, e.g., the defaults SDKv2 stored.
		changes := d.UserConfigChanges(s.userConfig())
		userConfig := len(changes) > 0
		access := slices.ContainsFunc(changes, func(k string) bool { return slices.Contains(accessOptions, k) })
		if d.IsUnknown(s.userConfig()) {
			access = true
		}

		var keys []string
		switch {
		case migrated || access:
			keys = slices.Clone(computed)
		case resized:
			keys = slices.DeleteFunc(slices.Clone(computed), func(k string) bool {
				return slices.Contains(endpoints, k) || k == s.Type && s.urisOnly()
			})
		case userConfig:
			// A service update can also power on a stopped service.
			if s.Type == "pg" && d.GetState("state") == string(service.ServiceStateTypeRunning) && lo.Every(pgStableOptions, changes) {
				return nil
			}
			keepConnection := s.urisOnly() || s.Type == "pg" && lo.Every(pgBackupSchedule, changes)
			keys = slices.DeleteFunc(slices.Clone(computed), func(k string) bool {
				return k != "components" && (k != s.Type || keepConnection)
			})
			return d.SetUnknown(keys...)
		default:
			return nil
		}

		// The read sets it from the disk and the plan default, unless ModifyPlan removes it
		if _, ok := d.GetConfigOk("additional_disk_space"); !ok && !d.HasChange("additional_disk_space") {
			keys = append(keys, "additional_disk_space")
		}
		return d.SetUnknown(keys...)
	}
}

// urisOnly reports whether the connection block has the service URIs only.
// Like service_uri, they change with the access options, not with the disk or the rest of the user config.
func (s Service) urisOnly() bool {
	return s.Type == "grafana"
}

// waitCreate waits for the service and sets the tags, if any.
func waitCreate(create operation) operation {
	return func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
		// The create view stores the response, which has no tags and static IPs yet
		tags, ips := d.Get("tag"), toStrings(d.Get("static_ips"))
		if err := create(ctx, client, d); err != nil {
			return err
		}

		project, name := d.Get("project").(string), d.Get("service_name").(string)
		rsp, err := waitForService(ctx, client, project, name, ips, true)
		if err != nil {
			return fmt.Errorf("error waiting for service creation: %w", err)
		}

		// ServiceGet may still return 404 for a new service, while its databases, users, etc. can be created
		protocore.SharedCache.StoreService(project, name, rsp)
		if list, _ := tags.([]any); len(list) == 0 {
			return nil
		}
		return replaceTags(ctx, client, project, name, tags)
	}
}

// updateService skips a CMK reset that the API already reports as null. SDKv2 stored it as "".
// Expand must see the option omitted so a state-only update doesn't power on the service.
func updateService(ctx context.Context, client avngen.Client, d protocore.ResourceData, update operation) error {
	if d.Schema().Properties["cmk_id"] == nil || d.Get("cmk_id") != zeroCMKID || d.GetState("cmk_id") != "" {
		return update(ctx, client, d)
	}
	if err := d.Set("cmk_id", nil); err != nil {
		return err
	}
	err := update(ctx, client, d)
	// Keep the configured zero UUID in state, including on ErrNoChanges.
	if restoreErr := d.Set("cmk_id", zeroCMKID); restoreErr != nil {
		return restoreErr
	}
	return err
}

// waitUpdate associates the new static IPs, waits for the service, dissociates the removed ones and sets the tags,
// if changed.
func waitUpdate(update operation) operation {
	return func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
		project, name := d.Get("project").(string), d.Get("service_name").(string)
		tags, ips := d.Get("tag"), toStrings(d.Get("static_ips"))
		tagsChanged := d.HasChange("tag")
		have, err := serviceStaticIPs(ctx, client, project, name)
		if err != nil {
			return err
		}

		// Associates first, so static_ips can be enabled in the user config of an existing service
		for _, ip := range ips {
			if _, ok := have[ip]; ok {
				continue
			}
			_, err := client.ProjectStaticIPAssociate(ctx, project, ip, &staticip.ProjectStaticIPAssociateIn{ServiceName: name})
			if err != nil {
				return fmt.Errorf("error associating Static IP (%s) to a service: %w", ip, err)
			}
		}

		if err := updateService(ctx, client, d, update); err != nil {
			return err
		}

		rsp, err := waitForService(ctx, client, project, name, ips, false)
		if err != nil {
			return fmt.Errorf("error waiting for service (%s) update: %w", name, err)
		}

		// The update powers the service on, so a POWEROFF result is stale
		if rsp.State == service.ServiceStateTypePoweroff {
			protocore.SharedCache.ForgetService(project, name)
		} else {
			protocore.SharedCache.StoreService(project, name, rsp)
		}

		removed := false
		for ip := range have {
			if slices.Contains(ips, ip) {
				continue
			}
			removed = true
			if _, err := client.ProjectStaticIPDissociate(ctx, project, ip); err != nil {
				return fmt.Errorf("error dissociating Static IP (%s) from the service (%s): %w", ip, name, err)
			}
		}

		if removed {
			err := WaitFor(ctx, readyTimes, func() (bool, error) {
				have, err := serviceStaticIPs(ctx, client, project, name)
				for ip := range have {
					if !slices.Contains(ips, ip) {
						return false, err
					}
				}
				return true, err
			})
			if err != nil {
				return fmt.Errorf("error waiting for Static IPs dissociation: %w", err)
			}
		}
		if !tagsChanged {
			return nil
		}
		return replaceTags(ctx, client, project, name, tags)
	}
}

// waitDelete waits until the service is gone and its static IPs are released.
func waitDelete(del operation) operation {
	return func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
		project, name := d.Get("project").(string), d.Get("service_name").(string)
		ips := toStrings(d.Get("static_ips"))
		if err := del(ctx, client, d); err != nil && !avngen.IsNotFound(err) {
			return err
		}
		protocore.SharedCache.ForgetService(project, name)

		// The released static IPs stay "assigned" for a while
		err := WaitFor(ctx, readyTimes, func() (bool, error) {
			_, err := client.ServiceGet(ctx, project, name)
			switch {
			case err == nil:
				return false, nil
			case !avngen.IsNotFound(err):
				return false, fmt.Errorf("unable to check if service is gone: %w", err)
			}

			if len(ips) == 0 {
				return true, nil
			}

			list, err := client.StaticIPList(ctx, project)
			if err != nil {
				return false, err
			}

			for _, v := range list {
				if v.State == staticip.StaticIPStateTypeAssigned && slices.Contains(ips, v.StaticIPAddressId) {
					return false, nil
				}
			}
			return true, nil
		})
		if err != nil {
			return fmt.Errorf("error waiting for service deletion: %w", err)
		}
		return nil
	}
}

// checkRedactedCreds fails when the read returns redacted credentials, though it requests secrets.
// Only the read requests secrets, so the Create and Update responses aren't checked.
func (s Service) checkRedactedCreds(read operation) operation {
	return func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
		if err := read(ctx, client, d); err != nil || !protocore.SecretsIncluded(ctx) {
			return err
		}
		return protocore.ContainsRedactedCreds(map[string]any{"config": d.Get(s.userConfig())})
	}
}

// replaceTags sets the tags, e.g., [{key: "env", value: "prod"}] as {"env": "prod"}.
func replaceTags(ctx context.Context, client avngen.Client, project, name string, tags any) error {
	in := &service.ProjectServiceTagsReplaceIn{Tags: make(map[string]string)}
	list, _ := tags.([]any)
	for _, v := range list {
		tag := v.(map[string]any)
		in.Tags[tag["key"].(string)] = tag["value"].(string)
	}

	if err := client.ProjectServiceTagsReplace(ctx, project, name, in); err != nil {
		return fmt.Errorf("error setting service tags: %w", err)
	}
	return nil
}

// serviceStaticIPs returns the static IPs of the service and their states.
func serviceStaticIPs(ctx context.Context, client avngen.Client, project, name string) (map[string]staticip.StaticIPStateType, error) {
	list, err := client.StaticIPList(ctx, project)
	if err != nil {
		return nil, fmt.Errorf("unable to fetch static ips for project %q: %w", project, err)
	}

	result := make(map[string]staticip.StaticIPStateType)
	for _, v := range list {
		if v.ServiceName == name {
			result[v.StaticIPAddressId] = v.State
		}
	}
	return result, nil
}

// toStrings returns the strings of a list, e.g., d.Get("static_ips").
func toStrings(v any) []string {
	list, _ := v.([]any)
	result := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			result = append(result, s)
		}
	}
	return result
}
