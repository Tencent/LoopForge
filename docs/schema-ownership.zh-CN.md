# 数据库模型归属

按增量建表顺序列出 GORM 管理的表。列数来自模型定义，另行执行的 SQL 生成列和历史表不在此表中。

| 序号 | 模块 | 表 | 列数 | 主键 |
|---:|---|---|---:|---|
| 1 | notifications | bot_user_bindings | 13 | [id] |
| 2 | notifications | bot_binding_challenges | 11 | [id] |
| 3 | notifications | bot_connections | 12 | [bot_id] |
| 4 | notifications | bot_conversations | 6 | [id] |
| 5 | notifications | bot_interactions | 43 | [id] |
| 6 | notifications | notification_bots | 11 | [id] |
| 7 | notifications | user_bot_credentials | 2 | [bot_id] |
| 8 | notifications | bot_native_sessions | 18 | [id] |
| 9 | notifications | bot_pending_drafts | 22 | [id] |
| 10 | notifications | bot_chat_origins | 11 | [id] |
| 11 | notifications | bot_clarify_sessions | 17 | [id] |
| 12 | notifications | notification_deliveries | 40 | [id] |
| 13 | identity | users | 12 | [id] |
| 14 | identity | local_accounts | 2 | [user_id] |
| 15 | identity | user_configs | 18 | [user_id] |
| 16 | identity | user_git_ssh_keys | 5 | [user_id id] |
| 17 | identity | user_git_http_credentials | 10 | [user_id id] |
| 18 | identity | auth_integrations | 2 | [provider] |
| 19 | identity | platform_codebuddy_keys | 6 | [id] |
| 20 | identity | platform_model_keys | 7 | [provider] |
| 21 | identity | api_tokens | 10 | [id] |
| 22 | catalog | generic_templates | 4 | [id] |
| 23 | platform | insight_sources | 6 | [id] |
| 24 | platform | insight_executions | 9 | [id] |
| 25 | projects | projects | 8 | [id] |
| 26 | projects | project_members | 4 | [project_id user_id] |
| 27 | projects | project_join_requests | 10 | [id] |
| 28 | projects | project_credentials | 8 | [id] |
| 29 | projects | repositories | 6 | [id] |
| 30 | projects | business_domains | 6 | [id] |
| 31 | projects | business_domain_assignments | 7 | [id] |
| 32 | catalog | agents | 4 | [id] |
| 33 | catalog | rules | 4 | [id] |
| 34 | catalog | skills | 4 | [id] |
| 35 | catalog | skill_files | 7 | [skill_id path] |
| 36 | catalog | mcp_servers | 4 | [id] |
| 37 | catalog | mcp_files | 7 | [mcp_id path] |
| 38 | catalog | executors | 4 | [id] |
| 39 | catalog | sandboxes | 3 | [id] |
| 40 | catalog | workflows | 8 | [id] |
| 41 | integrations | sync_config | 3 | [id] |
| 42 | scheduling | schedule_jobs | 5 | [id] |
| 43 | scheduling | schedule_job_executions | 8 | [id] |
| 44 | scheduling | schedule_job_execution_stats | 16 | [job_id bucket_hour] |
| 45 | scheduling | shared_schedule_versions | 5 | [id] |
| 46 | issues | issues | 13 | [id] |
| 47 | issues | issue_comments | 4 | [id] |
| 48 | issues | issue_images | 6 | [issue_id id] |
| 49 | issues | issue_attachments | 8 | [issue_id id] |
| 50 | integrations | tracker_pushes | 7 | [issue_id] |
| 51 | issues | tasks | 7 | [id] |
| 52 | runs | run_admission_locks | 1 | [id] |
| 53 | runs | runs | 35 | [id] |
| 54 | runs | run_nodes | 5 | [run_id node_id] |
| 55 | runs | run_events | 8 | [run_id seq] |
| 56 | runs | run_telemetry | 3 | [run_id seq] |
| 57 | runs | run_logs | 3 | [run_id seq] |
| 58 | runs | run_artifacts | 13 | [id] |
| 59 | runs | run_artifact_blobs | 5 | [run_id id] |
| 60 | runs | run_artifact_blob_chunks | 4 | [run_id blob_id sequence] |
| 61 | runs | run_evals | 10 | [id] |
| 62 | runs | run_issue_assets | 8 | [run_id id legacy_image] |
| 63 | storage | object_gc | 3 | [token] |
| 64 | storage | run_previews | 26 | [id] |
| 65 | storage | preview_sessions | 8 | [id] |
| 66 | storage | preview_blobs | 5 | [sha256] |
| 67 | storage | run_workspace_checkpoints | 20 | [run_id] |
| 68 | storage | run_workspace_checkpoint_chunks | 7 | [run_id archive_id sequence] |
| 69 | integrations | mr_delivery_states | 11 | [mr_project mr_iid] |
| 70 | catalog | definition_revisions | 8 | [id] |
| 71 | runners | runner_resource_events | 8 | [id] |
| 72 | runners | runners | 21 | [id] |
| 73 | runners | runner_tasks | 14 | [id] |
| 74 | runners | runner_task_events | 5 | [task_id seq] |
| 75 | runners | user_runner_prefs | 3 | [user_id] |
| 76 | runners | user_project_runner_prefs | 4 | [user_id project_id] |
| 77 | runners | platform_runner_settings | 5 | [id] |
| 78 | assistant | assistant_memories | 13 | [id] |
| 79 | assistant | assistant_sessions | 10 | [id] |
| 80 | assistant | assistant_messages | 4 | [session_id position] |
| 81 | assistant | assistant_activity_chunks | 5 | [session_id trace_ref chunk_no] |
| 82 | assistant | assistant_tasks | 10 | [id] |
| 83 | assistant | assistant_generations | 10 | [session_id] |
| 84 | assistant | assistant_session_reads | 4 | [user_id session_id] |
| 85 | assistant | assistant_preferences | 13 | [user_id] |
| 86 | assistant | assistant_diagnostics | 5 | [generation_id] |
| 87 | platform | plugin_versions | 5 | [plugin_id version] |
| 88 | platform | project_plugins | 3 | [project_id plugin_id] |
| 89 | platform | plugin_changes | 8 | [sequence] |
| 90 | collaboration | issue_squads | 6 | [project_id issue_id] |
| 91 | collaboration | issue_squad_tasks | 20 | [id] |
| 92 | collaboration | issue_squad_messages | 13 | [id] |
| 93 | collaboration | chat_rooms | 7 | [id] |
| 94 | collaboration | chat_messages | 8 | [id] |
| 95 | collaboration | requirement_spaces | 6 | [id] |
| 96 | collaboration | space_members | 4 | [space_id user_id] |
| 97 | collaboration | space_artifacts | 7 | [id] |
| 98 | collaboration | space_artifact_revisions | 5 | [artifact_id version] |
| 99 | collaboration | space_threads | 5 | [id] |
| 100 | platform | engine_instances | 6 | [instance_id] |
| 101 | knowledge | knowledge_settings | 4 | [id] |
| 102 | knowledge | knowledge_submissions | 8 | [id] |
| 103 | knowledge | knowledge_connectors | 10 | [id] |
| 104 | knowledge | knowledge_connector_usage_counts | 10 | [owner_user_id connector_id] |
| 105 | knowledge | knowledge_document_usage_counts | 15 | [owner_user_id connector_id document_key] |
| 106 | knowledge | knowledge_usage_events | 31 | [id] |
| 107 | evolution | evo_policies | 6 | [asset_kind asset_id] |
| 108 | evolution | evo_findings | 8 | [id] |
| 109 | evolution | evo_proposals | 9 | [id] |
| 110 | evolution | evo_asset_gates | 2 | [asset_kind asset_id] |
| 111 | evolution | evo_queue | 9 | [id] |
| 112 | evolution | evo_replays | 7 | [id] |
| 113 | evolution | asset_versions | 8 | [asset_kind asset_id version] |
| 114 | evolution | run_asset_pins | 6 | [run_id asset_kind asset_id] |
| 115 | evolution | evo_signals | 6 | [id] |
| 116 | evolution | evo_samples | 4 | [project_id run_id] |
| 117 | evolution | evo_sop_policies | 4 | [project_id workflow_id] |
| 118 | evolution | evo_benchmarks | 7 | [project_id workflow_id version] |
| 119 | evolution | evo_flow_rollouts | 6 | [id] |
| 120 | platform | platform_settings | 3 | [id] |
| 121 | identity | platform_git_ssh_hosts | 3 | [host] |
| 122 | identity | platform_git_https_hosts | 4 | [host] |
| 123 | identity | platform_git_http_hosts | 2 | [host] |
