package pg

import (
	"context"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/util/serviceutil"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

type operation = func(context.Context, avngen.Client, protocore.ResourceData) error

var svc = serviceutil.Service{Type: "pg"}

var (
	expandModifier  = svc.ExpandModifier
	flattenModifier = svc.FlattenModifier
)

func modifyPlan(ctx context.Context, client avngen.Client, d protocore.PlanData) error {
	if err := svc.ModifyPlan(ctx, client, d); err != nil || d.IsNewResource() {
		return err
	}

	// Either option can reset the other on update. An old computed value
	// can survive in SDKv2 state even when only one option is configured.
	const (
		commit      = "pg_user_config.0.pg.0.synchronous_commit"
		replication = "pg_user_config.0.synchronous_replication"
	)
	_, hasCommit := d.GetConfigOk(commit)
	_, hasReplication := d.GetConfigOk(replication)
	if hasCommit == hasReplication {
		return nil
	}
	configured, computed := replication, commit
	if hasCommit {
		configured, computed = commit, replication
	}
	if _, known := d.GetOk(computed); known && d.HasChange(configured) {
		return d.SetUnknown(computed)
	}
	return nil
}

func init() {
	svc.Wrap(Resource, DataSource)
	Resource.Update = withUpgradeCheck(Resource.Update)
}

// withUpgradeCheck runs upgradeCheck before the update.
func withUpgradeCheck(update operation) operation {
	return func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
		if err := upgradeCheck(ctx, client, d); err != nil {
			return err
		}
		return update(ctx, client, d)
	}
}

// upgradeCheck runs the "upgrade_check" task before changing pg_version, e.g., "16" → "17".
func upgradeCheck(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	// The update includes only a configured pg_version and sends its planned value.
	config, _ := d.GetConfigOk("pg_user_config")
	want := pgVersion(d.Get("pg_user_config"))
	if want == "" || pgVersion(config) == "" {
		return nil
	}

	project, name := d.Get("project").(string), d.Get("service_name").(string)
	s, err := client.ServiceGet(ctx, project, name)
	if err != nil {
		return err
	}

	have, _ := s.UserConfig["pg_version"].(string)
	if have == want {
		return nil
	}

	task, err := client.ServiceTaskCreate(ctx, project, name, &service.ServiceTaskCreateIn{
		TargetVersion: &want,
		TaskType:      service.TaskTypeUpgradeCheck,
	})
	if err != nil {
		return fmt.Errorf("cannot create PG upgrade check task: %w", err)
	}

	var result *service.ServiceTaskGetOut
	err = serviceutil.WaitFor(ctx, 3, func() (bool, error) {
		result, err = client.ServiceTaskGet(ctx, project, name, task.TaskId)
		return err == nil && result.Result != "", err
	})
	if err != nil {
		return fmt.Errorf("error waiting for Aiven service task to be DONE: %w", err)
	}

	if !result.Success {
		return fmt.Errorf("PG service upgrade check error, version upgrade from %s to %s, result: %s", have, want, result.Result)
	}
	return nil
}

func pgVersion(block any) string {
	items, _ := block.([]any)
	if len(items) == 0 {
		return ""
	}
	options, _ := items[0].(map[string]any)
	version, _ := options["pg_version"].(string)
	return version
}
