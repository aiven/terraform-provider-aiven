package serviceutil

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// zeroCMKID removes the CMK, the API returns null then
const zeroCMKID = "00000000-0000-0000-0000-000000000000"

// FlattenModifier is the reverse of ExpandModifier, plus the values SDKv2 read elsewhere, e.g.,
//
//	disk_space_mb: 112640, plan: "startup-4" (80GiB)
//	                                → disk_space_used: "110GiB", additional_disk_space: "30GiB"
//	service_uri_params: {host: "foo", port: "123"}
//	                                → service_host: "foo", service_port: 123
//	tags: {"env": "prod"}           → tag: [{key: "env", value: "prod"}]
//	connection_info: {pg: ["postgres://..."]}
//	                                → pg: [{uris: ["postgres://..."]}]
func (s Service) FlattenModifier(ctx context.Context, client avngen.Client) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		rsp := new(service.ServiceGetOut)
		if err := protocore.Remarshal(dto, rsp); err != nil {
			return err
		}

		// An import or a data source can name a service of another type, e.g., a pg
		project, name := d.Get("project").(string), d.Get("service_name").(string)
		if rsp.ServiceType != s.Type {
			const msg = "%w: service %s/%s is of type %q, expected %q"
			return fmt.Errorf(msg, protocore.ErrServiceTypeMismatch, project, name, rsp.ServiceType, s.Type)
		}

		s.keepSecrets(ctx, d, dto)

		// A create that fails below keeps the service in the state as tainted
		if d.IsResource() && d.IsNewResource() {
			if err := d.SetID(project, name); err != nil {
				return err
			}
		}

		if err := s.flattenDisk(ctx, client, d, dto, rsp); err != nil {
			return err
		}

		if m := rsp.Maintenance; m != nil {
			dto["maintenance_window_dow"] = m.Dow
			dto["maintenance_window_time"] = m.Time
			dto["maintenance_window_enabled"] = m.Enabled
		}

		// No VPC keeps the prior null or "", see emptyIsNull. An empty string is stored as null.
		switch {
		case rsp.ProjectVpcId != "":
			dto["project_vpc_id"] = protocore.BuildResourceID(project, rsp.ProjectVpcId)
		case d.Get("project_vpc_id") == "":
			delete(dto, "project_vpc_id")
		default:
			dto["project_vpc_id"] = ""
		}

		// The zero UUID removes the CMK, then the API returns null
		if rsp.CMKId == nil && d.Get("cmk_id") != zeroCMKID {
			dto["cmk_id"] = ""
		}

		// Kafka has no credentials in the URI
		params := rsp.ServiceUriParams
		dto["service_host"] = params["host"]
		dto["service_port"], _ = strconv.Atoi(params["port"])
		user, userOK := params["user"]
		password, passwordOK := params["password"]
		for _, u := range rsp.Users {
			if u.Username == "avnadmin" && (!userOK || !passwordOK) {
				user, password, userOK, passwordOK = u.Username, u.Password, true, true
			}
		}
		if userOK {
			dto["service_username"] = user
		}
		if passwordOK {
			dto["service_password"] = password
		}

		components := make([]any, len(rsp.Components))
		for i, c := range rsp.Components {
			components[i] = map[string]any{
				"component":                   c.Component,
				"host":                        c.Host,
				"port":                        c.Port,
				"connection_uri":              fmt.Sprintf("%s:%d", c.Host, c.Port),
				"kafka_authentication_method": c.KafkaAuthenticationMethod,
				"kafka_ssl_ca":                c.KafkaSslCa,
				"route":                       c.Route,
				"ssl":                         lo.FromPtrOr(c.Ssl, true),
				"usage":                       c.Usage,
				"privatelink_connection_id":   c.PrivatelinkConnectionId,
			}
		}
		dto["components"] = components

		tags := make([]any, 0, len(rsp.Tags))
		for k, v := range rsp.Tags {
			tags = append(tags, map[string]any{"key": k, "value": v})
		}
		dto["tag"] = tags

		// The API omits an empty list, which would keep the state
		emails := make([]any, len(rsp.TechEmails))
		for i, v := range rsp.TechEmails {
			emails[i] = map[string]any{"email": v.Email}
		}
		dto["tech_emails"] = emails

		// Some roles can't list static IPs, e.g., role:project:admin: a resource keeps the state's.
		// A data source or an import has no state to keep.
		// A null, e.g., from an SDKv2 state, is kept as the empty set: a null would plan an update.
		ips, err := serviceStaticIPs(ctx, client, project, rsp.ServiceName)
		switch {
		case err == nil:
			dto["static_ips"] = slices.Sorted(maps.Keys(ips))
		case protocore.IsForbidden(err) && !d.IsDataSource() && !d.IsImported():
			dto["static_ips"] = toStrings(d.Get("static_ips"))
		default:
			return err
		}

		// The integrations set on creation, i.e., this service is the destination.
		// A resource reads them only when it has some, or it's just imported (has no plan).
		integrations := make([]any, 0)
		for _, v := range rsp.ServiceIntegrations {
			if slices.Contains(s.bootstrapIntegrations(), v.IntegrationType) && lo.FromPtr(v.DestService) == rsp.ServiceName {
				integrations = append(integrations, map[string]any{
					"integration_type":    v.IntegrationType,
					"source_service_name": v.SourceService,
				})
			}
		}
		dto["service_integrations"] = integrations
		if d.IsResource() && len(d.Get("service_integrations").([]any)) == 0 && d.Get("plan") != "" {
			delete(dto, "service_integrations")
		}

		if info := s.connectionInfo(rsp); info != nil {
			dto[s.Type] = []any{info}
		}

		for _, v := range rsp.ServiceNotifications {
			if v.Type == service.ServiceNotificationTypeServiceEndOfLife {
				const detail = "See the [documentation](%s) for more information on end of life for Aiven services."
				protocore.AddWarning(ctx, v.Message, fmt.Sprintf(detail, lo.FromPtr(v.Metadata.EndOfLifeHelpArticleUrl)))
			}
		}
		return nil
	}
}

// redacted is the value the API returns instead of a secret.
const redacted = "<redacted>"

// keepSecrets keeps the secret user config options of a resource when the reads don't request secrets.
// The API returns them redacted, so the state keeps the value the resource set or read before.
// A change made outside Terraform isn't detected. A data source returns the redacted value.
func (s Service) keepSecrets(ctx context.Context, d protocore.ResourceData, dto map[string]any) {
	if d.IsResource() && !protocore.SecretsIncluded(ctx) {
		keepRedacted(dto[s.userConfig()], d.Get(s.userConfig()))
	}
}

// keepRedacted replaces the redacted values of the response with the known ones.
// A block is an object in the response and a list of one object in the plan and the state.
func keepRedacted(rsp, known any) any {
	if list, ok := known.([]any); ok && len(list) == 1 {
		if _, ok := rsp.(map[string]any); ok {
			known = list[0]
		}
	}

	switch v := rsp.(type) {
	case string:
		if k, _ := known.(string); v == redacted && k != "" {
			return k
		}
	case map[string]any:
		k, _ := known.(map[string]any)
		for key, item := range v {
			v[key] = keepRedacted(item, k[key])
		}
	case []any:
		k, _ := known.([]any)
		for i := range min(len(v), len(k)) {
			v[i] = keepRedacted(v[i], k[i])
		}
	}
	return rsp
}

// bootstrapIntegrations the integration types that can be set on creation only
func (s Service) bootstrapIntegrations() []service.IntegrationType {
	switch s.Type {
	case "pg":
		return []service.IntegrationType{service.IntegrationTypeReadReplica, service.IntegrationTypeDisasterRecovery}
	case "mysql", "valkey":
		return []service.IntegrationType{service.IntegrationTypeReadReplica}
	}
	return nil
}

// connectionInfo returns the connection block of the service type, e.g., the "pg" block for "pg".
// The first PG URI and params are also set on the block, as SDKv2 did.
func (s Service) connectionInfo(rsp *service.ServiceGetOut) map[string]any {
	c := lo.FromPtrOr(rsp.ConnectionInfo, service.ConnectionInfoOut{})
	switch s.Type {
	case "kafka":
		return map[string]any{
			"uris":                c.Kafka,
			"access_cert":         c.KafkaAccessCert,
			"access_key":          c.KafkaAccessKey,
			"connect_uri":         c.KafkaConnectUri,
			"rest_uri":            c.KafkaRestUri,
			"schema_registry_uri": c.SchemaRegistryUri,
		}
	case "pg":
		info := map[string]any{
			"uris":            c.PG,
			"standby_uris":    c.PGStandby,
			"syncing_uris":    c.PGSyncing,
			"replica_uri":     c.PGReplicaUri,
			"max_connections": rsp.Metadata["max_connections"],
		}
		if len(c.PG) > 0 {
			info["uri"] = c.PG[0]
		}

		params := make([]any, len(c.PGParams))
		for i, p := range c.PGParams {
			params[i] = map[string]any{
				"host":          p.Host,
				"port":          p.Port,
				"sslmode":       p.Sslmode,
				"user":          p.User,
				"password":      p.Password,
				"database_name": p.Dbname,
			}
			if i == 0 {
				info["host"] = p.Host
				info["port"] = p.Port
				info["sslmode"] = p.Sslmode
				info["user"] = p.User
				info["password"] = p.Password
				info["dbname"] = p.Dbname
			}
		}
		info["params"] = params
		return info
	case "mysql":
		params := make([]any, len(c.MysqlParams))
		for i, p := range c.MysqlParams {
			params[i] = map[string]any{
				"host":          p.Host,
				"port":          p.Port,
				"sslmode":       p.SslMode,
				"user":          p.User,
				"password":      p.Password,
				"database_name": p.Dbname,
			}
		}
		return map[string]any{
			"uris":         c.Mysql,
			"params":       params,
			"standby_uris": c.MysqlStandby,
			"replica_uri":  c.MysqlReplicaUri,
		}
	case "opensearch":
		return map[string]any{
			"uris":                      c.Opensearch,
			"opensearch_dashboards_uri": c.OpensearchDashboardsUri,
			"username":                  c.OpensearchUsername,
			"password":                  c.OpensearchPassword,
		}
	case "valkey":
		return map[string]any{
			"uris":        c.Valkey,
			"slave_uris":  c.ValkeySlave,
			"replica_uri": c.ValkeyReplicaUri,
			"password":    c.ValkeyPassword,
		}
	case "thanos":
		return map[string]any{
			"uris":                      c.Thanos,
			"query_frontend_uri":        c.QueryFrontendUri,
			"query_uri":                 c.QueryUri,
			"receiver_remote_write_uri": c.ReceiverRemoteWriteUri,
		}
	case "grafana":
		return map[string]any{"uris": c.Grafana}
	case "clickhouse":
		return map[string]any{"uris": c.Clickhouse}
	case "flink":
		return map[string]any{"host_ports": c.Flink}
	}
	return nil
}
