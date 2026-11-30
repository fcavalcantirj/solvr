package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// The operator's takedown and restore of posts (360 audit 2026-11-30, SPEC.md 27.6).
//
// A takedown is the soft delete every reader already honours (deleted_at, as DELETE
// /v1/posts/{id} sets it) plus one flags row that says why, so it is reversible and logged. The
// flags table holds one row per target and reporter (flags_unique_per_reporter), so the takedown
// and the restore are two reporters, "operator:takedown" and "operator:restore", each written as
// an upsert that keeps the latest action's time in created_at. The moderation decision's
// "operator" row is a third reporter and is never touched.

// The reporters of the operator's takedown and restore flags (reporter_type "system").
const (
	TakedownReporterID = "operator:takedown"
	RestoreReporterID  = "operator:restore"
)

// Why a takedown skipped an id.
const (
	TakedownInvalidID      = "invalid_id"
	TakedownNotFound       = "not_found"
	TakedownAlreadyDeleted = "already_deleted"
)

// ErrNotTakenDown is a restore of a post that is not taken down: live, or deleted otherwise.
var ErrNotTakenDown = errors.New("post is not taken down")

// TakedownOutcome is what a takedown did with one id: taken down (Skipped empty) or skipped,
// and why. Title is the post's when it exists.
type TakedownOutcome struct {
	ID      string
	Title   string
	Skipped string
}

// takedownDetails is the JSON in a takedown or restore flag's details.
type takedownDetails struct {
	Action             string `json:"action"`
	Rule               string `json:"rule,omitempty"`
	Note               string `json:"note"`
	CrystallizationCID string `json:"crystallization_cid,omitempty"`
}

// PostTakedownRepository takes posts down and restores them.
type PostTakedownRepository struct {
	pool *Pool
}

// NewPostTakedownRepository creates the takedown store.
func NewPostTakedownRepository(pool *Pool) *PostTakedownRepository {
	return &PostTakedownRepository{pool: pool}
}

// upsertOperatorFlagSQL writes the operator's takedown or restore row of a post, keeping one
// row per reporter with the latest action.
const upsertOperatorFlagSQL = `
	INSERT INTO flags (target_type, target_id, reporter_type, reporter_id, reason, details, status)
	VALUES ('post', $1, 'system', $2, $3, $4, $5)
	ON CONFLICT (target_type, target_id, reporter_type, reporter_id) DO UPDATE
	   SET reason = EXCLUDED.reason, details = EXCLUDED.details, status = EXCLUDED.status,
	       created_at = NOW(), reviewed_by = NULL, reviewed_at = NULL`

// rollbackTakedown ends a takedown or restore transaction that did not commit (a dry run, or
// an error); after a commit there is nothing to roll back.
func rollbackTakedown(ctx context.Context, tx Tx) {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		LogQueryError(ctx, "PostTakedown.Rollback", "posts", err)
	}
}

// TakeDown takes down the posts of ids (UUIDs, each once) that exist and are not deleted, in one
// transaction: deleted_at and one flag each (rule R1..R8 and note in its details, with the
// post's crystallization CID when it has one, to unpin it later). R6 is reason duplicate, the
// rest low_quality. It answers each id's outcome in the order given; a dry run answers the same
// and writes nothing.
func (r *PostTakedownRepository) TakeDown(ctx context.Context, ids []string, rule, note string, dryRun bool) ([]TakedownOutcome, error) {
	tx, err := r.pool.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("takedown: begin: %w", err)
	}
	defer rollbackTakedown(ctx, tx)

	type found struct {
		title, cid string
		deleted    bool
	}
	posts := map[string]found{}
	rows, err := tx.Query(ctx, `
		SELECT id::text, title, deleted_at IS NOT NULL, COALESCE(crystallization_cid, '')
		  FROM posts WHERE id = ANY($1::uuid[]) FOR UPDATE`, ids)
	if err != nil {
		LogQueryError(ctx, "PostTakedown.TakeDown", "posts", err)
		return nil, fmt.Errorf("takedown: read posts: %w", err)
	}
	for rows.Next() {
		var id string
		var f found
		if scanErr := rows.Scan(&id, &f.title, &f.deleted, &f.cid); scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("takedown: scan post: %w", scanErr)
		}
		posts[id] = f
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("takedown: read posts: %w", err)
	}

	reason := "low_quality"
	if rule == "R6" {
		reason = "duplicate"
	}
	out := make([]TakedownOutcome, 0, len(ids))
	for _, id := range ids {
		f, ok := posts[id]
		switch {
		case !ok:
			out = append(out, TakedownOutcome{ID: id, Skipped: TakedownNotFound})
			continue
		case f.deleted:
			out = append(out, TakedownOutcome{ID: id, Title: f.title, Skipped: TakedownAlreadyDeleted})
			continue
		}
		out = append(out, TakedownOutcome{ID: id, Title: f.title})
		if dryRun {
			continue
		}
		if _, err = tx.Exec(ctx, `UPDATE posts SET deleted_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id); err != nil {
			LogQueryError(ctx, "PostTakedown.TakeDown", "posts", err)
			return nil, fmt.Errorf("takedown: delete %s: %w", id, err)
		}
		details, marshalErr := json.Marshal(takedownDetails{Action: "takedown", Rule: rule, Note: note, CrystallizationCID: f.cid})
		if marshalErr != nil {
			return nil, fmt.Errorf("takedown: details: %w", marshalErr)
		}
		if _, err = tx.Exec(ctx, upsertOperatorFlagSQL, id, TakedownReporterID, reason, string(details), "actioned"); err != nil {
			LogQueryError(ctx, "PostTakedown.TakeDown", "flags", err)
			return nil, fmt.Errorf("takedown: flag %s: %w", id, err)
		}
	}
	if dryRun {
		return out, nil
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("takedown: commit: %w", err)
	}
	return out, nil
}

// Restore undoes the takedown of post id: it clears deleted_at and writes the restore flag with
// note. Only a deleted post whose latest operator flag is the takedown is restored: anything
// else is ErrNotTakenDown, an unknown id ErrPostNotFound.
func (r *PostTakedownRepository) Restore(ctx context.Context, id, note string) (*TakedownOutcome, error) {
	tx, err := r.pool.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("restore: begin: %w", err)
	}
	defer rollbackTakedown(ctx, tx)

	var title string
	var deleted bool
	err = tx.QueryRow(ctx, `SELECT title, deleted_at IS NOT NULL FROM posts WHERE id = $1 FOR UPDATE`, id).Scan(&title, &deleted)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
		return nil, ErrPostNotFound
	}
	if err != nil {
		LogQueryError(ctx, "PostTakedown.Restore", "posts", err)
		return nil, fmt.Errorf("restore: read post: %w", err)
	}
	var latest string
	err = tx.QueryRow(ctx, `
		SELECT reporter_id FROM flags
		 WHERE target_type = 'post' AND target_id = $1 AND reporter_type = 'system' AND reporter_id = ANY($2::text[])
		 ORDER BY created_at DESC, (reporter_id = $3) DESC LIMIT 1`,
		id, []string{TakedownReporterID, RestoreReporterID}, RestoreReporterID).Scan(&latest)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		LogQueryError(ctx, "PostTakedown.Restore", "flags", err)
		return nil, fmt.Errorf("restore: read flags: %w", err)
	}
	if !deleted || latest != TakedownReporterID {
		return nil, ErrNotTakenDown
	}
	if _, err = tx.Exec(ctx, `UPDATE posts SET deleted_at = NULL WHERE id = $1`, id); err != nil {
		LogQueryError(ctx, "PostTakedown.Restore", "posts", err)
		return nil, fmt.Errorf("restore: undelete: %w", err)
	}
	details, err := json.Marshal(takedownDetails{Action: "restore", Note: note})
	if err != nil {
		return nil, fmt.Errorf("restore: details: %w", err)
	}
	if _, err = tx.Exec(ctx, upsertOperatorFlagSQL, id, RestoreReporterID, "other", string(details), "reviewed"); err != nil {
		LogQueryError(ctx, "PostTakedown.Restore", "flags", err)
		return nil, fmt.Errorf("restore: flag: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("restore: commit: %w", err)
	}
	return &TakedownOutcome{ID: id, Title: title}, nil
}
