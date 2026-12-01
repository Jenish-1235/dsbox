output "instance_id" {
  value = aws_instance.devbox.id
}

output "data_volume_id" {
  value = aws_ebs_volume.data.id
}

output "ssm_shell" {
  description = "Break-glass shell (no SSH or Tailscale needed)."
  value       = "aws ssm start-session --profile ${var.aws_profile} --region ${var.region} --target ${aws_instance.devbox.id}"
}

output "aws_profile" {
  value = var.aws_profile
}

output "region" {
  value = var.region
}

output "owner" {
  value = var.owner
}

output "agent_roles" {
  description = "The roles agents assume (agent_cloud), or null."
  value = var.agent_cloud ? {
    read_only = aws_iam_role.agent_read_only[0].arn
    sandbox   = aws_iam_role.agent_sandbox[0].arn
  } : null
}

output "agent_network" {
  description = "The agents' VPC and subnets (agent_cloud), or null."
  value = var.agent_cloud ? {
    vpc_id     = aws_vpc.agents[0].id
    subnet_ids = aws_subnet.agents[*].id
  } : null
}

output "previews" {
  description = "What deploy previews share (agent_cloud with the deploy-previews feature), or null."
  value = local.previews == 1 ? {
    cluster       = aws_ecs_cluster.previews[0].name
    repository    = aws_ecr_repository.previews[0].repository_url
    log_group     = aws_cloudwatch_log_group.previews[0].name
    task_role     = aws_iam_role.preview_task[0].arn
    teardown_role = aws_iam_role.preview_teardown[0].arn
  } : null
}

output "features" {
  description = "What ds setup offers on the devbox, agent-cloud included when agent_cloud is on."
  value       = local.machine_features
}
