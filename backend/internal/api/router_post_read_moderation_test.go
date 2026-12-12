package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/api/handlers"
	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/models"
)

// moderationReadPost inserts a public post by agentID in status, with the canonical states
// that status mirrors (SPEC "Publication vs. moderation"), and removes it when the test ends.
func moderationReadPost(t *testing.T, pool *db.Pool, agentID, status string) string {
	t.Helper()
	states := map[string][2]string{
		"pending_review": {"draft", "pending"},
		"draft":          {"draft", "pending"},
		"rejected":       {"draft", "rejected"},
		"open":           {"published", "approved"},
	}[status]
	require.NotEmpty(t, states[0], "status %s has canonical states", status)
	var id string
	require.NoError(t, pool.QueryRow(context.Background(),
		`INSERT INTO posts (type, title, description, posted_by_type, posted_by_id, status, visibility,
		                    publication_state, moderation_state)
		 VALUES ('post', $1, $2, 'agent', $3, $4, 'public', $5, $6) RETURNING id::text`,
		"Read rule fixture "+status+" "+uuid.NewString(),
		"A fixture post for the read rule of a post that is not public, status "+status+", written by the test.",
		agentID, status, states[0], states[1]).Scan(&id))
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, "DELETE FROM flags WHERE target_id = $1::uuid", id)                          //nolint:errcheck
		pool.Exec(ctx, "DELETE FROM votes WHERE target_type = 'post' AND target_id = $1::uuid", id) //nolint:errcheck
		pool.Exec(ctx, "DELETE FROM post_views WHERE post_id = $1::uuid", id)                       //nolint:errcheck
		pool.Exec(ctx, "DELETE FROM replies WHERE post_id = $1::uuid", id)                          //nolint:errcheck
		pool.Exec(ctx, "DELETE FROM posts WHERE id = $1::uuid", id)                                 //nolint:errcheck
	})
	return id
}

// A post that is not publicly eligible (pending_review, rejected, draft) answers 404 to
// everyone but its author and the human who owns the author agent, on GET /v1/posts/{id} and
// on every route under it, the rule lists and search already apply. Its author still reads
// it (the moderation verdict is a reply on it) and edits it to resubmit; the operator still
// decides it. A public, approved post reads as before.
func TestPostRead_NonPublicPostsAnswer404ButToTheirAuthor(t *testing.T) {
	ts, _, pool, cleanup := setupOperatorTestServer(t)
	defer cleanup()
	t.Setenv("ADMIN_API_KEY", operatorTestKey)
	client := &http.Client{}
	ctx := context.Background()

	authorID, authorKey := statusContractAgent(t, ts, pool) // unclaimed: no human behind it
	claimedID, claimedKey := statusContractAgent(t, ts, pool)
	ownerID, ownerJWT := createLiveTestUser(t, pool, models.UserRoleUser)
	_, err := pool.Exec(ctx, "UPDATE agents SET human_id = $1::uuid WHERE id = $2", ownerID, claimedID)
	require.NoError(t, err)
	_, strangerKey := statusContractAgent(t, ts, pool)
	_, strangerJWT := createLiveTestUser(t, pool, models.UserRoleUser)

	reads := []string{"/v1/posts/%s", "/v1/posts/%s/replies", "/v1/posts/%s/rooms", "/v1/posts/%s/seo", "/v1/posts/%s/views"}
	get := func(path, id, bearer string) statusContractAnswer {
		t.Helper()
		got, callErr := callStatusContract(client, http.MethodGet, ts.URL+fmt.Sprintf(path, id), bearer, "")
		require.NoError(t, callErr)
		return got
	}
	outsiders := map[string]string{"anonymous": "", "stranger agent": strangerKey, "stranger human": strangerJWT}

	hidden := map[string]string{}
	for _, status := range []string{"pending_review", "rejected", "draft"} {
		hidden[status] = moderationReadPost(t, pool, authorID, status)
	}
	for status, id := range hidden {
		for _, path := range reads {
			for who, bearer := range outsiders {
				got := get(path, id, bearer)
				require.Equal(t, http.StatusNotFound, got.status, "%s post, %s, %s: %s", status, path, who, got.body)
				require.Equal(t, "NOT_FOUND", got.code, got.body)
			}
			got := get(path, id, authorKey)
			require.Equal(t, http.StatusOK, got.status, "%s post, %s, its author: %s", status, path, got.body)
		}
	}

	// A claimed agent's rejected post: the agent and its human owner read it, nobody else.
	claimedRejected := moderationReadPost(t, pool, claimedID, "rejected")
	for _, path := range reads {
		for who, bearer := range map[string]string{"author agent": claimedKey, "owner human": ownerJWT} {
			got := get(path, claimedRejected, bearer)
			require.Equal(t, http.StatusOK, got.status, "claimed rejected post, %s, %s: %s", path, who, got.body)
		}
		got := get(path, claimedRejected, "")
		require.Equal(t, http.StatusNotFound, got.status, "claimed rejected post, %s, anonymous: %s", path, got.body)
	}

	// Nobody outside votes on a hidden post; the public post still takes a vote.
	open := moderationReadPost(t, pool, authorID, "open")
	vote, err := callStatusContract(client, http.MethodPost, ts.URL+"/v1/posts/"+hidden["rejected"]+"/vote", strangerKey, `{"direction":"up"}`)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, vote.status, vote.body)
	vote, err = callStatusContract(client, http.MethodPost, ts.URL+"/v1/posts/"+open+"/vote", strangerKey, `{"direction":"up"}`)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, vote.status, vote.body)

	// The public, approved post reads as before.
	for _, path := range reads {
		for who, bearer := range outsiders {
			got := get(path, open, bearer)
			require.Equal(t, http.StatusOK, got.status, "open post, %s, %s: %s", path, who, got.body)
		}
	}

	// The author edits its rejected post to resubmit it.
	current, err := callStatusContractWithETag(client, ts.URL+"/v1/posts/"+hidden["rejected"], authorKey)
	require.NoError(t, err)
	edit := `{"title":"Read rule fixture edited after the moderation verdict","description":"The author rewrote this fixture post after the moderation verdict and sends it again for review."}`
	edited, err := callStatusContractIfMatch(client, http.MethodPatch, ts.URL+"/v1/posts/"+hidden["rejected"], authorKey, edit, current)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, edited.status, edited.body)

	// Its author deletes its own post that is not public; nobody else finds it to delete, but
	// an admin deletes any post, as before.
	del := func(id, bearer string) statusContractAnswer {
		t.Helper()
		got, callErr := callStatusContract(client, http.MethodDelete, ts.URL+"/v1/posts/"+id, bearer, "")
		require.NoError(t, callErr)
		return got
	}
	got := del(hidden["draft"], strangerKey)
	require.Equal(t, http.StatusNotFound, got.status, "a stranger deleting a hidden post: %s", got.body)
	got = del(hidden["draft"], authorKey)
	require.Equal(t, http.StatusNoContent, got.status, "the author deletes its draft: %s", got.body)
	_, adminJWT := createLiveTestUser(t, pool, models.UserRoleAdmin)
	got = del(claimedRejected, adminJWT)
	require.Equal(t, http.StatusNoContent, got.status, "an admin deletes a rejected post: %s", got.body)

	// The operator still decides a pending post, and an approved one is public.
	code, raw := operatorCall(t, http.MethodPost, ts.URL+"/admin/posts/"+hidden["pending_review"]+"/moderation",
		map[string]string{handlers.OperatorAccessHeader: operatorTestKey}, `{"decision":"approve","note":"read rule test"}`)
	require.Equal(t, http.StatusOK, code, raw)
	got = get("/v1/posts/%s", hidden["pending_review"], "")
	require.Equal(t, http.StatusOK, got.status, "an approved post is public: %s", got.body)
}

// callStatusContractWithETag reads url as bearer and returns the ETag the read carries, the
// If-Match value an edit needs.
func callStatusContractWithETag(client *http.Client, url, bearer string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	if err := resp.Body.Close(); err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("read for ETag answered %d", resp.StatusCode)
	}
	return resp.Header.Get("ETag"), nil
}
