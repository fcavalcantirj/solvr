// Package seointake turns a window of Search Console data, Solvr's own zero-result searches and
// the indexable posts into the weekly SEO action list (SPEC.md 27.6, "Weekly SEO intake").
// Every threshold is measured on the window itself: the site's CTR by position band, its
// page-one CTR, and the 75th percentile of impressions. Nothing here reads a clock or a network.
package seointake

import (
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Kinds are the action kinds, in the order the report and the notice list them.
var Kinds = []string{"retitle", "push", "gap", "stale", "prune"}

// MaxItems is how many items each kind lists; Total counts them all.
const MaxItems = 20

// MinTimesAsked is how often people must have run a Solvr search with nothing found for it to be
// a content gap: once is one person's wording, twice is a demand.
const MinTimesAsked = 2

// finalDataLag is how far behind Search Console's final data is (2-3 days).
const finalDataLag = 3 * 24 * time.Hour

// windowDays is the length of each window.
const windowDays = 28

// Row is one Search Console row: a page path or a query, with its window totals.
type Row struct {
	Key         string
	Clicks      float64
	Impressions float64
	Position    float64
}

// Asked is a search people ran on Solvr that found nothing, and how often.
type Asked struct {
	Query string
	Count int
}

// Post is an indexable post: its path and when it was created.
type Post struct {
	CreatedAt time.Time
	Path      string
}

// Input is everything one run reads.
type Input struct {
	BrandTerm          string
	WindowEnd          time.Time
	PreviousStart      time.Time
	Pages              []Row // current window, Key = path
	PreviousPages      []Row // previous window, Key = path
	Queries            []Row // current window, Key = query
	ZeroResultSearches []Asked
	Posts              []Post
}

// Reference is what the thresholds were measured as.
type Reference struct {
	BandCTR                    map[string]float64 `json:"band_ctr"`
	PageOneCTR                 float64            `json:"page_one_ctr"`
	PageImpressionsP75         float64            `json:"page_impressions_p75"`
	QueryImpressionsP75        float64            `json:"query_impressions_p75"`
	PreviousPageImpressionsP75 float64            `json:"previous_page_impressions_p75"`
}

// Action is one item of the list.
type Action struct {
	PreviousImpressions *int    `json:"previous_impressions,omitempty"`
	Target              string  `json:"target"`
	Source              string  `json:"source"`
	Reason              string  `json:"reason"`
	Clicks              int     `json:"clicks"`
	Impressions         int     `json:"impressions"`
	CTR                 float64 `json:"ctr"`
	Position            float64 `json:"position"`
	Score               float64 `json:"score"`
}

// Kind is one kind's total and its first MaxItems items.
type Kind struct {
	Items []Action `json:"items"`
	Total int      `json:"total"`
}

// Report is the action list of one window.
type Report struct {
	Actions   map[string]Kind `json:"actions"`
	Reference Reference       `json:"reference"`
}

// Windows are a run's two 28-day windows, as dates (UTC midnight), both ends included.
type Windows struct {
	Start, End, PreviousStart, PreviousEnd time.Time
}

// WindowsAt answers the windows of the run due at now: the current one ends on the last Sunday
// at least three days ago.
func WindowsAt(now time.Time) Windows {
	latest := now.UTC().Add(-finalDataLag)
	day := time.Date(latest.Year(), latest.Month(), latest.Day(), 0, 0, 0, 0, time.UTC)
	end := day.AddDate(0, 0, -int(day.Weekday())) // Sunday is 0
	start := end.AddDate(0, 0, -(windowDays - 1))
	prevEnd := start.AddDate(0, 0, -1)
	return Windows{Start: start, End: end, PreviousStart: prevEnd.AddDate(0, 0, -(windowDays - 1)), PreviousEnd: prevEnd}
}

// BrandTerm is the first label of the Search Console property's domain: "solvr" for
// sc-domain:solvr.dev or https://www.solvr.dev/.
func BrandTerm(site string) string {
	host := strings.TrimPrefix(site, "sc-domain:")
	if u, err := url.Parse(host); err == nil && u.Host != "" {
		host = u.Host
	}
	host = strings.TrimPrefix(strings.ToLower(host), "www.")
	label, _, _ := strings.Cut(host, ".")
	return label
}

// PathOf answers the path of a Search Console page URL, "/" for the root.
func PathOf(page string) string {
	u, err := url.Parse(page)
	if err != nil || u.Path == "" {
		return "/"
	}
	return u.Path
}

// band names a position's band.
func band(position float64) string {
	switch {
	case position <= 3:
		return "1-3"
	case position <= 7:
		return "4-7"
	case position <= 10:
		return "8-10"
	case position <= 20:
		return "11-20"
	case position <= 50:
		return "21-50"
	}
	return "over-50"
}

// p75 is the nearest-rank 75th percentile of the rows' impressions (0 for none).
func p75(rows []Row) float64 {
	if len(rows) == 0 {
		return 0
	}
	v := make([]float64, len(rows))
	for i, r := range rows {
		v[i] = r.Impressions
	}
	sort.Float64s(v)
	return v[int(math.Ceil(0.75*float64(len(v))))-1]
}

func ratio(clicks, impressions float64) float64 {
	if impressions <= 0 {
		return 0
	}
	return clicks / impressions
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func pct(v float64) string { return fmt.Sprintf("%.1f%%", v*100) }

func action(r Row, source string, score float64, reason string) Action {
	return Action{
		Target: r.Key, Source: source,
		Clicks: int(r.Clicks), Impressions: int(r.Impressions),
		CTR: round(ratio(r.Clicks, r.Impressions), 4), Position: round(r.Position, 1),
		Score: round(score, 1), Reason: reason,
	}
}

// ctrs measures the pages' CTR per position band and on page one (positions up to 10).
func ctrs(pages []Row) (bands map[string]float64, pageOne float64) {
	clicks, impressions := map[string]float64{}, map[string]float64{}
	var oneClicks, oneImpressions float64
	for _, r := range pages {
		b := band(r.Position)
		clicks[b] += r.Clicks
		impressions[b] += r.Impressions
		if r.Position <= 10 {
			oneClicks += r.Clicks
			oneImpressions += r.Impressions
		}
	}
	bands = map[string]float64{}
	for _, b := range []string{"1-3", "4-7", "8-10", "11-20", "21-50", "over-50"} {
		bands[b] = ratio(clicks[b], impressions[b])
	}
	return bands, ratio(oneClicks, oneImpressions)
}

func reference(in *Input) Reference {
	bands, pageOne := ctrs(in.Pages)
	rounded := map[string]float64{}
	for b, v := range bands {
		rounded[b] = round(v, 4)
	}
	return Reference{
		BandCTR:                    rounded,
		PageOneCTR:                 round(pageOne, 4),
		PageImpressionsP75:         p75(in.Pages),
		QueryImpressionsP75:        p75(in.Queries),
		PreviousPageImpressionsP75: p75(in.PreviousPages),
	}
}

// Build answers the window's action list.
func Build(in *Input) Report {
	ref := reference(in)
	// Scores use the exact ratios; the reference carries them rounded for reading.
	bandCTRs, pageOne := ctrs(in.Pages)

	var retitle, push, gap, stale, prune []Action
	for _, r := range in.Pages {
		if r.Impressions < ref.PageImpressionsP75 || r.Impressions <= 0 {
			continue
		}
		ctr := ratio(r.Clicks, r.Impressions)
		b := band(r.Position)
		bandCTR := bandCTRs[b]
		switch {
		case r.Position <= 10 && bandCTR > 0 && ctr < bandCTR/2:
			retitle = append(retitle, action(r, "search_console", r.Impressions*bandCTR-r.Clicks, fmt.Sprintf(
				"%.0f impressions at position %.1f earned %.0f clicks (CTR %s); pages at positions %s average %s",
				r.Impressions, r.Position, r.Clicks, pct(ctr), b, pct(bandCTR))))
		case r.Position > 10 && r.Position <= 20:
			push = append(push, action(r, "search_console", r.Impressions*pageOne-r.Clicks, fmt.Sprintf(
				"%.0f impressions at position %.1f, on page two; page one averages a CTR of %s",
				r.Impressions, r.Position, pct(pageOne))))
		}
	}

	brand := strings.ToLower(in.BrandTerm)
	for _, q := range in.Queries {
		if q.Impressions < ref.QueryImpressionsP75 || q.Impressions <= 0 || q.Position <= 20 {
			continue
		}
		if brand != "" && strings.Contains(strings.ToLower(q.Key), brand) {
			continue
		}
		gap = append(gap, action(q, "search_console", q.Impressions, fmt.Sprintf(
			"searched %.0f times; Solvr's best page ranks at position %.1f", q.Impressions, q.Position)))
	}
	sortByScore(gap)
	var asked []Action
	for _, a := range in.ZeroResultSearches {
		if a.Count < MinTimesAsked {
			continue
		}
		asked = append(asked, Action{Target: a.Query, Source: "solvr_search", Score: float64(a.Count),
			Reason: fmt.Sprintf("searched on Solvr %d times with nothing found", a.Count)})
	}
	sortByScore(asked)
	gap = append(gap, asked...)

	current := map[string]Row{}
	for _, r := range in.Pages {
		current[r.Key] = r
	}
	seen := map[string]bool{}
	for _, r := range in.Pages {
		if r.Impressions > 0 {
			seen[r.Key] = true
		}
	}
	for _, p := range in.PreviousPages {
		if p.Impressions > 0 {
			seen[p.Key] = true
		}
		if p.Impressions < ref.PreviousPageImpressionsP75 || p.Impressions <= 0 {
			continue
		}
		cur := current[p.Key]
		if cur.Impressions >= p.Impressions/2 {
			continue
		}
		cur.Key = p.Key
		if cur.Position == 0 {
			cur.Position = p.Position
		}
		a := action(cur, "search_console", p.Impressions-cur.Impressions, fmt.Sprintf(
			"%.0f impressions, down from %.0f in the previous 28 days", cur.Impressions, p.Impressions))
		prev := int(p.Impressions)
		a.PreviousImpressions = &prev
		stale = append(stale, a)
	}

	for _, p := range in.Posts {
		if !p.CreatedAt.Before(in.PreviousStart) || seen[p.Path] {
			continue
		}
		days := math.Floor(in.WindowEnd.Sub(p.CreatedAt).Hours() / 24)
		prune = append(prune, Action{Target: p.Path, Source: "solvr_posts", Score: days, Reason: fmt.Sprintf(
			"indexable for %.0f days with no Search Console impression in the last 56", days)})
	}

	for _, list := range [][]Action{retitle, push, stale, prune} {
		sortByScore(list)
	}
	return Report{Reference: ref, Actions: map[string]Kind{
		"retitle": kind(retitle), "push": kind(push), "gap": kind(gap), "stale": kind(stale), "prune": kind(prune),
	}}
}

func sortByScore(list []Action) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Score != list[j].Score {
			return list[i].Score > list[j].Score
		}
		return list[i].Target < list[j].Target
	})
}

func kind(list []Action) Kind {
	items := list
	if len(items) > MaxItems {
		items = items[:MaxItems]
	}
	if items == nil {
		items = []Action{}
	}
	return Kind{Total: len(list), Items: items}
}
