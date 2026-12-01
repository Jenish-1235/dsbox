# Per-devbox values go in <ops>/envs/<name>.tfvars (see envs/example.tfvars).
# The ones without a default are required.

variable "region" {
  description = "AWS region for the devbox."
  type        = string
}

variable "aws_profile" {
  description = "Local AWS CLI profile for the account the devbox lives in."
  type        = string
}

variable "expected_account_id" {
  description = "Guard rail: refuse to run against any other AWS account."
  type        = string
}

variable "owner" {
  description = "Who the box is for: the developer's Linux user name (provision.sh --user). Used in tags and resource names."
  type        = string
}

variable "alert_email" {
  description = "Where budget alerts go."
  type        = string
}

variable "hostname" {
  description = "Linux hostname; also becomes the Tailscale machine name."
  type        = string
  default     = "devbox"
}

variable "instance_type" {
  description = "Instance type. Changing it is a stop/start, no data loss. r7i.xlarge = 4 vCPU / 32 GiB, m7i.xlarge = 4 vCPU / 16 GiB."
  type        = string
  default     = "r7i.xlarge"
}

variable "availability_zone" {
  description = "AZ for the instance and its data volume (they must match). Empty means the region's \"a\" zone."
  type        = string
  default     = ""
}

variable "timezone" {
  description = "Timezone of the machine (set on first boot)."
  type        = string
  default     = "UTC"
}

variable "root_volume_gb" {
  description = "OS disk. Disposable: everything that matters lives on the data volume."
  type        = number
  default     = 50
}

variable "data_volume_gb" {
  description = "Persistent disk for /home and Docker. Can be grown online later."
  type        = number
  default     = 500
}

variable "snapshot_time_utc" {
  description = "When the daily data-volume snapshot runs, HH:MM in UTC. Pick a time the developer is usually offline."
  type        = string
  default     = "20:30"
}

variable "snapshot_retain_days" {
  description = "How many daily snapshots of the data volume to keep."
  type        = number
  default     = 7
}

variable "monthly_budget_usd" {
  description = "Budget alert threshold for the whole account."
  type        = number
  default     = 250
}

variable "instance_admin" {
  description = "Give the VM's instance role AdministratorAccess on its account, so aws on the VM (and anything running there, agents included) can manage the whole account. Off by default."
  type        = bool
  default     = false
}

variable "agent_cloud" {
  description = "Give agents on the devbox AWS access through two roles (read-only, and create-but-never-delete) and a VPC of their own in this account. Off by default."
  type        = bool
  default     = false
}

variable "agent_vpc_cidr" {
  description = "The agents' VPC's address range, used only with agent_cloud. It must not overlap networks the agents' resources need to reach."
  type        = string
  default     = "10.42.0.0/16"
  # AWS takes VPCs from /16 to /28 and no subnet smaller than /28; agents.tf
  # cuts the range into subnets four bits smaller, so /16 to /24. AWS also
  # wants it written from its network address (10.42.0.0/16, not 10.42.1.0/16).
  validation {
    condition = try(
      cidrhost(var.agent_vpc_cidr, 0) == split("/", var.agent_vpc_cidr)[0] &&
      can(regex("^[0-9.]+/[0-9]+$", var.agent_vpc_cidr)) &&
      contains(range(16, 25), tonumber(split("/", var.agent_vpc_cidr)[1])),
      false
    )
    error_message = "agent_vpc_cidr must be an IPv4 range from /16 to /24 that starts at its network address, such as 10.42.0.0/16."
  }
}

variable "features" {
  description = "What ds setup offers on the devbox at first login: caves, adlc, pushes, gitlab, deploy-previews (which needs agent_cloud). Written by just new-devbox; agent cloud access itself is agent_cloud."
  type        = list(string)
  default     = ["caves", "adlc", "pushes"]
  validation {
    condition     = alltrue([for f in var.features : contains(["caves", "adlc", "pushes", "gitlab", "deploy-previews"], f)])
    error_message = "features may hold caves, adlc, pushes, gitlab and deploy-previews (agent cloud access is agent_cloud = true)."
  }
}
