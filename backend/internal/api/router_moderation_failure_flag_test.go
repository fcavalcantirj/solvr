package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// A public post whose moderation fails on every attempt stays pending_review, and the failure
// is recorded as a moderation_failed flag, the operator's moderation log. Without the flag a
// dead Groq key goes unnoticed (360 check 2026-12-11: the production key was revoked and nine
// posts waited weeks in pending_review with no flag).
func TestPostModeration_FailureLeavesAFlag(t *testing.T) {
	mod := useRecordingModerator(t)
	mod.FailWith(errors.New("groq: 401 Invalid API Key"))
	ts, _, pool := newStatusContractServer(t)
	_, key := gateAgent(t, ts, pool)

	created := gateCall(t, ts, key, "/v1/posts", postBody("post", "Moderation failure leaves a flag "+uuid.NewString()[:8]))
	require.Equal(t, http.StatusCreated, created.status, created.body)
	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), `DELETE FROM flags WHERE target_type = 'post' AND target_id = $1::uuid`, created.id)
		require.NoError(t, err)
	})

	// The post handler tries three times, 2 s and 4 s apart, before it gives up.
	waitForValueWithin(t, 20*time.Second, pool, "1", `SELECT count(*)::text FROM flags
		WHERE target_type = 'post' AND target_id = $1::uuid AND reason = 'moderation_failed'
		  AND reporter_type = 'system' AND status = 'pending'`, created.id)
	waitForValue(t, pool, "pending_review", `SELECT status FROM posts WHERE id = $1::uuid`, created.id)
	require.Equal(t, 3, mod.GetCalls(), "every attempt reached the moderator")
}
