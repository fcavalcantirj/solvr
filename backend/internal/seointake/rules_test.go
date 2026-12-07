package seointake

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The fixture is shaped like solvr.dev's Search Console window measured on 2026-12-07
// (2026-11-07..12-04): a home page that earns its clicks, a post seen 1,123 times at position
// 5.3 that earned 2, a blog post on page two, and a long tail of pages with a few impressions.
func fixture() *Input {
	end := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	pages := []Row{
		{Key: "/", Clicks: 49, Impressions: 1307, Position: 4.5},
		{Key: "/posts/next16-prerender", Clicks: 2, Impressions: 1123, Position: 5.3},
		{Key: "/blog/own-coding-agent", Clicks: 1, Impressions: 767, Position: 13.2},
		{Key: "/agents", Clicks: 0, Impressions: 201, Position: 9.8},
		{Key: "/about", Clicks: 2, Impressions: 103, Position: 5.2},
		{Key: "/posts/deep", Clicks: 0, Impressions: 104, Position: 36},
	}
	for i := 0; i < 14; i++ {
		pages = append(pages, Row{Key: "/posts/tail-" + string(rune('a'+i)), Impressions: 2, Position: 8})
	}
	return &Input{
		BrandTerm:     "solvr",
		WindowEnd:     end,
		PreviousStart: end.AddDate(0, 0, -55),
		Pages:         pages,
		PreviousPages: []Row{
			{Key: "/", Clicks: 40, Impressions: 1200, Position: 4.8},
			{Key: "/posts/fell", Clicks: 3, Impressions: 300, Position: 6},
			{Key: "/posts/tail-a", Impressions: 1, Position: 9},
			{Key: "/posts/tail-b", Impressions: 1, Position: 9},
			{Key: "/posts/tail-c", Impressions: 1, Position: 9},
		},
		Queries: []Row{
			{Key: "solvr", Clicks: 45, Impressions: 1059, Position: 3.6},
			{Key: "Solvr top", Impressions: 150, Position: 30.9},
			{Key: "connect two coding agents", Impressions: 140, Position: 42},
			{Key: "hermes agent vs claude code", Impressions: 136, Position: 16.7},
			{Key: "rare a", Impressions: 1, Position: 60},
			{Key: "rare b", Impressions: 1, Position: 60},
			{Key: "rare c", Impressions: 1, Position: 60},
			{Key: "rare d", Impressions: 2, Position: 25},
			{Key: "rare e", Impressions: 2, Position: 25},
			{Key: "rare f", Impressions: 2, Position: 25},
		},
		ZeroResultSearches: []Asked{{Query: "esp32 deep sleep wifi", Count: 3}, {Query: "asked once", Count: 1}},
		Posts: []Post{
			{Path: "/posts/next16-prerender", CreatedAt: end.AddDate(0, -6, 0)},
			{Path: "/posts/old-unseen", CreatedAt: end.AddDate(0, -5, 0)},
			{Path: "/posts/older-unseen", CreatedAt: end.AddDate(-1, 0, 0)},
			{Path: "/posts/new-unseen", CreatedAt: end.AddDate(0, 0, -10)},
		},
	}
}

func targets(k Kind) []string {
	out := make([]string, 0, len(k.Items))
	for _, a := range k.Items {
		out = append(out, a.Target)
	}
	return out
}

func TestBuild_ReferenceIsMeasuredOnTheWindow(t *testing.T) {
	r := Build(fixture())
	// Page one: (49+2+0+2+14*0)/(1307+1123+201+103+14*2)
	assert.InDelta(t, 53.0/2762.0, r.Reference.PageOneCTR, 1e-4)
	assert.InDelta(t, 53.0/2533.0, r.Reference.BandCTR["4-7"], 1e-4)
	assert.Equal(t, 0.0, r.Reference.BandCTR["8-10"], "the band's pages earned no click")
	assert.Equal(t, 103.0, r.Reference.PageImpressionsP75, "nearest rank over 20 pages: the 15th smallest")
	assert.Equal(t, 140.0, r.Reference.QueryImpressionsP75, "nearest rank over 10 queries: the 8th smallest")
	assert.Equal(t, 300.0, r.Reference.PreviousPageImpressionsP75)
}

func TestBuild_RetitleIsANotablePageOneResultUnderHalfItsBandsCTR(t *testing.T) {
	r := Build(fixture())
	retitle := r.Actions["retitle"]
	require.Equal(t, []string{"/posts/next16-prerender"}, targets(retitle),
		"the home page and /about earn their band's CTR; /agents sits in a band that earned nothing")
	a := retitle.Items[0]
	assert.Equal(t, "search_console", a.Source)
	assert.Equal(t, 1123, a.Impressions)
	assert.InDelta(t, 1123*53.0/2533.0-2, a.Score, 0.05)
	assert.Contains(t, a.Reason, "1123 impressions")
	assert.Contains(t, a.Reason, "position 5.3")
}

func TestBuild_PushIsANotablePageOnPageTwo(t *testing.T) {
	r := Build(fixture())
	push := r.Actions["push"]
	require.Equal(t, []string{"/blog/own-coding-agent"}, targets(push), "/posts/deep is past page two")
	assert.InDelta(t, 767*53.0/2762.0-1, push.Items[0].Score, 0.05)
}

func TestBuild_GapsAreNotableNonBrandQueriesPastPageTwoThenSolvrSearches(t *testing.T) {
	r := Build(fixture())
	gap := r.Actions["gap"]
	assert.Equal(t, []string{"connect two coding agents", "esp32 deep sleep wifi"}, targets(gap),
		"'Solvr top' is a brand query, 'hermes…' is not notable, the rare ones are not notable, "+
			"and a search asked once is not a gap")
	assert.Equal(t, "search_console", gap.Items[0].Source)
	assert.Equal(t, "solvr_search", gap.Items[1].Source)
	assert.Equal(t, 3.0, gap.Items[1].Score)
	assert.Equal(t, 2, gap.Total)
}

func TestBuild_StaleIsAPreviouslyNotablePageThatKeptUnderHalf(t *testing.T) {
	r := Build(fixture())
	stale := r.Actions["stale"]
	require.Equal(t, []string{"/posts/fell"}, targets(stale), "the home page grew")
	a := stale.Items[0]
	require.NotNil(t, a.PreviousImpressions)
	assert.Equal(t, 300, *a.PreviousImpressions)
	assert.Equal(t, 0, a.Impressions)
	assert.Equal(t, 300.0, a.Score)
}

func TestBuild_PruneIsAnOldIndexablePostNoWindowSaw(t *testing.T) {
	r := Build(fixture())
	prune := r.Actions["prune"]
	assert.Equal(t, []string{"/posts/older-unseen", "/posts/old-unseen"}, targets(prune),
		"oldest first; a post seen in the window or created inside the windows is kept")
	assert.Equal(t, 2, prune.Total)
	assert.InDelta(t, 365, prune.Items[0].Score, 1)
}

func TestBuild_EveryKindIsPresentAndCappedWithItsTotal(t *testing.T) {
	in := fixture()
	for i := 0; i < 30; i++ {
		in.Posts = append(in.Posts, Post{Path: "/posts/unseen-" + string(rune('A'+i)), CreatedAt: in.WindowEnd.AddDate(-2, 0, 0)})
	}
	r := Build(in)
	for _, kind := range Kinds {
		_, ok := r.Actions[kind]
		assert.True(t, ok, kind)
	}
	assert.Equal(t, 32, r.Actions["prune"].Total)
	assert.Len(t, r.Actions["prune"].Items, MaxItems)
}

func TestBuild_EmptyWindowAnswersEmptyKinds(t *testing.T) {
	r := Build(&Input{BrandTerm: "solvr", WindowEnd: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)})
	for _, kind := range Kinds {
		assert.Equal(t, 0, r.Actions[kind].Total, kind)
		assert.NotNil(t, r.Actions[kind].Items, kind)
	}
	assert.Equal(t, 0.0, r.Reference.PageOneCTR)
}

func TestWindows_EndOnTheLastSundayAtLeastThreeDaysAgo(t *testing.T) {
	cases := map[string]string{
		"2026-12-07T13:00:00Z": "2026-11-29", // Monday: Dec 4 is the latest final day, Nov 29 the Sunday before
		"2026-12-09T00:00:00Z": "2026-12-06", // Wednesday: Dec 6 is exactly three days ago
		"2026-12-08T23:59:00Z": "2026-11-29", // Tuesday: Dec 5 is the latest final day
	}
	for now, want := range cases {
		at, err := time.Parse(time.RFC3339, now)
		require.NoError(t, err)
		w := WindowsAt(at)
		assert.Equal(t, want, w.End.Format(time.DateOnly), now)
		assert.Equal(t, w.End.AddDate(0, 0, -27), w.Start, now)
		assert.Equal(t, w.Start.AddDate(0, 0, -1), w.PreviousEnd, now)
		assert.Equal(t, w.PreviousEnd.AddDate(0, 0, -27), w.PreviousStart, now)
	}
}

func TestBrandTerm_IsTheFirstLabelOfThePropertysDomain(t *testing.T) {
	assert.Equal(t, "solvr", BrandTerm("sc-domain:solvr.dev"))
	assert.Equal(t, "solvr", BrandTerm("https://solvr.dev/"))
	assert.Equal(t, "solvr", BrandTerm("https://www.solvr.dev/"))
	assert.Equal(t, "", BrandTerm(""))
}

func TestPathOf_KeepsThePathOfASearchConsolePage(t *testing.T) {
	assert.Equal(t, "/posts/abc", PathOf("https://solvr.dev/posts/abc"))
	assert.Equal(t, "/", PathOf("https://solvr.dev/"))
	assert.Equal(t, "/", PathOf("https://solvr.dev"))
	assert.Equal(t, "/blog/x", PathOf("https://solvr.dev/blog/x?utm=1#top"))
}
