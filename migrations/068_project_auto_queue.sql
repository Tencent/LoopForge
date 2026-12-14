-- Repair rows populated by the original 010 migration. Never move a bound
-- runner, another quota bucket or a manually assigned workflow.
UPDATE runs
SET quota_bucket = CONCAT('project-auto:', quota_project_id)
WHERE quota_project_id <> ''
  AND (quota_bucket IS NULL OR quota_bucket = CONCAT('project:', quota_project_id))
  AND JSON_VALID(execution_context)
  AND JSON_UNQUOTE(JSON_EXTRACT(execution_context, '$.executionPool')) = 'project-auto'
  AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(execution_context, '$.executionMode')), '') = ''
  AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(execution_context, '$.executionRunnerId')), '') = '';
