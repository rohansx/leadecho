package database

import "context"

// SetMentionVerdict stores the lead verdict (JSON) as platform_metadata.verdict,
// which re-scoring does not overwrite. Hand-written.
func (q *Queries) SetMentionVerdict(ctx context.Context, workspaceID, mentionID string, verdict []byte) error {
	_, err := q.db.Exec(ctx, `
UPDATE mentions
SET platform_metadata = COALESCE(platform_metadata, '{}'::jsonb) || jsonb_build_object('verdict', $3::jsonb)
WHERE id = $1 AND workspace_id = $2`, mentionID, workspaceID, verdict)
	return err
}

// ClearMentionVerdict removes platform_metadata.verdict. Hand-written.
func (q *Queries) ClearMentionVerdict(ctx context.Context, workspaceID, mentionID string) error {
	_, err := q.db.Exec(ctx, `UPDATE mentions SET platform_metadata = platform_metadata - 'verdict' WHERE id = $1 AND workspace_id = $2`, mentionID, workspaceID)
	return err
}
