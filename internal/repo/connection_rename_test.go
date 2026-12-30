package repo

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// A rename edits the name and nothing else. Every record that saved the old name
// keeps it, the connection still answers to it, and nothing has to be rewritten
// for the records to keep running.
func TestRenameKeepsStoredReferencesResolvable(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "rename-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("rename-owner")
	url := "https://api.example.com"
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"opencode": {
			{ID: "官方", Name: "官方", APIKey: "sk-a", BaseURL: &url, Default: true},
			{ID: "备份 Key", Name: "备份 Key", APIKey: "sk-b", BaseURL: &url},
		},
		"dsh": {
			{ID: "备份 Key", Name: "备份 Key", APIKey: "sk-c", BaseURL: &url, Default: true},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutAssistantSession(user.ID, domain.AssistantSession{
		ID: "chat-a", Executor: "opencode", Model: "mock-model-b", Connection: "备份 Key",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutAssistantTask(user.ID, domain.AssistantTask{
		ID: "nightly", Name: "夜间巡检", Model: "opencode:mock-model-b", Connection: "备份 Key", IntervalSec: 3600,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutScheduleJob(domain.ScheduleJob{
		ID: "job-a", Name: "Studio 巡检", ProjectID: "p-rename", OwnerUserID: user.ID,
		AssistantModel: "opencode:mock-model-b", AssistantConnection: "备份 Key", IntervalSec: 3600,
	}); err != nil {
		t.Fatal(err)
	}

	// The editor sends the stored identity and the new name beside it.
	before, _ := store.User(user.ID)
	identity := before.AgentCLIConnections["opencode"][1].ID
	current, _, err := renameConnectionInList(t, store, user.ID, "opencode", []string{"官方", "备份 Key"}, "备份 Key", "测试账号")
	if err != nil {
		t.Fatalf("rename refused: %v", err)
	}
	if len(current) != 2 || current[1] != "测试账号" {
		t.Fatalf("rename kept the wrong list: %v", current)
	}

	// Nothing was rewritten: the records still hold the name they were saved
	// with, and that name resolves to the same connection.
	session, ok := store.AssistantSession(user.ID, "chat-a")
	if !ok || session.Connection != "备份 Key" {
		t.Fatalf("the conversation was rewritten by a rename: %+v", session)
	}
	task, ok := store.AssistantTask(user.ID, "nightly")
	if !ok || task.Connection != "备份 Key" {
		t.Fatalf("the scheduled task was rewritten by a rename: %+v", task)
	}
	job, ok := store.ScheduleJob("job-a")
	if !ok || job.AssistantConnection != "备份 Key" {
		t.Fatalf("the Studio job was rewritten by a rename: %+v", job)
	}

	reloaded, _ := store.User(user.ID)
	resolved, ok := reloaded.WithConnection("opencode", "备份 Key")
	if !ok || resolved.AgentCLICredentials["opencode"].APIKey != "sk-b" {
		t.Fatalf("the old name no longer resolves to the renamed connection: %+v", resolved.AgentCLICredentials["opencode"])
	}
	if _, ok := reloaded.WithConnection("opencode", "测试账号"); !ok {
		t.Fatal("the new name does not resolve")
	}
	renamed := reloaded.AgentCLIConnections["opencode"][1]
	if renamed.ID != identity {
		t.Fatalf("a rename changed the identity: %+v", renamed)
	}
	if len(renamed.Aliases) != 1 || renamed.Aliases[0] != "备份 Key" {
		t.Fatalf("the old name was not kept as an alias: %+v", renamed)
	}
	// The same name on another CLI is a different connection and stays put.
	dsh := reloaded.AgentCLIConnections["dsh"]
	if len(dsh) != 1 || dsh[0].Name != "备份 Key" || dsh[0].Aliases != nil {
		t.Fatalf("the rename touched another CLI: %+v", dsh)
	}
}

// An alias resolves inside its own CLI only: the name never identified a
// connection on its own, so renaming one CLI's connection leaves the other one
// answering to that name.
func TestRenameKeepsAliasesPerCLI(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "rename-scope-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("rename-scope-owner")
	url := "https://api.example.com"
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"opencode": {
			{ID: "共享名", Name: "共享名", APIKey: "sk-a", BaseURL: &url, Default: true},
		},
		"dsh": {
			{ID: "共享名", Name: "共享名", APIKey: "sk-b", BaseURL: &url, Default: true},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := renameConnectionInList(t, store, user.ID, "opencode", []string{"共享名"}, "共享名", "opencode 专用"); err != nil {
		t.Fatalf("rename refused: %v", err)
	}
	reloaded, _ := store.User(user.ID)
	// Both CLIs still answer to 共享名, each with its own key.
	opencode, ok := reloaded.WithConnection("opencode", "共享名")
	if !ok || opencode.AgentCLICredentials["opencode"].APIKey != "sk-a" {
		t.Fatalf("opencode stopped answering to the old name: %+v", opencode.AgentCLICredentials["opencode"])
	}
	dsh, ok := reloaded.WithConnection("dsh", "共享名")
	if !ok || dsh.AgentCLICredentials["dsh"].APIKey != "sk-b" {
		t.Fatalf("the rename followed a name into another CLI: %+v", dsh.AgentCLICredentials["dsh"])
	}
}

// A Studio job that names a connection runs unattended on it, so deleting that
// connection clears the name and the job falls back to the default, reported in
// the same save.
func TestDeleteConnectionMovesAStudioJobBackToTheDefault(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "studio-conn-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("studio-conn-owner")
	url := "https://api.example.com"
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"opencode": {
			{ID: "官方", Name: "官方", APIKey: "sk-a", BaseURL: &url, Default: true},
			{ID: "备份 Key", Name: "备份 Key", APIKey: "sk-b", BaseURL: &url},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutScheduleJob(domain.ScheduleJob{
		ID: "studio-nightly", Name: "夜间巡检", ProjectID: "p-studio", OwnerUserID: user.ID,
		AssistantModel: "opencode:mock-model-b", AssistantConnection: "备份 Key", IntervalSec: 3600,
	}); err != nil {
		t.Fatal(err)
	}
	// 官方 is not named by the job, so it deletes without a report.
	if _, _, err := connectionDrop(t, store, user.ID, "opencode", []string{"官方", "备份 Key"}, "官方"); err != nil {
		t.Fatalf("unused connection delete refused: %v", err)
	}
	_, saved, err := connectionDrop(t, store, user.ID, "opencode", []string{"备份 Key"}, "备份 Key")
	if err != nil {
		t.Fatalf("delete of a connection a Studio job runs on was refused: %v", err)
	}
	if len(saved.ConnectionWarnings) != 1 ||
		!strings.Contains(saved.ConnectionWarnings[0], "1 个 Studio 定时任务") ||
		!strings.Contains(saved.ConnectionWarnings[0], "备份 Key") {
		t.Fatalf("wrong warning about the Studio job: %+v", saved.ConnectionWarnings)
	}
	job, ok := store.ScheduleJob("studio-nightly")
	if !ok || job.AssistantConnection != "" || job.AssistantModel != "opencode:mock-model-b" {
		t.Fatalf("the Studio job kept the deleted name: %+v", job)
	}
}

// Deleting a connection that had been renamed still reaches the records that
// saved the old name: the alias is what they hold.
func TestDeleteReachesRecordsNamingAnAlias(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "alias-delete-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("alias-delete-owner")
	url := "https://api.example.com"
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"opencode": {
			{ID: "官方", Name: "官方", APIKey: "sk-a", BaseURL: &url, Default: true},
			{ID: "旧名", Name: "旧名", APIKey: "sk-b", BaseURL: &url},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := renameConnectionInList(t, store, user.ID, "opencode", []string{"官方", "旧名"}, "旧名", "新名"); err != nil {
		t.Fatalf("rename refused: %v", err)
	}
	if err := store.PutScheduleJob(domain.ScheduleJob{
		ID: "studio-alias", Name: "旧名定时任务", ProjectID: "p-alias", OwnerUserID: user.ID,
		AssistantModel: "opencode:mock-model-b", AssistantConnection: "旧名", IntervalSec: 3600,
	}); err != nil {
		t.Fatal(err)
	}
	_, saved, err := connectionDrop(t, store, user.ID, "opencode", []string{"官方", "新名"}, "新名")
	if err != nil {
		t.Fatalf("delete of a renamed connection was refused: %v", err)
	}
	if len(saved.ConnectionWarnings) != 1 || !strings.Contains(saved.ConnectionWarnings[0], "1 个 Studio 定时任务") {
		t.Fatalf("the delete missed a record holding the old name: %+v", saved.ConnectionWarnings)
	}
	job, ok := store.ScheduleJob("studio-alias")
	if !ok || job.AssistantConnection != "" {
		t.Fatalf("the record kept a deleted connection's old name: %+v", job)
	}
}

func TestRenameConnectionWithoutReferencesIsQuiet(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "rename-quiet-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("rename-quiet-owner")
	url := "https://api.example.com"
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"opencode": {
			{ID: "只此一条", Name: "只此一条", APIKey: "sk-a", BaseURL: &url, Default: true},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := renameConnectionInList(t, store, user.ID, "opencode", []string{"只此一条"}, "只此一条", "改个名"); err != nil {
		t.Fatalf("rename refused: %v", err)
	}
	reloaded, _ := store.User(user.ID)
	if names := connectionNames(reloaded.AgentCLIConnections["opencode"]); strings.Join(names, ",") != "改个名" {
		t.Fatalf("rename did not stick: %v", names)
	}
}

// renameConnectionInList saves the list with one connection under a new name.
func renameConnectionInList(
	t *testing.T, store *Store, userID int64, kind string, current []string, from, to string,
) ([]string, domain.User, error) {
	t.Helper()
	identities := storedConnectionIDs(t, store, userID, kind)
	updates := make([]AgentCLIConnectionUpdate, 0, len(current))
	url := "https://api.example.com"
	for index, name := range current {
		entry := AgentCLIConnectionUpdate{ID: identities[name], Name: name, BaseURL: &url, Default: index == 0}
		if name == from {
			entry.Name = to
		}
		updates = append(updates, entry)
	}
	saved, err := store.UpdateUserCredentials(userID, UserCredentialUpdate{
		AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{kind: updates},
	})
	if err != nil {
		return current, domain.User{}, err
	}
	return connectionNames(saved.AgentCLIConnections[kind]), saved, nil
}

func connectionNames(list []domain.AgentCLIConnection) []string {
	out := make([]string, 0, len(list))
	for _, conn := range list {
		out = append(out, conn.Name)
	}
	return out
}
