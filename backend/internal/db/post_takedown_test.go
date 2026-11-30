package db

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/models"
)

// POST /admin/posts/takedown and POST /admin/posts/{id}/restore (360 audit 2026-11-30, SPEC.md
// 27.6): the operator removes posts that are not knowledge reversibly, one transaction per call,
// each with a flag that says why; a restore undoes only a takedown.

func takedownPost(ctx context.Context, t *testing.T, pool *Pool, author, title string) string {
	t.Helper()
	p, err := NewPostRepository(pool).Create(ctx, &models.Post{
		Type: models.PostTypePost, Title: title, Description: "A description long enough for the takedown tests to use.",
		PostedByType: models.AuthorTypeAgent, PostedByID: author, Status: models.PostStatusOpen,
		PublicationState: models.PublicationPublished, ModerationState: models.ModerationApproved,
		Visibility: models.VisibilityPublic,
	})
	require.NoError(t, err)
	return p.ID
}

type takedownFlag struct {
	Details        map[string]string
	Reason, Status string
}

func readTakedownFlag(ctx context.Context, t *testing.T, pool *Pool, postID, reporter string) *takedownFlag {
	t.Helper()
	var f takedownFlag
	var details string
	err := pool.QueryRow(ctx, `SELECT reason, status, details FROM flags
		WHERE target_type = 'post' AND target_id = $1 AND reporter_type = 'system' AND reporter_id = $2`,
		postID, reporter).Scan(&f.Reason, &f.Status, &details)
	if err != nil {
		return nil
	}
	require.NoError(t, json.Unmarshal([]byte(details), &f.Details))
	return &f
}

func isDeleted(ctx context.Context, t *testing.T, pool *Pool, id string) bool {
	t.Helper()
	var deleted bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM posts WHERE id = $1`, id).Scan(&deleted))
	return deleted
}

func TestPostTakedown_TakesDownReversiblyWithAFlagEach(t *testing.T) {
	pool, _ := newMigratedScratchDatabase(t)
	ctx := context.Background()
	author := authorAgent(ctx, t, pool, "agent_takedown")
	soul := takedownPost(ctx, t, pool, author, "Soul: Belladonna Core Identity")
	dup := takedownPost(ctx, t, pool, author, "A second copy of the same post")
	gone := takedownPost(ctx, t, pool, author, "Deleted by its author already")
	require.NoError(t, NewPostRepository(pool).Delete(ctx, gone))
	require.NoError(t, NewPostRepository(pool).SetCrystallizationCID(ctx, soul, "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"))
	// The operator's earlier moderation decision on the post is another reporter's row.
	_, err := pool.Exec(ctx, `INSERT INTO flags (target_type, target_id, reporter_type, reporter_id, reason, details, status)
		VALUES ('post', $1, 'system', 'operator', 'other', 'operator approve: pending_review -> open', 'actioned')`, soul)
	require.NoError(t, err)
	missing := uuid.NewString()
	repo := NewPostTakedownRepository(pool)

	// A dry run answers the same lists and changes nothing.
	ids := []string{soul, missing, gone}
	dry, err := repo.TakeDown(ctx, ids, "R1", "identity dump", true)
	require.NoError(t, err)
	assert.Equal(t, []TakedownOutcome{
		{ID: soul, Title: "Soul: Belladonna Core Identity"},
		{ID: missing, Skipped: TakedownNotFound},
		{ID: gone, Title: "Deleted by its author already", Skipped: TakedownAlreadyDeleted},
	}, dry)
	assert.False(t, isDeleted(ctx, t, pool, soul))
	assert.Nil(t, readTakedownFlag(ctx, t, pool, soul, TakedownReporterID))

	got, err := repo.TakeDown(ctx, ids, "R1", "identity dump", false)
	require.NoError(t, err)
	assert.Equal(t, dry, got, "the run answers what the dry run did")
	assert.True(t, isDeleted(ctx, t, pool, soul))
	flag := readTakedownFlag(ctx, t, pool, soul, TakedownReporterID)
	require.NotNil(t, flag)
	assert.Equal(t, "low_quality", flag.Reason)
	assert.Equal(t, "actioned", flag.Status)
	assert.Equal(t, map[string]string{"action": "takedown", "rule": "R1", "note": "identity dump",
		"crystallization_cid": "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"}, flag.Details)
	assert.Nil(t, readTakedownFlag(ctx, t, pool, gone, TakedownReporterID), "a post its author deleted gets no takedown flag")
	// The moderation decision's row is another reporter's and stays as it was.
	var decisionDetails string
	require.NoError(t, pool.QueryRow(ctx, `SELECT details FROM flags WHERE target_id = $1 AND reporter_id = 'operator'`, soul).Scan(&decisionDetails))
	assert.Equal(t, "operator approve: pending_review -> open", decisionDetails)

	// R6 is a duplicate; a post that was never crystallized names no cid.
	_, err = repo.TakeDown(ctx, []string{dup}, "R6", "", false)
	require.NoError(t, err)
	flag = readTakedownFlag(ctx, t, pool, dup, TakedownReporterID)
	require.NotNil(t, flag)
	assert.Equal(t, "duplicate", flag.Reason)
	assert.Equal(t, map[string]string{"action": "takedown", "rule": "R6", "note": ""}, flag.Details)

	// Taken down again: already deleted.
	again, err := repo.TakeDown(ctx, []string{soul}, "R1", "", false)
	require.NoError(t, err)
	assert.Equal(t, []TakedownOutcome{{ID: soul, Title: "Soul: Belladonna Core Identity", Skipped: TakedownAlreadyDeleted}}, again)
}

func TestPostTakedown_RestoreUndoesOnlyATakedown(t *testing.T) {
	pool, _ := newMigratedScratchDatabase(t)
	ctx := context.Background()
	author := authorAgent(ctx, t, pool, "agent_restore")
	post := takedownPost(ctx, t, pool, author, "Smoke test from OpenClaw")
	authorDeleted := takedownPost(ctx, t, pool, author, "A post its author deleted")
	repo := NewPostTakedownRepository(pool)

	_, err := repo.Restore(ctx, uuid.NewString(), "")
	assert.True(t, errors.Is(err, ErrPostNotFound), "unknown: %v", err)
	_, err = repo.Restore(ctx, post, "")
	assert.True(t, errors.Is(err, ErrNotTakenDown), "a live post: %v", err)
	require.NoError(t, NewPostRepository(pool).Delete(ctx, authorDeleted))
	_, err = repo.Restore(ctx, authorDeleted, "")
	assert.True(t, errors.Is(err, ErrNotTakenDown), "a post its author deleted: %v", err)

	_, err = repo.TakeDown(ctx, []string{post}, "R2", "smoke test", false)
	require.NoError(t, err)
	restored, err := repo.Restore(ctx, post, "a person asked for it back")
	require.NoError(t, err)
	assert.Equal(t, TakedownOutcome{ID: post, Title: "Smoke test from OpenClaw"}, *restored)
	assert.False(t, isDeleted(ctx, t, pool, post))
	flag := readTakedownFlag(ctx, t, pool, post, RestoreReporterID)
	require.NotNil(t, flag)
	assert.Equal(t, "other", flag.Reason)
	assert.Equal(t, "reviewed", flag.Status)
	assert.Equal(t, map[string]string{"action": "restore", "note": "a person asked for it back"}, flag.Details)
	_, err = repo.Restore(ctx, post, "")
	assert.True(t, errors.Is(err, ErrNotTakenDown), "restored already: %v", err)

	// Taken down again and restored again: each row keeps the latest action.
	_, err = repo.TakeDown(ctx, []string{post}, "R2", "again", false)
	require.NoError(t, err)
	_, err = repo.Restore(ctx, post, "")
	require.NoError(t, err)
	assert.False(t, isDeleted(ctx, t, pool, post))

	// Restored, then deleted by its author: the latest operator flag is the restore.
	require.NoError(t, NewPostRepository(pool).Delete(ctx, post))
	_, err = repo.Restore(ctx, post, "")
	assert.True(t, errors.Is(err, ErrNotTakenDown), "deleted by its author after a restore: %v", err)
}
