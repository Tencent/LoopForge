package application

// WorkflowReferences is the read model used by the assistant's preview and
// by the actual delete command. Each caller still checks its own access rights.
type WorkflowReferences struct {
	ActiveRuns int64
	OpenIssues []string
}

type WorkflowReferenceReader interface {
	ActiveWorkflowRunCount(workflowID string) (int64, error)
	OpenWorkflowIssueIDs(workflowID string) ([]string, error)
}

func ReadWorkflowReferences(source WorkflowReferenceReader, id string) (WorkflowReferences, error) {
	count, err := source.ActiveWorkflowRunCount(id)
	if err != nil {
		return WorkflowReferences{}, err
	}
	ids, err := source.OpenWorkflowIssueIDs(id)
	if err != nil {
		return WorkflowReferences{}, err
	}
	return WorkflowReferences{ActiveRuns: count, OpenIssues: ids}, nil
}
