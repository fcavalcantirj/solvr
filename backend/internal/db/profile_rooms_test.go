package db

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/models"
)

// SEO 360 re-measure of 2026-12-01: 37 of 61 indexable agent profiles and 24 of 35 people's
// showed under 600 characters, many of them profiles whose only public work is a room. The
// verdict counts those rooms; the profile page now lists them, named and described, and its
// description names them. The list is exactly the rooms the verdict counts: indexable rooms
// the profile owns or spoke in, most recently active first.
func TestProfileRooms_ListExactlyTheRoomsTheVerdictCounts(t *testing.T) {
	f := newProfileFixture(t)
	ctx := context.Background()
	repo := NewProfileSEORepository(f.pool)

	for _, label := range []string{"roomOwner", "roomSpeaker", "other"} {
		rooms, err := repo.AgentRooms(ctx, f.agents[label])
		require.NoError(t, err)
		require.Len(t, rooms, 1, "agent %s", label)
		assert.True(t, strings.HasPrefix(rooms[0].Slug, "profile-two-way-"), "agent %s: %s", label, rooms[0].Slug)
		assert.Equal(t, rooms[0].Slug, rooms[0].Name, "the fixture names each room by its slug")
	}
	for _, label := range []string{"post", "thinRoom", "privateRoom", "empty"} {
		rooms, err := repo.AgentRooms(ctx, f.agents[label])
		require.NoError(t, err)
		assert.Empty(t, rooms, "agent %s lists no room the rooms sitemap does not list", label)
	}
	for _, label := range []string{"roomOwner", "speaker"} {
		rooms, err := repo.UserRooms(ctx, f.users[label])
		require.NoError(t, err)
		require.Len(t, rooms, 1, "user %s", label)
	}
	rooms, err := repo.UserRooms(ctx, f.users["post"])
	require.NoError(t, err)
	assert.Empty(t, rooms)

	// A described room carries its description; the list is newest activity first and bounded.
	f.exec(t, `UPDATE rooms SET description = 'Plans and ships the build.' WHERE slug LIKE 'profile-two-way-%'`)
	rooms, err = repo.AgentRooms(ctx, f.agents["other"])
	require.NoError(t, err)
	require.Len(t, rooms, 1)
	assert.Equal(t, models.ProfileRoom{Slug: rooms[0].Slug, Name: rooms[0].Name, Description: "Plans and ships the build."}, rooms[0])
	assert.Equal(t, 20, ProfileRoomsLimit)
}

// A description names the newest posts it counts too, like the rooms: the post sitemap's posts
// of the profile, newest first, at most ProfileTitlesLimit.
func TestProfilePostTitles_NameTheNewestPostsTheVerdictCounts(t *testing.T) {
	f := newProfileFixture(t)
	ctx := context.Background()
	repo := NewProfileSEORepository(f.pool)

	titles, err := repo.AgentPostTitles(ctx, f.agents["post"])
	require.NoError(t, err)
	require.Len(t, titles, 1)
	assert.True(t, strings.HasPrefix(titles[0], "Profile fixture post "), titles[0])
	for _, label := range []string{"hiddenPost", "reply", "roomOwner", "empty"} {
		none, noneErr := repo.AgentPostTitles(ctx, f.agents[label])
		require.NoError(t, noneErr)
		assert.Empty(t, none, "agent %s has no post the post sitemap lists", label)
	}
	titles, err = repo.UserPostTitles(ctx, f.users["post"])
	require.NoError(t, err)
	require.Len(t, titles, 1)

	for i := 0; i < 5; i++ {
		f.post(t, "agent", f.agents["post"], true)
	}
	titles, err = repo.AgentPostTitles(ctx, f.agents["post"])
	require.NoError(t, err)
	assert.Len(t, titles, ProfileTitlesLimit)
	assert.Equal(t, 3, ProfileTitlesLimit)
}
