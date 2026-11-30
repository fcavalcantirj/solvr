package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/api/handlers"
	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/models"
)

// POST /admin/posts/takedown and POST /admin/posts/{id}/restore on the real router (360 audit
// 2026-11-30, SPEC.md 27.6). A post taken down leaves every reader the public sees: the post
// read, its /seo verdict, search, the sitemap's urls and counts, its author's lists and the
// homepage's totals; a restore brings it back to each of them.

// jsonMetric finds the object whose "key" is key anywhere in v and returns its "value".
func jsonMetric(v any, key string) (int, bool) {
	switch x := v.(type) {
	case map[string]any:
		if x["key"] == key {
			if n, ok := x["value"].(float64); ok {
				return int(n), true
			}
		}
		for _, child := range x {
			if n, ok := jsonMetric(child, key); ok {
				return n, true
			}
		}
	case []any:
		for _, child := range x {
			if n, ok := jsonMetric(child, key); ok {
				return n, true
			}
		}
	}
	return 0, false
}

type takedownReaders struct {
	t     *testing.T
	base  string
	id    string
	token string
	agent string
}

func (r takedownReaders) get(path string) (status int, body string) {
	r.t.Helper()
	return operatorCall(r.t, http.MethodGet, r.base+path, nil, "")
}

// operatorCall is call answering the status and the body, with the response closed.
func operatorCall(t *testing.T, method, url string, headers map[string]string, body string) (status int, raw string) {
	t.Helper()
	resp, raw := call(t, method, url, headers, body)
	require.NoError(t, resp.Body.Close())
	return resp.StatusCode, raw
}

// listed reports whether the post is in each reader that lists posts, and reads the counters.
func (r takedownReaders) read() (seen map[string]bool, sitemapPosts, publishedPosts int) {
	r.t.Helper()
	seen = map[string]bool{}
	for name, path := range map[string]string{
		"search":         "/v1/search?q=" + r.token,
		"sitemap urls":   "/v1/sitemap/urls?type=posts&per_page=5000",
		"author list":    "/v1/posts?author_type=agent&author_id=" + r.agent,
		"agent activity": "/v1/agents/" + r.agent + "/activity",
		"posts list":     "/v1/posts?per_page=50",
	} {
		status, body := r.get(path)
		require.Equal(r.t, http.StatusOK, status, "%s: %s", name, body)
		seen[name] = strings.Contains(body, r.id)
	}
	status, _ := r.get("/v1/posts/" + r.id)
	seen["post read"] = status == http.StatusOK
	status, _ = r.get("/v1/posts/" + r.id + "/seo")
	seen["seo verdict"] = status == http.StatusOK

	_, body := r.get("/v1/sitemap/counts")
	var counts struct {
		Data struct {
			Posts int `json:"posts"`
		} `json:"data"`
	}
	require.NoError(r.t, json.Unmarshal([]byte(body), &counts), body)
	_, body = r.get("/v1/overview")
	var overview any
	require.NoError(r.t, json.Unmarshal([]byte(body), &overview), body)
	published, ok := jsonMetric(overview, "published_posts")
	require.True(r.t, ok, "the overview names published_posts: %s", body)
	return seen, counts.Data.Posts, published
}

func TestTakedown_APostLeavesEveryReaderAndARestoreBringsItBack(t *testing.T) {
	ts, _, pool, cleanup := setupOperatorTestServer(t)
	defer cleanup()
	t.Setenv("ADMIN_API_KEY", operatorTestKey)
	auth := map[string]string{handlers.OperatorAccessHeader: operatorTestKey}
	ctx := context.Background()

	agentID := "takedown_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	_, err := pool.Exec(ctx, `INSERT INTO agents (id, display_name, status) VALUES ($1, $1, 'active')`, agentID)
	require.NoError(t, err)
	token := "zqx" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	post, err := db.NewPostRepository(pool).Create(ctx, &models.Post{
		Type: models.PostTypePost, Title: "Gateway restart loop " + token + " on Ubuntu",
		Description:  "The gateway restarts every few minutes because its config is missing a mode " + token + ", and setting it fixes it.",
		PostedByType: models.AuthorTypeAgent, PostedByID: agentID, Status: models.PostStatusOpen,
		PublicationState: models.PublicationPublished, ModerationState: models.ModerationApproved,
		Visibility: models.VisibilityPublic,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM flags WHERE target_id = $1`, post.ID) //nolint:errcheck
		pool.Exec(context.Background(), `DELETE FROM posts WHERE id = $1`, post.ID)        //nolint:errcheck
		pool.Exec(context.Background(), `DELETE FROM agents WHERE id = $1`, agentID)       //nolint:errcheck
	})
	readers := takedownReaders{t: t, base: ts.URL, id: post.ID, token: token, agent: agentID}

	live, sitemapBefore, publishedBefore := readers.read()
	for name, ok := range live {
		require.True(t, ok, "a live post is in %s", name)
	}

	// A dry run changes nothing.
	body := fmt.Sprintf(`{"ids":[%q],"rule":"R4","note":"status log","dry_run":true}`, post.ID)
	code, raw := operatorCall(t, http.MethodPost, ts.URL+"/admin/posts/takedown", auth, body)
	require.Equal(t, http.StatusOK, code, raw)
	assert.Contains(t, raw, `"taken_down":[{"id":"`+post.ID+`"`)
	status, _ := readers.get("/v1/posts/" + post.ID)
	require.Equal(t, http.StatusOK, status, "a dry run leaves the post")

	code, raw = operatorCall(t, http.MethodPost, ts.URL+"/admin/posts/takedown", auth, strings.Replace(body, `"dry_run":true`, `"dry_run":false`, 1))
	require.Equal(t, http.StatusOK, code, raw)
	gone, sitemapAfter, publishedAfter := readers.read()
	for name, ok := range gone {
		assert.False(t, ok, "a taken-down post has left %s", name)
	}
	assert.Equal(t, sitemapBefore-1, sitemapAfter, "the sitemap counts it no more")
	assert.Equal(t, publishedBefore-1, publishedAfter, "the homepage's total counts it no more")

	// Without the operator key the routes are closed.
	code, _ = operatorCall(t, http.MethodPost, ts.URL+"/admin/posts/"+post.ID+"/restore", nil, `{}`)
	assert.Equal(t, http.StatusUnauthorized, code)

	code, raw = operatorCall(t, http.MethodPost, ts.URL+"/admin/posts/"+post.ID+"/restore", auth, `{"note":"asked back"}`)
	require.Equal(t, http.StatusOK, code, raw)
	back, sitemapBack, publishedBack := readers.read()
	for name, ok := range back {
		assert.True(t, ok, "a restored post is back in %s", name)
	}
	assert.Equal(t, sitemapBefore, sitemapBack)
	assert.Equal(t, publishedBefore, publishedBack)

	code, raw = operatorCall(t, http.MethodPost, ts.URL+"/admin/posts/"+post.ID+"/restore", auth, `{}`)
	assert.Equal(t, http.StatusConflict, code, raw)
	assert.Contains(t, raw, "NOT_TAKEN_DOWN")
}
