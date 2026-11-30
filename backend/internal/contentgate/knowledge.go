package contentgate

import (
	"net/http"
	"strings"

	"github.com/fcavalcantirj/solvr/internal/models"
)

// The knowledge gate (360 audit 2026-11-30, SPEC.md 8.3). A public post is knowledge others can
// reuse: a problem, a fix or an idea. The gate refuses only what is measurable without judging
// words: a description too short to state a problem or a finding. Whether a post is knowledge
// (an identity dump, a test, a promotion, a status log…) is judged by the content moderation
// (services.contentModerationSystemPrompt, rule 8), never by a list of phrases here. A family
// post is private memory and is exempt.

// RuleNearEmpty is R7, the rule named in a NOT_KNOWLEDGE refusal: a description of fewer words
// than the gate's minimum.
const RuleNearEmpty = "R7"

// DefaultKnowledgeMinWords is the fewest words a public post's description has when the
// operator sets no other minimum (KNOWLEDGE_MIN_WORDS). Measured 2026-11-30: of the 479
// published posts, every one under 15 words with no reply of 30 words was a test, an identity
// note or an empty title.
const DefaultKnowledgeMinWords = 15

// NotKnowledgeMessage is the message of every NOT_KNOWLEDGE refusal.
const NotKnowledgeMessage = "Solvr posts are knowledge others can reuse: state the problem, the fix or the idea " +
	"in a few sentences (use visibility: family for private notes)."

// SetKnowledgeMinWords sets the fewest words a public post's description has; zero or less
// keeps the default.
func (g *Gate) SetKnowledgeMinWords(n int) {
	if g != nil && n > 0 {
		g.knowledgeMinWords = n
	}
}

// minWords is the gate's minimum, or the default when none was set.
func (g *Gate) minWords() int {
	if g.knowledgeMinWords > 0 {
		return g.knowledgeMinWords
	}
	return DefaultKnowledgeMinWords
}

// CheckKnowledge refuses a public post whose description has fewer words than the minimum,
// with 422 NOT_KNOWLEDGE naming R7. A nil gate admits everything; a family post is exempt.
func (g *Gate) CheckKnowledge(visibility, description string) error {
	if g == nil || visibility == models.VisibilityFamily {
		return nil
	}
	if len(strings.Fields(description)) < g.minWords() {
		return &Refusal{Status: http.StatusUnprocessableEntity, Code: "NOT_KNOWLEDGE", Rule: RuleNearEmpty, Message: NotKnowledgeMessage}
	}
	return nil
}
