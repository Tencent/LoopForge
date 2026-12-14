package repo

import (
	"agentflow/internal/domain"
)

// gorm row models. These describe the physical tables shared by MySQL
// (mysql_schema.sql) and the sqlite test database (AutoMigrate). Domain
// entities live in a JSON payload column; only filterable/locking fields are
// real columns.
//
// Time fields are deliberately named Created/Updated (not CreatedAt/UpdatedAt)
// so gorm never auto-fills them; every writer sets them explicitly.

const (
	mysqlSyncConfigID = "default"
	mysqlSeedMarkerID = -1
)

// The migration order is part of the upgrade contract. A module can own
// several adjacent groups without reordering tables from other modules.
type schemaGroup struct {
	owner string
	rows  []any
}

func schemaGroups() []schemaGroup {
	return []schemaGroup{
		{"notifications", []any{domain.BotUserBinding{}, domain.BotBindingChallenge{}, domain.BotConnection{}, domain.BotConversation{}, domain.BotInteraction{}, notificationBotRow{}, botCredentialRow{}, botNativeSessionRow{}, botPendingDraftRow{}, botChatOriginRow{}, botClarifySessionRow{}, domain.NotificationDelivery{}}},
		{"identity", []any{userRow{}, localAccountRow{}, userConfigRow{}, gitSSHKeyRow{}, gitHTTPCredentialRow{}, authIntegrationRow{}, platformCodeBuddyKeyRow{}, platformModelKeyRow{}, apiTokenRow{}}},
		{"catalog", []any{genericTemplateRow{}}},
		{"platform", []any{insightSourceRow{}, insightExecutionRow{}}},
		{"projects", []any{projectRow{}, projectMemberRow{}, projectJoinRequestRow{}, projectCredentialRow{}, repositoryRow{}, businessDomainRow{}, businessDomainAssignmentRow{}}},
		{"catalog", []any{agentRow{}, ruleRow{}, skillRow{}, skillFileRow{}, mcpServerRow{}, mcpFileRow{}, executorRow{}, sandboxRow{}, workflowRow{}}},
		{"integrations", []any{syncConfigRow{}}},
		{"scheduling", []any{scheduleJobRow{}, scheduleJobExecutionRow{}, scheduleJobExecutionStatRow{}, sharedScheduleVersionRow{}}},
		{"issues", []any{issueRow{}, issueCommentRow{}, issueImageRow{}, issueAttachmentRow{}}},
		{"integrations", []any{trackerPushRow{}}},
		{"issues", []any{taskRow{}}},
		{"runs", []any{runAdmissionLockRow{}, runRow{}, runNodeRow{}, runEventRow{}, runTelemetryRow{}, runLogRow{}, runArtifactRow{}, runArtifactBlobRow{}, runArtifactBlobChunk{}, runEvalRow{}, runIssueAssetRow{}}},
		{"storage", []any{pendingObjectRow{}, runPreviewRow{}, previewSessionRow{}, previewBlobRow{}, WorkspaceCheckpoint{}, workspaceCheckpointChunk{}}},
		{"integrations", []any{mrDeliveryStateRow{}}},
		{"catalog", []any{definitionRevisionRow{}}},
		{"runners", []any{RunnerResourceEvent{}, runnerRow{}, runnerTaskRow{}, runnerTaskEventRow{}, userRunnerPrefRow{}, userProjectRunnerPrefRow{}, platformRunnerSettingsRow{}}},
		{"assistant", []any{assistantMemoryRow{}, assistantSessionRow{}, assistantMessageRow{}, assistantActivityChunkRow{}, assistantTaskRow{}, assistantGenerationRow{}, assistantSessionReadRow{}, assistantPreferenceRow{}, assistantDiagnosticsRow{}}},
		{"platform", []any{pluginVersionRow{}, projectPluginRow{}, pluginChangeRow{}}},
		{"collaboration", []any{squadRow{}, squadTaskRow{}, squadMessageRow{}, chatRoomRow{}, chatMessageRow{}, requirementSpaceRow{}, spaceMemberRow{}, spaceArtifactRow{}, spaceArtifactRevisionRow{}, spaceThreadRow{}}},
		{"platform", []any{engineInstanceRow{}}},
		{"knowledge", []any{knowledgeSettingsRow{}, knowledgeSubmissionRow{}, knowledgeConnectorRow{}, knowledgeConnectorUsageRow{}, knowledgeDocumentUsageRow{}, knowledgeUsageEventRow{}}},
		{"evolution", []any{evoPolicyRow{}, evoFindingRow{}, evoProposalRow{}, evoAssetGateRow{}, evoQueueRow{}, evoReplayRow{}, assetVersionRow{}, runAssetPinRow{}, evoSignalRow{}, evoSampleRow{}, evoSOPPolicyRow{}, evoBenchmarkRow{}, evoFlowRolloutRow{}}},
		{"platform", []any{platformSettingsRow{}}},
		{"identity", []any{PlatformGitSSHHost{}, PlatformGitHTTPSHost{}, PlatformGitHTTPHost{}}},
	}
}

func allModels() []any {
	var rows []any
	for _, g := range schemaGroups() {
		rows = append(rows, g.rows...)
	}
	return rows
}
