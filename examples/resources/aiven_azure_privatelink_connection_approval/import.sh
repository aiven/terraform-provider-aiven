terraform import aiven_azure_privatelink_connection_approval.example PROJECT/SERVICE_NAME
# For a service with multiple Private Link connections, run this instead:
# terraform import aiven_azure_privatelink_connection_approval.example PROJECT/SERVICE_NAME/PRIVATELINK_CONNECTION_ID

# Without PRIVATELINK_CONNECTION_ID, the service must have exactly one Private Link connection.
