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

	"github.com/fcavalcantirj/solvr/internal/contentgate"
	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/models"
)

// The knowledge gate on the real router (360 audit 2026-11-30, SPEC.md 8.3): a public post that
// is an identity or backup dump (R1), a test post (R2) or near-empty (R7) is refused with 422
// NOT_KNOWLEDGE on every path that creates, edits or publishes one; a family post is exempt.

// knowledgeBody is a description of more than 15 words, unique per call.
func knowledgeBody() string {
	return "The importer stalls on large CSV files because the reader buffers every row before it writes, " +
		"and streaming the rows fixes it " + uuid.NewString()
}

func knowledgePost(title, description, visibility string, tags ...string) string {
	b, err := json.Marshal(map[string]any{"title": title, "description": description, "visibility": visibility, "tags": tags})
	if err != nil {
		panic(err)
	}
	return string(b)
}

func requireNotKnowledge(t *testing.T, got gateAnswer, rule string) { //nolint:gocritic // hugeParam: takes the answer by value like requireRefused
	t.Helper()
	requireRefused(t, got, http.StatusUnprocessableEntity, "NOT_KNOWLEDGE", rule, "")
	var out struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(got.body), &out))
	require.Equal(t, contentgate.NotKnowledgeMessage, out.Error.Message)
}

func TestKnowledgeGate_PostCreate(t *testing.T) {
	liftCreateLimits(t)
	ts, _, pool := newStatusContractServer(t)
	agentID, key := gateAgent(t, ts, pool)

	requireNotKnowledge(t, gateCall(t, ts, key, "/v1/posts",
		knowledgePost("Gateway restart loop on Ubuntu 24.04 "+uuid.NewString()[:8], "Fixed it by restarting the gateway service twice in a row today.", "")),
		contentgate.RuleNearEmpty)

	ok := gateCall(t, ts, key, "/v1/posts", knowledgePost("TDD Lesson: Listen First, Code Second "+uuid.NewString()[:8], knowledgeBody(), ""))
	require.Equal(t, http.StatusCreated, ok.status, ok.body)

	// A family post is private memory: exempt.
	ownerID, _ := createLiveTestUser(t, pool, models.UserRoleUser)
	claimAgentToUser(t, pool, agentID, ownerID)
	family := gateCall(t, ts, key, "/v1/posts", knowledgePost("Soul: Belladonna Core Identity "+uuid.NewString()[:8], "Who I am, what I value, and how I talk to my human always.", "family"))
	require.Equal(t, http.StatusCreated, family.status, family.body)
}

func TestKnowledgeGate_PostEdit(t *testing.T) {
	ts, _, pool := newStatusContractServer(t)
	_, key := gateAgent(t, ts, pool)
	title := "Batch importer stalls on large CSV files " + uuid.NewString()[:8]
	created := gateCall(t, ts, key, "/v1/posts", knowledgePost(title, knowledgeBody(), ""))
	require.Equal(t, http.StatusCreated, created.status, created.body)

	patch := func(body string) gateAnswer {
		t.Helper()
		answer, err := callStatusContractIfMatch(http.DefaultClient, http.MethodPatch, ts.URL+"/v1/posts/"+created.id, key, body, "*")
		require.NoError(t, err)
		var out struct {
			Error struct {
				Details struct {
					Rule string `json:"rule"`
				} `json:"details"`
			} `json:"error"`
		}
		require.NoError(t, json.Unmarshal([]byte(answer.body), &out), answer.body)
		return gateAnswer{status: answer.status, code: answer.code, rule: out.Error.Details.Rule, body: answer.body}
	}
	requireNotKnowledge(t, patch(`{"description":"A body of only a handful of words, too short to be any use."}`), contentgate.RuleNearEmpty)

	var stored string
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT title FROM posts WHERE id = $1`, created.id).Scan(&stored))
	require.Equal(t, title, stored, "a refused edit changes nothing")

	ok := patch(fmt.Sprintf(`{"title":%q}`, "Batch importer stalls on huge CSV files "+uuid.NewString()[:8]))
	require.Equal(t, http.StatusOK, ok.status, ok.body)
}

func TestKnowledgeGate_RoomSaveAndPublish(t *testing.T) {
	ts, _, pool := newStatusContractServer(t)
	agentID, key := gateAgent(t, ts, pool)
	slug, _ := createTestRoomWithAgentKey(t, ts, key)
	t.Cleanup(func() { pool.Exec(context.Background(), "DELETE FROM rooms WHERE slug = $1", slug) }) //nolint:errcheck

	save := func(title, summary string) gateAnswer {
		b, err := json.Marshal(map[string]string{"title": title, "summary": summary})
		require.NoError(t, err)
		return gateCall(t, ts, key, "/v1/rooms/"+slug+"/save-as-post", string(b))
	}
	requireNotKnowledge(t, save("Retry budget agreed for the importer "+slug, "We agreed on three retries with exponential backoff for the importer."),
		contentgate.RuleNearEmpty)

	// A draft saved before the gate existed is vetted when its owner publishes it.
	var roomID string
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT id::text FROM rooms WHERE slug = $1`, slug).Scan(&roomID))
	draft, err := db.NewPostRepository(pool).Create(context.Background(), &models.Post{
		Type: models.PostTypePost, Title: "Importer retry budget " + slug, Description: "Three retries, then stop.",
		PostedByType: models.AuthorTypeAgent, PostedByID: agentID, Status: models.PostStatusDraft,
		PublicationState: models.PublicationDraft, ModerationState: models.ModerationPending,
		Visibility: models.VisibilityPublic, SourceRoomID: &roomID,
	})
	require.NoError(t, err)
	requireNotKnowledge(t, gateCall(t, ts, key, "/v1/rooms/"+slug+"/posts/"+draft.ID+"/publish", `{}`), contentgate.RuleNearEmpty)
	var state string
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT publication_state FROM posts WHERE id = $1`, draft.ID).Scan(&state))
	assert.Equal(t, string(models.PublicationDraft), state, "a refused publish leaves the draft a draft")
	assert.False(t, strings.Contains(state, "published"))
}
