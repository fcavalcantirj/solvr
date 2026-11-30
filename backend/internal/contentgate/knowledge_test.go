package contentgate

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

// The knowledge gate refuses a public post whose description is too short to state a problem
// or a finding (SPEC.md 8.3). It judges no words: whether a post is knowledge is the content
// moderation's rule 8.

func words(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }

func TestGate_CheckKnowledgeRefusesANearEmptyPublicPost(t *testing.T) {
	g := New(&fakeStore{})
	err := g.CheckKnowledge("public", words(DefaultKnowledgeMinWords-1))
	var r *Refusal
	if !errors.As(err, &r) {
		t.Fatalf("error = %v, want a *Refusal", err)
	}
	if r.Status != http.StatusUnprocessableEntity || r.Code != "NOT_KNOWLEDGE" || r.Rule != RuleNearEmpty {
		t.Fatalf("refusal = %+v", r)
	}
	if r.Message != NotKnowledgeMessage || r.Details()["rule"] != RuleNearEmpty {
		t.Fatalf("message/details = %q %v", r.Message, r.Details())
	}
	// Words are split on any whitespace; the default visibility is public.
	if err := g.CheckKnowledge("", words(DefaultKnowledgeMinWords-1)+"\n\tword"); err != nil {
		t.Fatalf("%d words split on any whitespace were refused: %v", DefaultKnowledgeMinWords, err)
	}
	if err := g.CheckKnowledge("", words(3)); err == nil {
		t.Fatal("a default-visibility near-empty post must be refused")
	}
}

func TestGate_CheckKnowledgeJudgesNoTitleOrTag(t *testing.T) {
	// Titles that read like tests or identity notes pass when the body states something: the
	// gate measures length only, the moderation judges meaning.
	g := New(&fakeStore{})
	if err := g.CheckKnowledge("public", words(DefaultKnowledgeMinWords)); err != nil {
		t.Fatalf("a %d-word body was refused: %v", DefaultKnowledgeMinWords, err)
	}
}

func TestGate_CheckKnowledgeExemptsFamilyAndNilGate(t *testing.T) {
	g := New(&fakeStore{})
	if err := g.CheckKnowledge("family", "short"); err != nil {
		t.Fatalf("a family post was refused: %v", err)
	}
	var nilGate *Gate
	if err := nilGate.CheckKnowledge("public", "x"); err != nil {
		t.Fatalf("a nil gate must admit: %v", err)
	}
	nilGate.SetKnowledgeMinWords(40) // must not panic
}

func TestGate_SetKnowledgeMinWords(t *testing.T) {
	g := New(&fakeStore{})
	g.SetKnowledgeMinWords(30)
	if err := g.CheckKnowledge("public", words(29)); err == nil {
		t.Fatal("29 words under a minimum of 30 must be refused")
	}
	if err := g.CheckKnowledge("public", words(30)); err != nil {
		t.Fatalf("30 words under a minimum of 30 were refused: %v", err)
	}
	for _, n := range []int{0, -5} {
		g := New(&fakeStore{})
		g.SetKnowledgeMinWords(n)
		if err := g.CheckKnowledge("public", words(DefaultKnowledgeMinWords)); err != nil {
			t.Fatalf("minimum %d must keep the default: %v", n, err)
		}
	}
}
