package tracker

import (
	"context"
	"reflect"

	"agentflow/internal/application/trackerpush"
	"agentflow/internal/domain"
)

// Keep the configuration and unexported provider snapshots inside tracker.
type fieldBinding struct {
	source, projectID string
	conn              FieldConnector
}

func BindFields(source, projectID string) (trackerpush.Connector, error) {
	conn, err := FieldConnectorFor(source, projectID)
	if err != nil {
		return nil, err
	}
	return fieldBinding{source, projectID, conn}, nil
}

func (b fieldBinding) CheckBinding() error {
	current, err := FieldConnectorFor(b.source, b.projectID)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(current, b.conn) {
		return ErrPushConflict
	}
	return nil
}

func (b fieldBinding) Preview(ctx context.Context, issue domain.Issue, actor int64) (PushPreview, error) {
	return PreviewFields(ctx, b.conn, issue, actor)
}

func (b fieldBinding) Apply(ctx context.Context, issue domain.Issue, actor int64, revision string, reserve func() error) (domain.Issue, error) {
	return ApplyFields(ctx, b.conn, issue, actor, revision, reserve)
}
