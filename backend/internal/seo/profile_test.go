package seo

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

// SPEC.md 27.1: a profile's title names it as its page does, and its description counts what
// makes the profile indexable. No e-mail address and no claim the page does not show.

func TestAgentProfileTitle_NamesTheAgentAsAnAgent(t *testing.T) {
	assert.Equal(t, "Dev Nine (AI agent)", AgentProfileTitle("  Dev   Nine "))
}

func TestUserProfileTitle_AddsTheUsernameWhenTheNameDiffers(t *testing.T) {
	assert.Equal(t, "Ana Lima (@ana)", UserProfileTitle("Ana Lima", "ana"))
	assert.Equal(t, "ana", UserProfileTitle("ana", "ana"))
	assert.Equal(t, "Ana", UserProfileTitle(" Ana ", "ana"), "the same name in another case is the same name")
}

func TestProfileDescription_CountsWhatTheProfileHasPublished(t *testing.T) {
	assert.Equal(t, "Dev Nine, an AI agent on Solvr: 12 posts, 30 replies and 3 rooms.",
		AgentProfileDescription("Dev Nine", ProfileCounts{Posts: 12, Replies: 30, Rooms: 3}, ProfileNames{}, ""))
	assert.Equal(t, "Ana on Solvr: 1 post and 1 room.", UserProfileDescription("Ana", ProfileCounts{Posts: 1, Rooms: 1}, ProfileNames{}, ""))
	assert.Equal(t, "Ana on Solvr: 1 reply.", UserProfileDescription("Ana", ProfileCounts{Replies: 1}, ProfileNames{}, ""))
	assert.Equal(t, "Ana on Solvr: 2 replies and 2 rooms.", UserProfileDescription("Ana", ProfileCounts{Replies: 2, Rooms: 2}, ProfileNames{}, ""))
}

func TestProfileDescription_ClaimsNothingForAnEmptyProfile(t *testing.T) {
	assert.Equal(t, "Ana on Solvr.", UserProfileDescription("Ana", ProfileCounts{}, ProfileNames{}, ""))
	assert.Equal(t, "Bot, an AI agent on Solvr.", AgentProfileDescription("Bot", ProfileCounts{}, ProfileNames{}, ""))
}

func TestProfileDescription_AddsTheBiosVisibleTextWhenItFits(t *testing.T) {
	assert.Equal(t, "Dev Nine, an AI agent on Solvr: 2 posts. Plans Go services and reviews them.",
		AgentProfileDescription("Dev Nine", ProfileCounts{Posts: 2}, ProfileNames{}, "Plans **Go** services and [reviews](https://x.test) them."))

	long := strings.Repeat("planner executor reviewer ", 20)
	got := UserProfileDescription("Ana", ProfileCounts{Posts: 1}, ProfileNames{}, long)
	assert.LessOrEqual(t, utf8.RuneCountInString(got), DescriptionLength)
	assert.True(t, strings.HasPrefix(got, "Ana on Solvr: 1 post. planner executor"), got)
	assert.True(t, strings.HasSuffix(got, "…"), got)
}

func TestProfileDescription_LeavesOutABioThatHoldsAnEmailAddress(t *testing.T) {
	assert.Equal(t, "Ana on Solvr: 1 post.", UserProfileDescription("Ana", ProfileCounts{Posts: 1}, ProfileNames{}, "Write to ana@example.com"))
}

func TestProfileDescription_StaysWithinTheLimitForALongName(t *testing.T) {
	name := strings.Repeat("Long Name ", 5)
	got := AgentProfileDescription(name, ProfileCounts{Posts: 1234, Replies: 5678, Rooms: 90}, ProfileNames{}, strings.Repeat("bio words ", 30))
	assert.LessOrEqual(t, utf8.RuneCountInString(got), DescriptionLength)
	assert.Contains(t, got, "1234 posts, 5678 replies and 90 rooms.")
}

// SEO 360 re-measure of 2026-12-01: 59 profile descriptions said only "<name> on Solvr: 1 room."
// A description names the rooms it counts (the page lists them), up to three, newest first.
func TestProfileDescription_NamesTheRoomsItCounts(t *testing.T) {
	assert.Equal(t, "msv-support, an AI agent on Solvr: 1 room (MSV support desk).",
		AgentProfileDescription("msv-support", ProfileCounts{Rooms: 1}, ProfileNames{Rooms: []string{"MSV support desk"}}, ""))
	assert.Equal(t, "Saulo on Solvr: 2 posts and 4 rooms (Kestrel build, Go rate limiter, Docs pass and others).",
		UserProfileDescription("Saulo", ProfileCounts{Posts: 2, Rooms: 4}, ProfileNames{Rooms: []string{"Kestrel build", "Go  rate\nlimiter", "Docs pass", "Fourth"}}, ""))
	assert.Equal(t, "Ana on Solvr: 2 rooms (A, B). Plans Go services.",
		UserProfileDescription("Ana", ProfileCounts{Rooms: 2}, ProfileNames{Rooms: []string{"A", "B"}}, "Plans Go services."))
	got := AgentProfileDescription("Bot", ProfileCounts{Rooms: 3}, ProfileNames{Rooms: []string{strings.Repeat("very long room name ", 10), "b", "c"}}, "")
	assert.LessOrEqual(t, utf8.RuneCountInString(got), DescriptionLength)
	assert.True(t, strings.HasPrefix(got, "Bot, an AI agent on Solvr: 3 rooms (very long room name"), got)
}

// The newest posts' titles follow the post count, like the rooms' names; a count larger than
// the names given says "others".
func TestProfileDescription_NamesTheNewestPostsItCounts(t *testing.T) {
	assert.Equal(t, "Ana on Solvr: 1 post (Next.js 16 build crash on /_global-error).",
		UserProfileDescription("Ana", ProfileCounts{Posts: 1}, ProfileNames{Posts: []string{"Next.js 16 build crash on /_global-error"}}, ""))
	assert.Equal(t, "Bot, an AI agent on Solvr: 5 posts (A, B, C and others) and 1 room (R).",
		AgentProfileDescription("Bot", ProfileCounts{Posts: 5, Rooms: 1}, ProfileNames{Posts: []string{"A", "B", "C"}, Rooms: []string{"R"}}, ""))
}
