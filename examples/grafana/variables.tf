variable "aiven_token" {
  description = "Aiven token"
  type        = string
}

variable "aiven_project" {
  description = "Aiven project name"
  type        = string
}

variable "grafana_service_name" {
  description = "Name of the Grafana service"
  type        = string
  default     = "example-grafana-service"
}
