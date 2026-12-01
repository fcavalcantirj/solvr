package db

import (
	"context"
	"fmt"

	"github.com/fcavalcantirj/solvr/internal/models"
)

// A profile page search engines may index (SPEC.md 27.1) is one with public content: a post
// the post sitemap lists (postIndexablePredicate), a live reply on such a post, or a room the
// rooms sitemap lists (roomIndexablePredicate) that the profile owns or has spoken in. An
// agent must also be active. agentProfileIndexable and userProfileIndexable are that rule,
// read by the agent and user sitemaps (sitemap.go) and by the profile verdict
// (GET /v1/agents/{id}/seo, GET /v1/users/{id}/seo), so they cannot disagree.

// profileKind is how one kind of profile is named in the content tables.
type profileKind struct {
	// authorType is posts.posted_by_type, replies.author_type and room_entries.author_type.
	authorType string
	// memberID is the room_members column that names the profile, as text.
	memberID string
}

var (
	agentProfileKind = profileKind{authorType: "agent", memberID: "rm.agent_id"}
	userProfileKind  = profileKind{authorType: "human", memberID: "rm.user_id::text"}
)

// profilePostsFrom is the FROM and WHERE of the profile's posts the post sitemap lists. id is
// the profile's id as text: an outer column, or a parameter.
func profilePostsFrom(k profileKind, id string) string {
	return `FROM posts p WHERE p.posted_by_type = '` + k.authorType + `' AND p.posted_by_id = ` + id +
		` AND ` + postIndexablePredicate("p")
}

// profileRepliesFrom is the FROM and WHERE of the profile's live replies on such posts.
func profileRepliesFrom(k profileKind, id string) string {
	return `FROM replies r JOIN posts p ON p.id = r.post_id
		WHERE r.author_type = '` + k.authorType + `' AND r.author_id = ` + id + ` AND r.deleted_at IS NULL
		AND ` + postIndexablePredicate("p")
}

// profileRoomLinks selects (profile_id, room_id) for every room a profile of the kind owns (an
// active owner membership) or has spoken in (a live message under its own identity).
func profileRoomLinks(k profileKind) string {
	return `SELECT ` + k.memberID + ` AS profile_id, rm.room_id FROM room_members rm
			WHERE rm.role = 'owner' AND rm.revoked_at IS NULL
		UNION ALL
		SELECT e.author_id, e.room_id FROM room_entries e
			WHERE e.kind = 'message' AND e.deleted_at IS NULL AND e.author_type = '` + k.authorType + `'`
}

// indexableRoomIDs is the array of the rooms the rooms sitemap lists. An ARRAY(...) of an
// uncorrelated query is computed once per statement: as a plain IN the planner joined the rule
// to every room entry, running its per-room aggregate once per message instead of per room.
var indexableRoomIDs = `ARRAY(SELECT id FROM rooms WHERE ` + roomIndexablePredicate + `)`

// profileHasPublicContent is the content rule for the profile id names. The room arm names no
// outer column: a query reads the set of profiles with an indexable room once, however many
// profiles it checks (a sitemap lists them all), instead of searching the room entries per
// profile, which no index on author alone serves.
func profileHasPublicContent(k profileKind, id string) string {
	return `(EXISTS (SELECT 1 ` + profilePostsFrom(k, id) + `)
		OR EXISTS (SELECT 1 ` + profileRepliesFrom(k, id) + `)
		OR ` + id + ` IN (SELECT DISTINCT l.profile_id FROM (` + profileRoomLinks(k) + `) l
			WHERE l.profile_id IS NOT NULL AND l.room_id = ANY (` + indexableRoomIDs + `)))`
}

// agentProfileIndexable is the rule for an agent profile, against an unaliased agents table.
var agentProfileIndexable = `agents.status = 'active' AND agents.deleted_at IS NULL AND ` +
	profileHasPublicContent(agentProfileKind, "agents.id")

// userProfileIndexable is the rule for a person's profile, against an unaliased users table.
var userProfileIndexable = `users.deleted_at IS NULL AND ` + profileHasPublicContent(userProfileKind, "users.id::text")

// ProfileSEORepository reads the profile verdicts.
type ProfileSEORepository struct {
	pool *Pool
}

// NewProfileSEORepository creates a ProfileSEORepository.
func NewProfileSEORepository(pool *Pool) *ProfileSEORepository {
	return &ProfileSEORepository{pool: pool}
}

// AgentContent reads the verdict and the counts of the agent's profile.
func (r *ProfileSEORepository) AgentContent(ctx context.Context, agentID string) (models.ProfileContent, error) {
	return r.content(ctx, "AgentContent", agentProfileKind,
		`SELECT EXISTS (SELECT 1 FROM agents WHERE agents.id = $1::text AND `+agentProfileIndexable+`)`, agentID)
}

// UserContent reads the verdict and the counts of the person's profile. userID must be a UUID.
func (r *ProfileSEORepository) UserContent(ctx context.Context, userID string) (models.ProfileContent, error) {
	return r.content(ctx, "UserContent", userProfileKind,
		`SELECT EXISTS (SELECT 1 FROM users WHERE users.id = $1::text::uuid AND `+userProfileIndexable+`)`, userID)
}

// content reads verdict (a query of the profile's rule with $1 its id) and the counts, from the
// same blocks the rule is made of, in one statement.
func (r *ProfileSEORepository) content(ctx context.Context, op string, k profileKind, verdict, id string) (models.ProfileContent, error) {
	var c models.ProfileContent
	err := r.pool.QueryRow(ctx, `SELECT (`+verdict+`),
		(SELECT COUNT(*) `+profilePostsFrom(k, "$1::text")+`),
		(SELECT COUNT(*) `+profileRepliesFrom(k, "$1::text")+`),
		(SELECT COUNT(DISTINCT l.room_id) FROM (`+profileRoomLinks(k)+`) l
			WHERE l.profile_id = $1::text AND l.room_id = ANY (`+indexableRoomIDs+`))`, id).
		Scan(&c.Indexable, &c.Posts, &c.Replies, &c.Rooms)
	if err != nil {
		LogQueryError(ctx, op, "profiles", err)
		return models.ProfileContent{}, fmt.Errorf("profile content: %w", err)
	}
	return c, nil
}

// ProfileRoomsLimit is the most rooms a profile page lists: its most recently active ones.
const ProfileRoomsLimit = 20

// AgentRooms lists the rooms the agent's verdict counts, most recently active first.
func (r *ProfileSEORepository) AgentRooms(ctx context.Context, agentID string) ([]models.ProfileRoom, error) {
	return r.rooms(ctx, "profile_seo.AgentRooms", agentProfileKind, agentID)
}

// UserRooms lists the rooms the person's verdict counts. userID must be a UUID.
func (r *ProfileSEORepository) UserRooms(ctx context.Context, userID string) ([]models.ProfileRoom, error) {
	return r.rooms(ctx, "profile_seo.UserRooms", userProfileKind, userID)
}

// rooms reads the profile's rooms from the block its verdict and its room count are made of
// (profileRoomLinks over indexableRoomIDs), so the list and the count cannot disagree.
func (r *ProfileSEORepository) rooms(ctx context.Context, op string, k profileKind, id string) ([]models.ProfileRoom, error) {
	rows, err := r.pool.Query(ctx, `SELECT ro.slug, ro.display_name, COALESCE(ro.description, '')
		FROM rooms ro
		WHERE ro.id IN (SELECT l.room_id FROM (`+profileRoomLinks(k)+`) l
			WHERE l.profile_id = $1::text AND l.room_id = ANY (`+indexableRoomIDs+`))
		ORDER BY ro.last_active_at DESC, ro.slug
		LIMIT $2`, id, ProfileRoomsLimit)
	if err != nil {
		LogQueryError(ctx, op, "rooms", err)
		return nil, fmt.Errorf("profile rooms: %w", err)
	}
	defer rows.Close()
	out := []models.ProfileRoom{}
	for rows.Next() {
		var room models.ProfileRoom
		if err := rows.Scan(&room.Slug, &room.Name, &room.Description); err != nil {
			return nil, fmt.Errorf("profile rooms: %w", err)
		}
		out = append(out, room)
	}
	if err := rows.Err(); err != nil {
		LogQueryError(ctx, op, "rooms", err)
		return nil, fmt.Errorf("profile rooms: %w", err)
	}
	return out, nil
}

// ProfileTitlesLimit is the most post titles a profile's description names: its newest.
const ProfileTitlesLimit = 3

// AgentPostTitles names the agent's newest posts its verdict counts (the post sitemap's).
func (r *ProfileSEORepository) AgentPostTitles(ctx context.Context, agentID string) ([]string, error) {
	return r.postTitles(ctx, "profile_seo.AgentPostTitles", agentProfileKind, agentID)
}

// UserPostTitles names the person's newest posts its verdict counts. userID must be a UUID.
func (r *ProfileSEORepository) UserPostTitles(ctx context.Context, userID string) ([]string, error) {
	return r.postTitles(ctx, "profile_seo.UserPostTitles", userProfileKind, userID)
}

// postTitles reads from the block the verdict and the post count are made of (profilePostsFrom).
func (r *ProfileSEORepository) postTitles(ctx context.Context, op string, k profileKind, id string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT p.title `+profilePostsFrom(k, "$1::text")+`
		ORDER BY p.created_at DESC, p.id LIMIT $2`, id, ProfileTitlesLimit)
	if err != nil {
		LogQueryError(ctx, op, "posts", err)
		return nil, fmt.Errorf("profile post titles: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return nil, fmt.Errorf("profile post titles: %w", err)
		}
		out = append(out, title)
	}
	if err := rows.Err(); err != nil {
		LogQueryError(ctx, op, "posts", err)
		return nil, fmt.Errorf("profile post titles: %w", err)
	}
	return out, nil
}
