# --- Agent cloud access: off unless var.agent_cloud ---------------------------
# Agents on the devbox (caves, Claude Code) use AWS through two roles they
# assume from the instance, never through the instance role itself:
#   <hostname>-<owner>-agent-read-only  look at the account, read no data
#   <hostname>-<owner>-agent-sandbox    create and change, never delete
# and a VPC of their own, apart from the devbox's default VPC, for what they
# create. There is no NAT gateway, so nothing here is billed by the hour; what
# agents create is billed (the monthly budget alert covers the account).
# The policies are ADLC's, copied into policies/ (see policies/README.md).

locals {
  agents       = var.agent_cloud ? 1 : 0
  agent_prefix = "${var.hostname}-${var.owner}-agent"
  agent_tags   = { "caves:devbox" = var.hostname }

  # Only the devbox's instance role may become an agent role.
  agent_trust = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { AWS = aws_iam_role.devbox.arn }
      Action    = ["sts:AssumeRole", "sts:TagSession"]
    }]
  })
}

data "aws_availability_zones" "agents" {
  count = local.agents
  state = "available"
}

resource "aws_vpc" "agents" {
  count                = local.agents
  cidr_block           = var.agent_vpc_cidr
  enable_dns_hostnames = true
  tags                 = merge(local.agent_tags, { Name = "${local.agent_prefix}s" })
}

# Two public subnets in two zones: what agents run is reachable without a NAT
# gateway, and a load balancer (deploy previews) has the two zones it needs.
resource "aws_subnet" "agents" {
  count                   = local.agents * 2
  vpc_id                  = aws_vpc.agents[0].id
  cidr_block              = cidrsubnet(var.agent_vpc_cidr, 4, count.index)
  availability_zone       = data.aws_availability_zones.agents[0].names[count.index]
  map_public_ip_on_launch = true
  tags                    = merge(local.agent_tags, { Name = "${local.agent_prefix}s-${count.index}" })
}

resource "aws_internet_gateway" "agents" {
  count  = local.agents
  vpc_id = aws_vpc.agents[0].id
  tags   = merge(local.agent_tags, { Name = "${local.agent_prefix}s" })
}

resource "aws_route_table" "agents" {
  count  = local.agents
  vpc_id = aws_vpc.agents[0].id
  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.agents[0].id
  }
  tags = merge(local.agent_tags, { Name = "${local.agent_prefix}s" })
}

resource "aws_route_table_association" "agents" {
  count          = local.agents * 2
  subnet_id      = aws_subnet.agents[count.index].id
  route_table_id = aws_route_table.agents[0].id
}

resource "aws_iam_role" "agent_read_only" {
  count              = local.agents
  name               = "${local.agent_prefix}-read-only"
  assume_role_policy = local.agent_trust
  tags               = local.agent_tags
}

# ViewOnlyAccess lists and describes without reading data (no objects, rows,
# logs or secrets); ADLC's deny rules keep it that way if more is attached.
resource "aws_iam_role_policy_attachment" "agent_view_only" {
  count      = local.agents
  role       = aws_iam_role.agent_read_only[0].name
  policy_arn = "arn:aws:iam::aws:policy/job-function/ViewOnlyAccess"
}

resource "aws_iam_role_policy" "agent_read_only" {
  count  = local.agents
  name   = "adlc-read-only"
  role   = aws_iam_role.agent_read_only[0].name
  policy = file("${path.module}/policies/agent-read-only.json")
}

resource "aws_iam_role" "agent_sandbox" {
  count              = local.agents
  name               = "${local.agent_prefix}-sandbox"
  assume_role_policy = local.agent_trust
  tags               = local.agent_tags
}

resource "aws_iam_role_policy" "agent_sandbox" {
  count  = local.agents
  name   = "adlc-write-no-delete"
  role   = aws_iam_role.agent_sandbox[0].name
  policy = file("${path.module}/policies/agent-write-no-delete.json")
}

# The instance role may become the two agent roles, and nothing else.
resource "aws_iam_role_policy" "devbox_assumes_agent_roles" {
  count = local.agents
  name  = "assume-agent-roles"
  role  = aws_iam_role.devbox.name
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["sts:AssumeRole", "sts:TagSession"]
      Resource = [aws_iam_role.agent_read_only[0].arn, aws_iam_role.agent_sandbox[0].arn]
    }]
  })
}

# What caves serve reads to show each agent's trail to the machine's
# operators: the agents' tagged resources, as the read-only role (AWS's
# ViewOnlyAccess lists them by service, not by tag) ...
resource "aws_iam_role_policy" "agent_read_only_tags" {
  count = local.agents
  name  = "find-tagged-resources"
  role  = aws_iam_role.agent_read_only[0].name
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["tag:GetResources"]
      Resource = "*"
    }]
  })
}

# ... and what agents cost, by their `caves:agent` tag, as the instance role:
# ADLC's read-only policy refuses all of Cost Explorer, and agents must not
# see the account's bill. Each Cost Explorer request is billed ($0.01); caves
# asks at most once an hour, when an operator asks.
resource "aws_iam_role_policy" "devbox_reads_agent_costs" {
  count = local.agents
  name  = "read-agent-costs"
  role  = aws_iam_role.devbox.name
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["ce:GetCostAndUsage", "ce:ListCostAllocationTags"]
      Resource = "*"
    }]
  })
}
