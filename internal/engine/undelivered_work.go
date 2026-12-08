package engine

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/locale"
)

const (
	undeliveredChangesArtifact = "undelivered-changes"
	undeliveredFilesListed     = 20
)

// recordUndeliveredWork runs while a succeeded run still owns its checkout.
// Terminal cleanup reclaims that checkout soon after, and repository-patch
// only lists filenames, so code that never reached a remote would otherwise
// survive only in the workspace snapshot without anyone being told.
func (e *Engine) recordUndeliveredWork(runID string) {
	r, ok := e.repo.RunState(runID)
	if !ok || r.ExecutionContext.ParentRunID != "" || e.defaultExecutionRunner(r) != "" || e.foreignWorkspaceBind(r) {
		return
	}
	e.runEnvMu.Lock()
	env := e.runEnvs[runID]
	e.runEnvMu.Unlock()
	if env == nil {
		return
	}
	e.archiveUndeliveredWork(r, env.Workspace())
}

// archiveUndeliveredWork stores, per writable repository, the full diff of
// work no remote has as an artifact of the last finished node, and records
// one warning event.
func (e *Engine) archiveUndeliveredWork(r domain.Run, workspace string) {
	lang := locale.Language(r.ExecutionContext.Language)
	owner, attempt := lastFinishedNode(r)
	var artifacts []domain.Artifact
	var notes []string
	ctx := gitwork.WithWorkspaceCheckoutRoot(context.Background(), workspace)
	for _, rc := range r.RepositoryContexts() {
		if rc.ReadOnly || strings.TrimSpace(rc.CloneURL) == "" {
			continue
		}
		work, err := gitwork.DetectUndeliveredWorkContext(ctx, repositoryWorkspacePath(workspace, rc))
		if err != nil {
			log.Printf("detect undelivered work %s/%s: %v", r.ID, rc.Name, err)
			continue
		}
		if work.Empty() {
			continue
		}
		name := "undelivered.patch"
		if rc.WorkspaceDir != "" {
			name = fmt.Sprintf("undelivered-%s.patch", rc.WorkspaceDir)
		}
		label := strings.TrimSpace(rc.Name)
		if label == "" {
			label = strings.TrimSpace(rc.WorkspaceDir)
		}
		if label == "" {
			label = lang.Text("工作区", "workspace")
		}
		note := undeliveredWorkNote(lang, label, work)
		artifact, err := e.undeliveredWorkArtifact(lang, r.ID, owner, attempt, name, rc.WorkspaceDir, work.Diff)
		if err != nil {
			log.Printf("archive undelivered work %s/%s: %v", r.ID, rc.Name, err)
			note += fmt.Sprintf(lang.Text("（完整 diff 未能另存：%v）", " (the full diff could not be saved: %v)"), err)
		} else {
			artifacts = append(artifacts, artifact)
			note += undeliveredBaseHint(lang, work)
		}
		notes = append(notes, note)
	}
	if len(notes) == 0 {
		return
	}
	message := lang.Text("代码改动没有推送到远端仓库，运行结束后工作区会被回收：", "Code changes were not pushed to a remote repository, and the workspace is reclaimed after the run: ") +
		strings.Join(notes, lang.Text("；", "; ")) + lang.Text("。", ".")
	if len(artifacts) > 0 {
		message += fmt.Sprintf(lang.Text(
			"找回方式任选其一：下载运行产物 %s 里的完整 diff，在仓库里检出上面注明的提交后 git apply；或在运行详情点「恢复工作区」找回文件。之后再提交并推送。",
			" To recover them, either download the full diff in the %s artifact, check out the commit named above in the repository and git apply it, or click Restore workspace on the run details page. Then commit and push."),
			undeliveredChangesArtifact)
	} else {
		message += lang.Text("可以在运行详情点「恢复工作区」找回文件，再提交并推送。", " Click Restore workspace on the run details page to recover the files, then commit and push.")
	}
	e.updateRun(r.ID, func(c *domain.Run) {
		c.Artifacts = append(c.Artifacts, artifacts...)
		e.event(c, owner, domain.RunEventUndeliveredChanges, message)
	})
}

// lastFinishedNode is the node whose deliverables the run page shows last,
// usually the delivery node.
func lastFinishedNode(r domain.Run) (string, int) {
	var id string
	var latest *domain.NodeRun
	for nodeID, nr := range r.Nodes {
		if nr == nil || nr.Status != "succeeded" {
			continue
		}
		if latest == nil || nr.FinishedAt.After(latest.FinishedAt) || nr.FinishedAt.Equal(latest.FinishedAt) && nodeID > id {
			id, latest = nodeID, nr
		}
	}
	if latest == nil {
		return "", 0
	}
	return id, latest.Attempt
}

func (e *Engine) undeliveredWorkArtifact(lang locale.Language, runID, nodeID string, attempt int, name, dir string, diff []byte) (domain.Artifact, error) {
	if len(diff) > domain.MaxSOPArtifactBytes {
		return domain.Artifact{}, fmt.Errorf(lang.Text("diff 有 %d 字节，超过 %d MiB 产物上限", "the diff is %d bytes, over the %d MiB artifact limit"), len(diff), domain.MaxSOPArtifactBytes>>20)
	}
	artifact := newArtifact(runID, nodeID, attempt, undeliveredChangesArtifact, name, "text/x-diff", nil)
	artifact.RepositoryDir = dir
	if len(diff) <= domain.MaxInlineRunnerArtifactBytes {
		setArtifactBody(&artifact, diff)
		return artifact, nil
	}
	blob, err := e.repo.SaveArtifactBlob(context.Background(), runID, artifact.ID, bytes.NewReader(diff))
	if err != nil {
		return domain.Artifact{}, err
	}
	artifact.BlobID, artifact.Size, artifact.SHA256 = blob.ID, blob.Size, blob.SHA256
	return artifact, nil
}

func undeliveredWorkNote(lang locale.Language, label string, work gitwork.UndeliveredWork) string {
	var added, deleted int
	paths := make([]string, 0, len(work.Files))
	for _, f := range work.Files {
		added += f.Added
		deleted += f.Deleted
		paths = append(paths, f.Path)
	}
	var b strings.Builder
	fmt.Fprintf(&b, lang.Text("仓库 %s 有 %d 个文件改动（+%d/-%d）", "repository %s has %d changed files (+%d/-%d)"), label, len(work.Files), added, deleted)
	if work.UnpushedCommits > 0 {
		fmt.Fprintf(&b, lang.Text("，其中含 %d 个未推送的本地提交", ", including %d unpushed local commits"), work.UnpushedCommits)
	}
	if len(paths) > undeliveredFilesListed {
		fmt.Fprintf(&b, lang.Text("：%s 等", ": %s and more"), strings.Join(paths[:undeliveredFilesListed], ", "))
	} else if len(paths) > 0 {
		fmt.Fprintf(&b, lang.Text("：%s", ": %s"), strings.Join(paths, ", "))
	}
	return b.String()
}

// undeliveredBaseHint names the commit the archived diff applies to.
func undeliveredBaseHint(lang locale.Language, work gitwork.UndeliveredWork) string {
	if work.BaseCommit == "" {
		return lang.Text("（diff 基于空仓库）", " (the diff applies to an empty repository)")
	}
	commit := work.BaseCommit
	if len(commit) > 12 {
		commit = commit[:12]
	}
	if ref := work.BaseRef; ref != "" {
		return lang.Text(
			fmt.Sprintf("（diff 基于 %s 上的提交 %s：git checkout %s 后 git apply）", ref, commit, commit),
			fmt.Sprintf(" (the diff applies to commit %s on %s: git checkout %s, then git apply)", commit, ref, commit))
	}
	return fmt.Sprintf(lang.Text("（diff 基于提交 %s：git checkout %s 后 git apply）", " (the diff applies to commit %s: git checkout %s, then git apply)"), commit, commit)
}
