package httpapi

import (
	"context"
	"errors"
	"fmt"

	"agentflow/internal/runtime"
)

// A single turn can cross several CLI processes. The journal owns their shared
// identity and the distinction between "never started" and "outcome unknown".
type assistantCLIJournal struct {
	root   string
	native *assistantNativeSession
	state  assistantEngineState
	resume bool
}

func newAssistantCLIJournal(root string, native *assistantNativeSession, before assistantNativeCheckpoint, req assistantRequest, saved assistantConversation, fresh bool) *assistantCLIJournal {
	j := &assistantCLIJournal{root: root, native: native}
	j.state = assistantEngineState{Engine: req.Executor, SessionID: req.SessionID, HistoryRevision: saved.HistoryRevision}
	if native != nil {
		j.resume = native.resume
		j.state.SessionID = before.SessionID
		j.state.WorkspaceRepositoryHash = before.WorkspaceRepositoryHash
		return j
	}
	// The owner-scoped session was already read during admission. Reuse its
	// revision and parent instead of querying shared, project and personal rows again.
	disk := readAssistantEngineState(root)
	switch {
	case disk.Engine != j.state.Engine || disk.HistoryRevision != saved.HistoryRevision:
		j.state.SessionID = newAssistantSessionID()
	case disk.SessionID != "":
		j.state = disk
		j.resume = !disk.Unstarted
	case fresh || saved.ParentSessionID != "" || saved.HistoryRevision > 0:
		j.state.SessionID = newAssistantSessionID()
	default:
		j.resume = len(req.Messages) > 1
	}
	return j
}

func (j *assistantCLIJournal) restart() error {
	if j.native != nil {
		if err := j.native.restart(); err != nil {
			return err
		}
		j.state.SessionID = j.native.checkpoint.SessionID
	} else {
		j.state.SessionID = newAssistantSessionID()
	}
	j.resume = false
	j.state.WorkspaceRepositoryHash = ""
	return nil
}

func (j *assistantCLIJournal) persist(unstarted bool) error {
	if j.native != nil {
		j.native.checkpoint.Unstarted = unstarted
		j.native.checkpoint.WorkspaceRepositoryHash = j.state.WorkspaceRepositoryHash
		return j.native.writeCheckpoint()
	}
	j.state.Unstarted = unstarted
	return writeAssistantEngineState(j.root, j.state)
}

// Persist uncertainty before dispatch. Only an explicit not-started response
// can undo it. A disconnected worker might already have performed the action.
func (j *assistantCLIJournal) prepareDispatch(req *assistantCLIRequest) error {
	if err := j.persist(!j.resume); err != nil {
		return err
	}
	execute := req.Execute
	req.Execute = func(ctx context.Context, workspace string, command runtime.CommandSpec, credentials runtime.RunCredentials, sink runtime.EventSink) (string, error) {
		if err := j.persist(false); err != nil {
			return "", err
		}
		out, err := execute(ctx, workspace, command, credentials, sink)
		if !j.resume && errors.Is(err, runtime.ErrConversationNotStarted) {
			if saveErr := j.persist(true); saveErr != nil {
				return "", fmt.Errorf("%w; 保存启动状态失败：%v", err, saveErr)
			}
		}
		return out, err
	}
	return nil
}
