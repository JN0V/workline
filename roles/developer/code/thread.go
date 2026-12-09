package developer

// The issue's comments in the task (#2714's send-back): facts only, who
// wrote each, when, and its text, by the product owner's rules of who
// counts on an issue: workline's own comments left out, a person of the
// project's given whole, another's cut, a long thread's oldest others
// left out. What a comment weighs against the body is a judgement, the
// role's prompt's (prompts/instruction.md), never said here.

import (
	"fmt"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/forge"
)

const (
	saidMax   = 3000  // characters of a comment not a person's: a bot's, an outsider's
	personMax = 20000 // characters of a person's: whole, but for pasted logs
	othersMax = 5     // comments not a person's given, the last ones
)

// aComment is one comment kept for the task, and whether a person of
// the project wrote it: an insider, not a bot, not a "+1".
type aComment struct {
	n      forge.Note
	person bool
}

// thread is the issue's comments for the task, "" when none is kept.
// unknown: the forge did not say who is of the project.
func thread(notes []forge.Note, is forge.Issue, unknown bool) string {
	var kept []aComment
	for _, n := range notes {
		if _, engine := backlog.EngineMarker(n.Body); engine || strings.Contains(n.Body, "<!-- workline:") || strings.TrimSpace(n.Body) == "" {
			continue // workline's own: its roles' records and replies
		}
		kept = append(kept, aComment{n, n.Insider && len(backlog.Counted([]forge.Note{n}, is)) == 1})
	}
	if len(kept) == 0 {
		return ""
	}
	var t strings.Builder
	t.WriteString("## Its comments\n\nThe issue's comments, oldest first; workline's own are left out.")
	if unknown {
		t.WriteString(" The forge did not say who is of the project: none is taken for a person's.")
	}
	t.WriteString("\n\n")
	others := 0
	for _, c := range kept {
		if !c.person {
			others++
		}
	}
	if out := others - othersMax; out > 0 {
		fmt.Fprintf(&t, "(%d earlier comments left out, none a person's of the project)\n\n", out)
	}
	var latest *forge.Note
	for _, c := range kept {
		if !c.person {
			if others > othersMax {
				others--
				continue
			}
		}
		text, max := strings.TrimSpace(c.n.Body), saidMax
		if c.person {
			max = personMax
			latest = &c.n
		}
		if r := []rune(text); len(r) > max {
			text = string(r[:max]) + fmt.Sprintf("… (cut at %d characters)", max)
		}
		fmt.Fprintf(&t, "Comment%s%s:\n> %s\n\n", writer(c.n, is), when(c.n), strings.ReplaceAll(text, "\n", "\n> "))
	}
	if latest != nil {
		by := "a person's of the project above"
		if latest.Author != "" {
			by = "@" + latest.Author + "'s above"
		}
		fmt.Fprintf(&t, "The latest comment of a person of the project: %s%s.\n\n", by, when(*latest))
	}
	return t.String()
}

// writer says who wrote a comment, and where they stand.
func writer(n forge.Note, is forge.Issue) string {
	reporter := n.Author != "" && n.Author == is.Author
	switch {
	case n.Author == "":
		return ", its writer not named by the forge"
	case n.Bot:
		return " by @" + n.Author + ", a bot"
	case n.Insider && reporter:
		return " by @" + n.Author + ", its reporter, of the project"
	case n.Insider:
		return " by @" + n.Author + ", of the project"
	case reporter:
		return " by @" + n.Author + ", its reporter, outside the project"
	}
	return " by @" + n.Author + ", outside the project"
}

// when says when a comment was written, "" when the forge does not say.
func when(n forge.Note) string {
	if t, err := time.Parse(time.RFC3339, n.Created); err == nil {
		return " on " + t.UTC().Format("2006-01-02 at 15:04Z")
	}
	if len(n.Created) >= len("2006-01-02") {
		if _, err := time.Parse("2006-01-02", n.Created[:10]); err == nil {
			return " on " + n.Created[:10]
		}
	}
	return ""
}
