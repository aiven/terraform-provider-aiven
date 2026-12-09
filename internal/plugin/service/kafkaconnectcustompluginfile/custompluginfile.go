package kafkaconnectcustompluginfile

import (
	"context"
	"errors"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaconnectcustomplugin"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/fileupload"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// fileSha256Field is both the API-reported hash and the plan-time replacement trigger.
const fileSha256Field = "file_sha256"

func init() {
	ResourceOptions.RefreshState.Check = waitForReady
}

// waitForReady keeps the post-create/update refresh polling until the backend has verified
// the upload and reported its sha256.
func waitForReady(d protocore.ResourceData) error {
	status, _ := d.Get("file_status").(string)
	switch kafkaconnectcustomplugin.FileStatusType(status) {
	case kafkaconnectcustomplugin.FileStatusTypeFailed:
		message, _ := d.Get("verify_error_message").(string)
		return fmt.Errorf("%w: plugin file verification failed: %s", protocore.ErrRefreshStateFailed, message)
	case kafkaconnectcustomplugin.FileStatusTypeReady:
		if sha, _ := d.Get(fileSha256Field).(string); sha != "" {
			return nil
		}
	}
	return fmt.Errorf("%w: plugin file not ready: status=%q", protocore.ErrRefreshStateDesired, status)
}

// modifyPlan hashes the local file so a content edit shows up in the plan.
func modifyPlan(_ context.Context, _ avngen.Client, d protocore.PlanData) error {
	return fileupload.ModifyPlan(d, "source", fileSha256Field)
}

// createView creates the plugin file record and uploads to the pre-signed URL.
// The framework then polls readView until file_status reaches READY or FAILED.
func createView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	organizationID := d.Get("organization_id").(string)

	in := &kafkaconnectcustomplugin.KafkaConnectCustomPluginFileCreateIn{
		ContentType:   kafkaconnectcustomplugin.ContentType(d.Get("content_type").(string)),
		PluginName:    d.Get("plugin_name").(string),
		PluginVersion: d.Get("plugin_version").(string),
		ServiceType:   kafkaconnectcustomplugin.ServiceType(d.Get("service_type").(string)),
	}
	if v, ok := d.GetOk("file_description"); ok {
		s := v.(string)
		in.FileDescription = &s
	}

	rsp, err := client.KafkaConnectCustomPluginFileCreate(ctx, organizationID, in)
	if err != nil {
		return fmt.Errorf("failed to create custom plugin file: %w", err)
	}

	// plugin_file_id must be in state before any failure path, so deleteView can target the
	// just-created backend record if something below fails.
	if err := d.Set("plugin_file_id", rsp.PluginFileId); err != nil {
		return err
	}

	if rsp.UploadInfo.Url == nil {
		// A terminal status with no URL means the backend already has the file (e.g. a de-dupe
		// hit) and the subsequent refresh is enough to populate state.
		switch rsp.FileStatus {
		case kafkaconnectcustomplugin.FileStatusTypeReady, kafkaconnectcustomplugin.FileStatusTypeFailed:
			return nil
		}
		return errors.Join(fmt.Errorf("API returned no upload URL"), deleteView(ctx, client, d))
	}

	// The backend signs the S3 URL with its chosen Content-Type; the PUT must send the same one.
	checksum := d.Get(fileSha256Field).(string)
	contentType := string(rsp.UploadInfo.ContentType)
	if err := fileupload.Upload(ctx, d.Get("source").(string), checksum, contentType, *rsp.UploadInfo.Url); err != nil {
		return errors.Join(err, deleteView(ctx, client, d))
	}

	return nil
}
