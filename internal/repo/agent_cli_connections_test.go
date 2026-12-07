package repo

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestDecodeAgentCLIConnectionsReadsSingleCredential(t *testing.T) {
	raw := `{"dsh":{"apiKey":"sk-old","baseUrl":"https://a.example","protocol":"chat"}}`
	conns := decodeAgentCLIConnections(raw)
	list := conns["dsh"]
	if len(list) != 1 {
		t.Fatalf("got %d connections, want 1", len(list))
	}
	if !list[0].Default {
		t.Fatalf("single legacy credential must become the default connection")
	}
	if list[0].APIKey != "sk-old" || list[0].BaseURL != "https://a.example" || list[0].Protocol != "chat" {
		t.Fatalf("credential fields lost: %+v", list[0])
	}
	if list[0].ID == "" {
		t.Fatalf("connection without an id")
	}
}

func TestDecodeAgentCLIConnectionsKeepsListAndDefault(t *testing.T) {
	raw := `{"opencode":{
		"apiKey":"sk-a","baseUrl":"https://a.example",
		"connections":[
			{"id":"oc-1","name":"官方","apiKey":"sk-a","baseUrl":"https://a.example"},
			{"id":"oc-2","name":"备用","apiKey":"sk-b","baseUrl":"https://a.example","default":true}
		]}}`
	list := decodeAgentCLIConnections(raw)["opencode"]
	if len(list) != 2 {
		t.Fatalf("got %d connections, want 2", len(list))
	}
	if list[0].Default || !list[1].Default {
		t.Fatalf("default must stay on the second connection: %+v", list)
	}
	legacy := DefaultAgentCLICredentials(map[string][]domain.AgentCLIConnection{"opencode": list})
	if legacy["opencode"].APIKey != "sk-b" {
		t.Fatalf("legacy view must mirror the default connection, got %q", legacy["opencode"].APIKey)
	}
}

func TestEncodeAgentCLIConnectionsRoundTrip(t *testing.T) {
	conns := map[string][]domain.AgentCLIConnection{
		"kimi": {
			{ID: "kimi-1", Name: "官方", APIKey: "sk-a", BaseURL: "https://a.example"},
			{ID: "kimi-2", Name: "备用", APIKey: "sk-b", BaseURL: "https://a.example", Default: true},
		},
	}
	encoded, ok := encodeAgentCLIConnections(conns, nil).(string)
	if !ok {
		t.Fatalf("encode returned no string")
	}
	// The top-level fields stay readable for a build that only knows the
	// single-credential shape.
	var legacy map[string]domain.AgentCLICredential
	if err := json.Unmarshal([]byte(encoded), &legacy); err != nil {
		t.Fatalf("legacy decode failed: %v", err)
	}
	if legacy["kimi"].APIKey != "sk-b" {
		t.Fatalf("top-level fields must mirror the default connection, got %q", legacy["kimi"].APIKey)
	}
	back := decodeAgentCLIConnections(encoded)["kimi"]
	if len(back) != 2 || !back[1].Default || back[0].Name != "官方" {
		t.Fatalf("round trip changed the list: %+v", back)
	}
}

func TestApplyAgentCLIConnectionSetsAddsAndKeepsKeys(t *testing.T) {
	user := domain.User{AgentCLIConnections: map[string][]domain.AgentCLIConnection{
		"dsh": {{ID: "dsh-1", Name: "官方", APIKey: "sk-old", BaseURL: "https://a.example", Default: true}},
	}}
	models := []domain.CLIModel{{ID: "deepseek-v4-pro"}}
	baseURL := "https://a.example"
	err := applyAgentCLIConnectionSets(&user, map[string][]AgentCLIConnectionUpdate{
		"dsh": {
			{ID: "dsh-1", Name: "官方直连", Default: false},
			{Name: "备用", APIKey: "sk-new", BaseURL: &baseURL, Default: true, Models: &models},
		},
	})
	if err != nil {
		t.Fatalf("set failed: %v", err)
	}
	list := user.AgentCLIConnections["dsh"]
	if len(list) != 2 {
		t.Fatalf("got %d connections, want 2: %+v", len(list), list)
	}
	if list[0].APIKey != "sk-old" || list[0].Name != "官方直连" {
		t.Fatalf("rename must keep the stored key: %+v", list[0])
	}
	if list[1].ID == "" || list[1].Name != "备用" || list[1].APIKey != "sk-new" || !list[1].Default {
		t.Fatalf("new connection not stored as submitted: %+v", list[1])
	}
	if user.AgentCLICredentials["dsh"].APIKey != "sk-new" {
		t.Fatalf("default connection not reflected in the single-credential view")
	}
}

func TestApplyAgentCLIConnectionSetsDeletesAndRejects(t *testing.T) {
	user := domain.User{AgentCLIConnections: map[string][]domain.AgentCLIConnection{
		"kimi": {
			{ID: "kimi-1", Name: "A", APIKey: "sk-a", Default: true},
			{ID: "kimi-2", Name: "B", APIKey: "sk-b"},
		},
	}}
	if err := applyAgentCLIConnectionSets(&user, map[string][]AgentCLIConnectionUpdate{
		"kimi": {{ID: "kimi-1", Name: "A", Default: true}},
	}); err != nil {
		t.Fatalf("set failed: %v", err)
	}
	// The kept entry keeps the id it was saved under, so a record naming it
	// still resolves after the save.
	if list := user.AgentCLIConnections["kimi"]; len(list) != 1 || list[0].ID != "kimi-1" || list[0].Name != "A" {
		t.Fatalf("left-out connection not deleted: %+v", list)
	}

	tooMany := make([]AgentCLIConnectionUpdate, 0, MaxAgentCLIConnections+1)
	for i := 0; i <= MaxAgentCLIConnections; i++ {
		tooMany = append(tooMany, AgentCLIConnectionUpdate{Name: "x" + strconv.Itoa(i), APIKey: "sk"})
	}
	if err := applyAgentCLIConnectionSets(&user, map[string][]AgentCLIConnectionUpdate{"kimi": tooMany}); err == nil {
		t.Fatal("connection limit not enforced")
	}
	if err := applyAgentCLIConnectionSets(&user, map[string][]AgentCLIConnectionUpdate{
		"kimi": {{Name: "同名", APIKey: "a"}, {Name: "同名", APIKey: "b"}},
	}); err == nil {
		t.Fatal("duplicate connection name accepted")
	}
	if err := applyAgentCLIConnectionSets(&user, map[string][]AgentCLIConnectionUpdate{
		"nope": {{APIKey: "a"}},
	}); err == nil {
		t.Fatal("unknown CLI accepted")
	}
}

func TestApplyAgentCLICredentialUpdatesEditsOnlyDefault(t *testing.T) {
	user := domain.User{AgentCLIConnections: map[string][]domain.AgentCLIConnection{
		"pi": {
			{ID: "pi-1", Name: "个人", APIKey: "sk-personal", BaseURL: "https://a.example"},
			{ID: "pi-2", Name: "团队", APIKey: "sk-team", BaseURL: "https://b.example", Default: true},
		},
	}}
	url := "https://c.example"
	err := applyAgentCLICredentialUpdates(&user, map[string]AgentCLICredentialUpdate{
		"pi": {BaseURL: &url},
	})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	list := user.AgentCLIConnections["pi"]
	if len(list) != 2 {
		t.Fatalf("update dropped a connection: %+v", list)
	}
	if list[0].BaseURL != "https://a.example" || list[0].APIKey != "sk-personal" {
		t.Fatalf("non-default connection changed: %+v", list[0])
	}
	if list[1].BaseURL != "https://c.example" || list[1].APIKey != "sk-team" {
		t.Fatalf("default connection not updated: %+v", list[1])
	}
	if user.AgentCLICredentials["pi"].BaseURL != "https://c.example" {
		t.Fatalf("legacy view not refreshed")
	}
}

func TestDroppedConnectionsListsOnlyWhatTheSaveDeletes(t *testing.T) {
	before := map[string][]domain.AgentCLIConnection{
		"dsh":   {{ID: "dsh-1", Name: "官方"}, {ID: "dsh-2", Name: "备份 Key"}, {Name: ""}},
		"kimi":  {{ID: "kimi-1", Name: "唯一"}},
		"empty": {{ID: "gone-1"}},
	}
	after := map[string][]domain.AgentCLIConnection{
		"dsh":  {{ID: "dsh-1", Name: "官方"}},
		"kimi": {{ID: "kimi-1", Name: "唯一"}},
	}
	dropped := droppedConnections(before, after)
	if len(dropped) != 2 {
		t.Fatalf("got %d dropped connections, want 2: %+v", len(dropped), dropped)
	}
	byKind := make(map[string]droppedConnection, len(dropped))
	for _, item := range dropped {
		byKind[item.kind] = item
	}
	if item := byKind["dsh"]; item.id != "dsh-2" || item.name != "备份 Key" {
		t.Fatalf("wrong dsh delete: %+v", item)
	}
	if item := byKind["empty"]; item.id != "gone-1" || item.name != "gone-1" {
		t.Fatalf("an unnamed connection should fall back to its id: %+v", item)
	}
}

func TestDeleteConnectionMovesTheMachineBackToTheDefault(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "conn-in-use-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("conn-in-use-owner")
	url := "https://api.example.com"
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"agy": {
			{ID: "agy-1", Name: "官方", APIKey: "sk-a", BaseURL: &url, Default: true},
			{ID: "agy-2", Name: "备份 Key", APIKey: "sk-b", BaseURL: &url},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRunner(domain.Runner{
		ID: "runner-mac", Name: "mac-mini", Status: "online", OwnerUserID: user.ID,
		Runtimes: []domain.RunnerRuntime{{Provider: "agy", AuthMode: "personal", ConnectionID: "备份 Key"}},
	}); err != nil {
		t.Fatal(err)
	}
	// Saving makes the name the identity, so the list is named, not numbered.
	current := []string{"官方", "备份 Key"}
	drop := func(id string) (domain.User, error) {
		t.Helper()
		entries := make([]AgentCLIConnectionUpdate, 0, len(current))
		kept := current[:0:0]
		for _, connID := range current {
			if connID == id {
				continue
			}
			kept = append(kept, connID)
			entries = append(entries, AgentCLIConnectionUpdate{ID: connID, Name: connID})
		}
		if len(entries) > 0 {
			entries[0].Default = true
		}
		saved, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{"agy": entries}})
		if err == nil {
			current = kept
		}
		return saved, err
	}

	// The machine points at 备份 Key: deleting it moves the machine onto the
	// default instead of leaving a name that no longer exists.
	saved, err := drop("备份 Key")
	if err != nil {
		t.Fatalf("delete refused although the machine can fall back: %v", err)
	}
	if len(saved.ConnectionWarnings) != 1 ||
		!strings.Contains(saved.ConnectionWarnings[0], "1 台执行机器") ||
		!strings.Contains(saved.ConnectionWarnings[0], "备份 Key") {
		t.Fatalf("wrong warning about the machine: %+v", saved.ConnectionWarnings)
	}
	runner, ok := store.Runner("runner-mac")
	if !ok || runner.RuntimeConnectionID("agy") != "" {
		t.Fatalf("the machine did not fall back to the default: %+v", runner.Runtimes)
	}
	// An unused connection is deletable too.
	if _, err := drop("官方"); err != nil {
		t.Fatalf("unused connection delete refused: %v", err)
	}
	// Back on account login the machine no longer reads the key, so nothing is
	// reported for it.
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"agy": {
			{ID: "官方", Name: "官方", APIKey: "sk-a", BaseURL: &url, Default: true},
			{ID: "备份 Key", Name: "备份 Key", APIKey: "sk-b", BaseURL: &url},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	current = []string{"官方", "备份 Key"}
	if err := store.SetRunnerRuntimeAuthMode("runner-mac", "agy", "local", time.Now()); err != nil {
		t.Fatal(err)
	}
	if saved, err := drop("备份 Key"); err != nil || len(saved.ConnectionWarnings) != 0 {
		t.Fatalf("a machine on account login still counts as a holder: %v %+v", err, saved.ConnectionWarnings)
	}
}

// A rename edits the name only, so a machine that saved the old name keeps it
// and still runs on the same connection.
func TestRenameKeepsTheMachineOnTheStoredName(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "conn-rename-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("conn-rename-owner")
	url := "https://api.example.com"
	save := func(entry AgentCLIConnectionUpdate) (domain.User, error) {
		t.Helper()
		return store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
			"dsh": {entry},
		}})
	}
	saved, err := save(AgentCLIConnectionUpdate{Name: "备份 Key", APIKey: "sk-a", BaseURL: &url, Default: true})
	if err != nil {
		t.Fatal(err)
	}
	identity := saved.AgentCLIConnections["dsh"][0].ID
	if identity == "" || identity == "备份 Key" {
		t.Fatalf("a new connection did not get an identity of its own: %q", identity)
	}
	if err := store.PutRunner(domain.Runner{
		ID: "runner-rename", Name: "rename-box", Status: "online", OwnerUserID: user.ID,
		Runtimes: []domain.RunnerRuntime{{Provider: "dsh", AuthMode: "personal", ConnectionID: "备份 Key"}},
	}); err != nil {
		t.Fatal(err)
	}
	// The editor submits the stored identity plus the new name.
	if _, err := save(AgentCLIConnectionUpdate{ID: identity, Name: "公司网关", Default: true}); err != nil {
		t.Fatalf("rename refused: %v", err)
	}
	runner, ok := store.Runner("runner-rename")
	if !ok || runner.RuntimeConnectionID("dsh") != "备份 Key" {
		t.Fatalf("a rename rewrote the machine: %+v", runner.Runtimes)
	}
	user, _ = store.User(user.ID)
	list := user.AgentCLIConnections["dsh"]
	if len(list) != 1 || list[0].ID != identity || list[0].Name != "公司网关" || list[0].APIKey != "sk-a" {
		t.Fatalf("rename lost the identity, the name or the key: %+v", list)
	}
	if resolved, ok := user.WithConnection("dsh", "备份 Key"); !ok || resolved.AgentCLICredentials["dsh"].APIKey != "sk-a" {
		t.Fatalf("the machine's saved name no longer resolves: %+v", resolved.AgentCLICredentials["dsh"])
	}
}

// connectionDrop submits the list minus one name, the way the editor deletes a
// connection: the whole list, that entry left out.
func connectionDrop(t *testing.T, store *Store, userID int64, kind string, current []string, drop string) ([]string, domain.User, error) {
	t.Helper()
	identities := storedConnectionIDs(t, store, userID, kind)
	entries := make([]AgentCLIConnectionUpdate, 0, len(current))
	kept := make([]string, 0, len(current))
	for _, name := range current {
		if name == drop {
			continue
		}
		kept = append(kept, name)
		entries = append(entries, AgentCLIConnectionUpdate{ID: identities[name], Name: name})
	}
	if len(entries) > 0 {
		entries[0].Default = true
	}
	saved, err := store.UpdateUserCredentials(userID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{kind: entries}})
	if err != nil {
		return current, saved, err
	}
	return kept, saved, nil
}

func TestDeleteConnectionMovesAScheduledJobBackToTheDefault(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "conn-job-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("conn-job-owner")
	url := "https://api.example.com"
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"opencode": {
			{ID: "官方", Name: "官方", APIKey: "sk-a", BaseURL: &url, Default: true},
			{ID: "备份 Key", Name: "备份 Key", APIKey: "sk-b", BaseURL: &url},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	// The job names 备份 Key explicitly, the way the schedule editor saves it.
	if err := store.PutAssistantTask(user.ID, domain.AssistantTask{
		ID: "nightly", Name: "夜间巡检", Model: "opencode:mock-model-b", Connection: "备份 Key", IntervalSec: 3600,
	}); err != nil {
		t.Fatal(err)
	}
	current := []string{"官方", "备份 Key"}

	// The connection the job does not name stays deletable without a report.
	current, _, err = connectionDrop(t, store, user.ID, "opencode", current, "官方")
	if err != nil {
		t.Fatalf("unused connection delete refused: %v", err)
	}
	// 备份 Key is the one the job runs on: the delete goes through, the job drops
	// the name and runs on the default, and the save says so.
	_, saved, err := connectionDrop(t, store, user.ID, "opencode", current, "备份 Key")
	if err != nil {
		t.Fatalf("delete of a connection a job runs on was refused: %v", err)
	}
	if len(saved.ConnectionWarnings) != 1 ||
		!strings.Contains(saved.ConnectionWarnings[0], "1 个定时任务") ||
		!strings.Contains(saved.ConnectionWarnings[0], "备份 Key") {
		t.Fatalf("wrong warning about the job: %+v", saved.ConnectionWarnings)
	}
	task, ok := store.AssistantTask(user.ID, "nightly")
	if !ok || task.Connection != "" {
		t.Fatalf("the job kept a deleted name: %+v", task)
	}
}

func TestDeleteConnectionClearsTheConversationsOnIt(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "conn-chat-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("conn-chat-owner")
	url := "https://api.example.com"
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"opencode": {
			{ID: "官方", Name: "官方", APIKey: "sk-a", BaseURL: &url, Default: true},
			{ID: "备份 Key", Name: "备份 Key", APIKey: "sk-b", BaseURL: &url},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	// Two conversations on 备份 Key, one on the default: only the explicit ones
	// go stale, because an empty connection follows whatever the default is.
	for _, id := range []string{"chat-a", "chat-b"} {
		if err := store.PutAssistantSession(user.ID, domain.AssistantSession{
			ID: id, Executor: "opencode", Model: "mock-model-b", Connection: "备份 Key",
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.PutAssistantSession(user.ID, domain.AssistantSession{
		ID: "chat-default", Executor: "opencode", Model: "mock-model",
	}); err != nil {
		t.Fatal(err)
	}

	// A conversation cannot make a connection permanent, so the delete goes
	// through and the conversations on it drop the name.
	current, saved, err := connectionDrop(t, store, user.ID, "opencode", []string{"官方", "备份 Key"}, "备份 Key")
	if err != nil {
		t.Fatalf("delete refused although only conversations named it: %v", err)
	}
	if len(current) != 1 || current[0] != "官方" {
		t.Fatalf("delete kept the wrong list: %v", current)
	}
	if len(saved.ConnectionWarnings) != 1 ||
		!strings.Contains(saved.ConnectionWarnings[0], "2 个对话") ||
		!strings.Contains(saved.ConnectionWarnings[0], "备份 Key") {
		t.Fatalf("wrong warning about the conversations: %+v", saved.ConnectionWarnings)
	}
	// The conversations keep their model and their messages, and follow the
	// default connection from now on.
	session, ok := store.AssistantSession(user.ID, "chat-a")
	if !ok || session.Connection != "" || session.Model != "mock-model-b" {
		t.Fatalf("the conversation kept the deleted name: %+v", session)
	}
	// A conversation already on the default is not touched.
	onDefault, ok := store.AssistantSession(user.ID, "chat-default")
	if !ok || onDefault.Connection != "" {
		t.Fatalf("a conversation on the default was rewritten: %+v", onDefault)
	}
	// Warnings answer that one save instead of being stored with the user.
	reloaded, _ := store.User(user.ID)
	if len(reloaded.ConnectionWarnings) != 0 {
		t.Fatalf("the warning was persisted: %+v", reloaded.ConnectionWarnings)
	}
}

// A role keeps the connection name on a project asset, so the delete does not
// rewrite it: for every other member that name may resolve to their own
// connection. The author still has to hear that their own role now points at
// nothing, which is what the save reports.
func TestDeleteConnectionNamesTheRolesThatStillUseIt(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "conn-role-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("conn-role-owner")
	url := "https://api.example.com"
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"opencode": {
			{ID: "官方", Name: "官方", APIKey: "sk-a", BaseURL: &url, Default: true},
			{ID: "备份 Key", Name: "备份 Key", APIKey: "sk-b", BaseURL: &url},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	// One project this user can write, one they only read.
	if err := store.PutProject(domain.Project{ID: "p-mine", Name: "我的项目", OwnerID: user.ID}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutProject(domain.Project{ID: "p-theirs", Name: "别人的项目", OwnerID: user.ID + 1,
		Members: []domain.ProjectMember{{UserID: user.ID, Role: domain.ProjectRoleViewer}}}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutAgent(domain.AgentDefinition{ID: "role-mine", Name: "需求分析师", ProjectID: "p-mine",
		ExecutorID: "opencode", Model: "mock-model-b", Connection: "备份 Key"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutAgent(domain.AgentDefinition{ID: "role-theirs", Name: "别人的角色", ProjectID: "p-theirs",
		ExecutorID: "opencode", Model: "mock-model-b", Connection: "备份 Key"}); err != nil {
		t.Fatal(err)
	}

	_, saved, err := connectionDrop(t, store, user.ID, "opencode", []string{"官方", "备份 Key"}, "备份 Key")
	if err != nil {
		t.Fatalf("delete refused although only roles named it: %v", err)
	}
	joined := strings.Join(saved.ConnectionWarnings, "；")
	if !strings.Contains(joined, "1 个角色") || !strings.Contains(joined, "需求分析师") {
		t.Fatalf("the role in a writable project was not reported: %+v", saved.ConnectionWarnings)
	}
	if strings.Contains(joined, "别人的角色") {
		t.Fatalf("a read-only project's role was reported: %+v", saved.ConnectionWarnings)
	}
	// The role keeps its name: the next run resolves it against the person
	// running the step, and the preflight reports it there.
	role, ok := store.Agent("role-mine")
	if !ok || role.Connection != "备份 Key" {
		t.Fatalf("the delete rewrote a shared role: %+v", role)
	}
}

// A rename leaves roles alone and reports nothing: the old name still resolves,
// so no role has to be reselected.
func TestRenameLeavesRolesOnTheOldNameQuiet(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "conn-role-rename"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("conn-role-rename")
	url := "https://api.example.com"
	save := func(entry AgentCLIConnectionUpdate) (domain.User, error) {
		return store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
			"opencode": {entry},
		}})
	}
	saved, err := save(AgentCLIConnectionUpdate{Name: "备份 Key", APIKey: "sk-a", BaseURL: &url, Default: true})
	if err != nil {
		t.Fatal(err)
	}
	identity := saved.AgentCLIConnections["opencode"][0].ID
	if err := store.PutProject(domain.Project{ID: "p-rename", Name: "改名项目", OwnerID: user.ID}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutAgent(domain.AgentDefinition{ID: "role-rename", Name: "后端实现", ProjectID: "p-rename",
		ExecutorID: "opencode", Model: "mock-model-b", Connection: "备份 Key"}); err != nil {
		t.Fatal(err)
	}

	saved, err = save(AgentCLIConnectionUpdate{ID: identity, Name: "公司网关", Default: true})
	if err != nil {
		t.Fatalf("rename refused: %v", err)
	}
	if len(saved.ConnectionWarnings) != 0 {
		t.Fatalf("a rename reported work nobody has to do: %+v", saved.ConnectionWarnings)
	}
	// The role keeps the name it saved, and that name still resolves to the same
	// connection, so the next run needs no reselect.
	role, ok := store.Agent("role-rename")
	if !ok || role.Connection != "备份 Key" {
		t.Fatalf("the rename rewrote a shared role: %+v", role)
	}
	reloaded, _ := store.User(user.ID)
	if resolved, ok := reloaded.WithConnection("opencode", "备份 Key"); !ok || resolved.AgentCLICredentials["opencode"].APIKey != "sk-a" {
		t.Fatalf("the role's name no longer resolves after a rename: %+v", resolved.AgentCLICredentials["opencode"])
	}
}

// The older whole-credential delete removes the connection the row shows, so the
// conversations naming it have to be cleared in that save too.
func TestDeletingTheWholeCredentialClearsTheConversations(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(domain.User{LoginName: "conn-clear-owner"}); err != nil {
		t.Fatal(err)
	}
	user, _ := store.UserByLoginName("conn-clear-owner")
	url := "https://api.example.com"
	if _, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLIConnections: map[string][]AgentCLIConnectionUpdate{
		"opencode": {
			{ID: "官方", Name: "官方", APIKey: "sk-a", BaseURL: &url, Default: true},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutAssistantSession(user.ID, domain.AssistantSession{
		ID: "chat-all", Executor: "opencode", Model: "mock-model", Connection: "官方",
	}); err != nil {
		t.Fatal(err)
	}
	// The row's own delete sends the clear shape the credential editor uses.
	saved, err := store.UpdateUserCredentials(user.ID, UserCredentialUpdate{AgentCLICredentials: map[string]AgentCLICredentialUpdate{
		"opencode": {APIKeyClear: true, BaseURL: ptrOf(""), Protocol: ptrOf(""), Models: &[]domain.CLIModel{}},
	}})
	if err != nil {
		t.Fatalf("clearing the credential failed: %v", err)
	}
	if len(saved.AgentCLIConnections["opencode"]) != 0 {
		t.Fatalf("the credential survived the clear: %+v", saved.AgentCLIConnections["opencode"])
	}
	if len(saved.ConnectionWarnings) == 0 || !strings.Contains(strings.Join(saved.ConnectionWarnings, "；"), "官方") {
		t.Fatalf("the clear did not report the conversation it moved: %+v", saved.ConnectionWarnings)
	}
	session, ok := store.AssistantSession(user.ID, "chat-all")
	if !ok || session.Connection != "" {
		t.Fatalf("the conversation kept a cleared name: %+v", session)
	}
}

func ptrOf(value string) *string { return &value }

// storedConnectionIDs maps the names a test knows to the identities the store
// keeps, which is what an editor submits back.
func storedConnectionIDs(t *testing.T, store *Store, userID int64, kind string) map[string]string {
	t.Helper()
	user, ok := store.User(userID)
	if !ok {
		t.Fatalf("user %d not found", userID)
	}
	out := make(map[string]string, len(user.AgentCLIConnections[kind]))
	for _, conn := range user.AgentCLIConnections[kind] {
		out[conn.Name] = conn.ID
	}
	return out
}
