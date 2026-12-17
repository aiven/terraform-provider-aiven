package clickhouse

import (
	"context"
	"net/http"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/clickhouse"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestResourceClickhouseRoleRead(t *testing.T) {
	notFound := avngen.Error{Status: http.StatusNotFound}
	tests := []struct {
		name    string
		id      string
		isNew   bool
		roles   []clickhouse.ServiceClickHouseRoleListOut
		err     error
		wantErr string
		wantID  string
	}{
		{
			name:   "exists",
			id:     "project/service/writer",
			roles:  []clickhouse.ServiceClickHouseRoleListOut{{Name: "other"}, {Name: "writer"}},
			wantID: "project/service/writer",
		},
		{
			name:  "deleted outside Terraform",
			id:    "project/service/writer",
			roles: []clickhouse.ServiceClickHouseRoleListOut{{Name: "other"}},
		},
		{
			name:    "missing after create",
			id:      "project/service/writer",
			isNew:   true,
			wantErr: `role "writer" not found`,
		},
		{
			name: "service not found",
			id:   "project/service/writer",
			err:  notFound,
		},
		{
			name:    "service not found after create",
			id:      "project/service/writer",
			isNew:   true,
			err:     notFound,
			wantErr: "404",
		},
		{
			name:    "API error",
			id:      "project/service/writer",
			err:     avngen.Error{Status: http.StatusInternalServerError, Message: "boom"},
			wantErr: "boom",
		},
		{
			name:    "invalid ID",
			id:      "bad",
			wantErr: "invalid resource id",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			if tt.id != "bad" {
				client.EXPECT().
					ServiceClickHouseRoleList(mock.Anything, "project", "service").
					Return(tt.roles, tt.err)
			}

			d := schema.TestResourceDataRaw(t, ResourceClickhouseRole().Schema, nil)
			d.SetId(tt.id)
			if tt.isNew {
				d.MarkNewResource()
			}

			err := resourceClickhouseRoleRead(context.Background(), d, client)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantID, d.Id())
			if tt.wantID != "" {
				assert.Equal(t, "project", d.Get("project"))
				assert.Equal(t, "service", d.Get("service_name"))
				assert.Equal(t, "writer", d.Get("role"))
			}
		})
	}
}
