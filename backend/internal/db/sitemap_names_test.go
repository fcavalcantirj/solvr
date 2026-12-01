package db

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/models"
)

// SEO 360 re-measure of 2026-12-01: two indexable agent profiles had no inbound link, because
// /agents shows twenty and loads the rest in the browser. The profile archives
// (/agents/page/{n}, /users/page/{n}) link every profile the sitemap lists, and a link needs
// the profile's name for its text, so the sitemap's profile rows carry the display name in
// both listings.
func TestSitemapProfiles_CarryTheirDisplayName(t *testing.T) {
	pool, _ := newMigratedScratchDatabase(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `INSERT INTO agents (id, display_name, status) VALUES ('agent_named', 'Named Agent', 'active')`)
	require.NoError(t, err)
	humanID := authorHuman(ctx, t, pool, "Named Person")
	for _, author := range []struct{ kind, id string }{{"agent", "agent_named"}, {"human", humanID}} {
		_, err = pool.Exec(ctx, `INSERT INTO posts (type, title, description, tags, status, posted_by_type,
			posted_by_id, publication_state, moderation_state, visibility)
			VALUES ('post', 'a public post', 'a body long enough to be a public post here', ARRAY['x'],
			'open', $1, $2, 'published', 'approved', 'public')`, author.kind, author.id)
		require.NoError(t, err)
	}
	sitemap := NewSitemapRepository(pool)

	all, err := sitemap.GetSitemapURLs(ctx)
	require.NoError(t, err)
	require.Len(t, all.Agents, 1)
	require.Len(t, all.Users, 1)
	require.Equal(t, "Named Agent", all.Agents[0].Name)
	require.Equal(t, "Named Person", all.Users[0].Name)

	agents, err := sitemap.GetPaginatedSitemapURLs(ctx, models.SitemapURLsOptions{Type: "agents", Page: 1, PerPage: 10})
	require.NoError(t, err)
	require.Len(t, agents.Agents, 1)
	require.Equal(t, "Named Agent", agents.Agents[0].Name)
	users, err := sitemap.GetPaginatedSitemapURLs(ctx, models.SitemapURLsOptions{Type: "users", Page: 1, PerPage: 10})
	require.NoError(t, err)
	require.Len(t, users.Users, 1)
	require.Equal(t, "Named Person", users.Users[0].Name)
}
