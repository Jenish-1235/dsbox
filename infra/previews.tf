# --- Deploy previews: only with agent_cloud and the deploy-previews feature ----
# caves deploys each agent's branch as a container on ECS Fargate in the
# agents' VPC (ADLC's infra/modules/fargate-preview), creating it with the
# agent's own sandbox role, and proxies it on the tailnet. What every preview
# shares is made here, once: a cluster, an image repository, a log group, the
# role tasks pull and log with, and the role the devbox removes previews with.
# None of it is billed by the hour; a running preview is (about $0.018 an hour
# in ap-south-1, see ADLC's module README).

locals {
  previews       = var.agent_cloud && contains(var.features, "deploy-previews") ? 1 : 0
  preview_prefix = "${local.agent_prefix}-previews"
  # Lets the teardown role (policies/agent-preview-teardown.json) delete images.
  preview_repository_tags = merge(local.agent_tags, { "caves:previews" = "images" })
}

# ECS makes this role itself the first time a cluster is created, which the
# agents' roles may not do (they create no IAM). An account that already has
# it (another devbox with previews) imports it instead:
#   tofu import 'aws_iam_service_linked_role.ecs[0]' arn:aws:iam::<account>:role/aws-service-role/ecs.amazonaws.com/AWSServiceRoleForECS
resource "aws_iam_service_linked_role" "ecs" {
  count            = local.previews
  aws_service_name = "ecs.amazonaws.com"
}

resource "aws_ecs_cluster" "previews" {
  count = local.previews
  name  = local.preview_prefix
  tags  = local.agent_tags

  depends_on = [aws_iam_service_linked_role.ecs]
}

resource "aws_ecr_repository" "previews" {
  count                = local.previews
  name                 = local.preview_prefix
  image_tag_mutability = "MUTABLE"
  # Removing the devbox removes the images too.
  force_delete = true
  tags         = local.preview_repository_tags
}

# A safety net under the teardown: an image a redeploy replaced goes after a
# day, and the repository never holds more than 30.
resource "aws_ecr_lifecycle_policy" "previews" {
  count      = local.previews
  repository = aws_ecr_repository.previews[0].name
  policy = jsonencode({
    rules = [
      {
        rulePriority = 1
        description  = "Images a redeploy replaced"
        selection    = { tagStatus = "untagged", countType = "sinceImagePushed", countUnit = "days", countNumber = 1 }
        action       = { type = "expire" }
      },
      {
        rulePriority = 2
        description  = "At most 30 images"
        selection    = { tagStatus = "any", countType = "imageCountMoreThan", countNumber = 30 }
        action       = { type = "expire" }
      },
    ]
  })
}

# Kept three days: the agents' roles cannot set a retention, so it is set here.
resource "aws_cloudwatch_log_group" "previews" {
  count             = local.previews
  name              = "/${local.agent_prefix}/previews"
  retention_in_days = 3
  tags              = local.agent_tags
}

# The role a preview's task pulls its image and writes its logs with. Under
# /agent-sandbox/, the one path the agents' sandbox role may pass to a task.
resource "aws_iam_role" "preview_task" {
  count = local.previews
  name  = "${local.agent_prefix}-preview-task"
  path  = "/agent-sandbox/"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "ecs-tasks.amazonaws.com" }
      Action    = "sts:AssumeRole"
    }]
  })
  tags = local.agent_tags
}

resource "aws_iam_role_policy" "preview_task" {
  count = local.previews
  name  = "pull-and-log"
  role  = aws_iam_role.preview_task[0].name
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect   = "Allow"
        Action   = "ecr:GetAuthorizationToken"
        Resource = "*"
      },
      {
        Effect   = "Allow"
        Action   = ["ecr:BatchGetImage", "ecr:GetDownloadUrlForLayer", "ecr:BatchCheckLayerAvailability"]
        Resource = aws_ecr_repository.previews[0].arn
      },
      {
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "${aws_cloudwatch_log_group.previews[0].arn}:*"
      },
    ]
  })
}

# The devbox's own identity for removing previews (when a pull or merge
# request closes, or a preview outlives its time). Never given to an agent.
# ADLC's policy reads the devbox and the agents' VPC from these tags.
resource "aws_iam_role" "preview_teardown" {
  count              = local.previews
  name               = "${local.agent_prefix}-preview-teardown"
  assume_role_policy = local.agent_trust
  tags               = merge(local.agent_tags, { "caves:vpc" = aws_vpc.agents[0].id })
}

resource "aws_iam_role_policy" "preview_teardown" {
  count  = local.previews
  name   = "adlc-preview-teardown"
  role   = aws_iam_role.preview_teardown[0].name
  policy = file("${path.module}/policies/agent-preview-teardown.json")
}

# The instance role may become the teardown role too.
resource "aws_iam_role_policy" "devbox_assumes_preview_teardown" {
  count = local.previews
  name  = "assume-preview-teardown"
  role  = aws_iam_role.devbox.name
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["sts:AssumeRole", "sts:TagSession"]
      Resource = aws_iam_role.preview_teardown[0].arn
    }]
  })
}
