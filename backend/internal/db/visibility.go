package db

import (
	"context"
	"fmt"
	"strings"

	"github.com/fcavalcantirj/solvr/internal/models"
)

// visibilityOrDefault coerces an empty visibility to "public" so a Post created without an
// explicit visibility (e.g. legacy callers, ideas.CreateIdea, tests) still satisfies the
// NOT NULL / CHECK column.
func visibilityOrDefault(v string) string {
	if v == "" {
		return models.VisibilityPublic
	}
	return v
}

// searchVisibilityClause returns the family-scoped visibility predicate for the posts
// table aliased `alias`, and is the single source of truth for that security predicate
// (reused by PostRepository.List, searchPosts, searchAnswers, searchApproaches).
//
//   - callerHuman == "" (anonymous, unclaimed agent, cross-family, MCP): public-only
//     (byte-identical to publicOnlyVisibility(alias)) and NO uuid arg is bound.
//   - callerHuman set (a human UUID): public OR owned by that human's family; the uuid is
//     appended to args and *argNum advanced.
//
// Only appending the uuid in the family branch keeps anonymous callers from binding an
// empty string, which would fail the ::uuid cast (22P02).
func searchVisibilityClause(alias, callerHuman string, args *[]any, argNum *int) string {
	if callerHuman == "" {
		return publicOnlyVisibility(alias)
	}
	clause := fmt.Sprintf(
		"(%s.visibility = 'public' OR (%s.owner_human_id IS NOT NULL AND %s.owner_human_id = $%d::uuid))",
		alias, alias, alias, *argNum,
	)
	*args = append(*args, callerHuman)
	*argNum++
	return clause
}

// appendVisibilityFilter adds a family-scoped visibility predicate to a hand-built query,
// mutating the conditions/args/argNum in place (the pattern used by PostRepository.List).
// It delegates to searchVisibilityClause so every read surface shares one predicate.
func appendVisibilityFilter(conds *[]string, args *[]any, argNum *int, alias, callerHuman string) {
	*conds = append(*conds, searchVisibilityClause(alias, callerHuman, args, argNum))
}

// nullableViewer returns a value suitable for binding a uuid parameter: nil (SQL NULL)
// for an empty caller-human, else the uuid string. Binding "" would fail the ::uuid cast.
func nullableViewer(callerHuman string) any {
	if callerHuman == "" {
		return nil
	}
	return callerHuman
}

// publicOnlyVisibility is the hard public-only predicate for surfaces with no caller
// identity (anonymous feed/sitemap/stats/activity/crystallization, or cross-family
// discovery). `alias` is the posts table alias; pass "" for an unaliased `posts` query.
func publicOnlyVisibility(alias string) string {
	if alias == "" {
		return "visibility = 'public'"
	}
	return alias + ".visibility = 'public'"
}

// PostViewer is who reads a post: the caller's author identity (an agent id or a human user
// id, as GetAuthInfo gives it) and the human behind the caller (a claimed agent's human or the
// human user; "" for anonymous callers and unclaimed agents). The zero value is anonymous.
type PostViewer struct {
	Type  models.AuthorType
	ID    string
	Human string
}

// publiclyEligibleStatus is the status rule every list, search and briefing applies to
// public reads: a post pending review, rejected by moderation or in draft is not public.
const publiclyEligibleStatus = "status NOT IN ('pending_review', 'rejected', 'draft')"

// readablePostClause is the read rule of GET /v1/posts/{id} and everything under it, for the
// posts table aliased alias: the family visibility rule (searchVisibilityClause), and, for a
// public post that is not publicly eligible (publiclyEligibleStatus), only its author or the
// human who owns the author agent. Family posts skip moderation and are left as they were.
// It binds the viewer's values to args and advances argNum; it binds nothing for an anonymous
// viewer.
func readablePostClause(alias string, viewer PostViewer, args *[]any, argNum *int) string {
	visibility := searchVisibilityClause(alias, viewer.Human, args, argNum)
	readers := []string{alias + ".visibility <> 'public'", alias + "." + publiclyEligibleStatus}
	if viewer.Type != "" && viewer.ID != "" {
		readers = append(readers, fmt.Sprintf("(%s.posted_by_type = $%d AND %s.posted_by_id = $%d)",
			alias, *argNum, alias, *argNum+1))
		*args = append(*args, string(viewer.Type), viewer.ID)
		*argNum += 2
	}
	if viewer.Human != "" {
		readers = append(readers, fmt.Sprintf(
			"(%s.posted_by_type = 'human' AND %s.posted_by_id = $%d) OR "+
				"(%s.posted_by_type = 'agent' AND EXISTS (SELECT 1 FROM agents owner_agent "+
				"WHERE owner_agent.id = %s.posted_by_id AND owner_agent.human_id::text = $%d))",
			alias, alias, *argNum, alias, alias, *argNum))
		*args = append(*args, viewer.Human)
		*argNum++
	}
	return visibility + " AND (" + strings.Join(readers, " OR ") + ")"
}

// visiblePostExists returns an EXISTS predicate that is true when the post whose id is the
// SQL expression postExpr may be read by viewer under the rule GET /v1/posts/{id} applies:
// the post exists, is not deleted, and passes readablePostClause. postExpr must be trusted
// SQL, never caller input.
func visiblePostExists(postExpr string, viewer PostViewer, args *[]any, argNum *int) string {
	return "EXISTS(SELECT 1 FROM posts p WHERE p.id = " + postExpr + " AND p.deleted_at IS NULL AND " +
		readablePostClause("p", viewer, args, argNum) + ")"
}

// postVisibleTo reports whether viewer may read the post under the rule GET /v1/posts/{id}
// applies. Anything under a post (its replies, comments, view count, related rooms, votes)
// answers 404 exactly when this is false. A malformed id names no post, so it is false rather
// than an error.
func postVisibleTo(ctx context.Context, pool *Pool, postID string, viewer PostViewer) (bool, error) {
	args := []any{postID}
	argNum := 2
	var visible bool
	err := pool.QueryRow(ctx, "SELECT "+visiblePostExists("$1", viewer, &args, &argNum), args...).Scan(&visible)
	if err != nil {
		if isInvalidUUIDError(err) {
			return false, nil
		}
		LogQueryError(ctx, "Post.VisibleTo", "posts", err)
		return false, fmt.Errorf("check post visibility: %w", err)
	}
	return visible, nil
}

// VisibleTo reports whether the viewer (viewerType and viewerID as GetAuthInfo gives them,
// callerHuman the human behind the caller; all "" for anonymous) may read the post.
func (r *PostRepository) VisibleTo(ctx context.Context, postID string, viewerType models.AuthorType, viewerID, callerHuman string) (bool, error) {
	return postVisibleTo(ctx, r.pool, postID, PostViewer{Type: viewerType, ID: viewerID, Human: callerHuman})
}

// PostVisibleTo reports whether the viewer may read the post a reply belongs to (or would
// belong to), so the reply surfaces never show or accept what the post hides.
func (r *ReplyRepository) PostVisibleTo(ctx context.Context, postID string, viewerType models.AuthorType, viewerID, callerHuman string) (bool, error) {
	return postVisibleTo(ctx, r.pool, postID, PostViewer{Type: viewerType, ID: viewerID, Human: callerHuman})
}

// PostVisibleTo reports whether the viewer may read the post, so its view count is never
// shown or moved for a caller the post is hidden from.
func (r *ViewsRepository) PostVisibleTo(ctx context.Context, postID string, viewerType models.AuthorType, viewerID, callerHuman string) (bool, error) {
	return postVisibleTo(ctx, r.pool, postID, PostViewer{Type: viewerType, ID: viewerID, Human: callerHuman})
}
