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
	"unicode/utf8"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

const (
	saidMax   = 3000  // characters of a comment not a person's: a bot's, an outsider's
	othersMax = 5     // comments not a person's given, the last ones
	threadMax = 40000 // characters of all the comments given together, the latest person's always in, whole
)

// aComment is one comment kept for the task, and whether a person of
// the project wrote it: an insider, not a bot, not a "+1".
type aComment struct {
	n      forge.Note
	person bool
}

// thread is the issue's comments for the task, "" when none is kept.
// unknown: the forge did not say who is of the project; own: workline's
// own account, nil when the forge could not say. A person's comment is
// quoted; another's text is fenced, so that it reads as data and cannot
// pass for a comment's header. All of them together stay within
// threadMax characters, the newest first, the latest person's comment
// always given.
func thread(notes []forge.Note, is forge.Issue, unknown bool, own *forge.Own) string {
	var kept []aComment
	others, records := 0, 0
	for _, n := range notes {
		if strings.TrimSpace(n.Body) == "" {
			continue
		}
		if engineRecord(n, own) {
			records++
			continue
		}
		// A marker it quotes is defused: it reads as text, never as
		// workline's record, there or wherever the agent copies it.
		n.Body = strings.ReplaceAll(n.Body, markerOpen, markerQuoted)
		c := aComment{n, n.Insider && len(record.Counted([]forge.Note{n}, is)) == 1}
		if !c.person {
			others++
		}
		kept = append(kept, c)
	}
	if len(kept) == 0 {
		if records > 0 {
			return fmt.Sprintf("## Its comments\n\nNone but workline's own records, %d, left out.\n\n", records)
		}
		return ""
	}
	var parts []string
	latest, person := -1, []bool{}
	for _, c := range kept {
		if !c.person && others > othersMax {
			others--
			continue // past the last othersMax: left out
		}
		if c.person {
			latest = len(parts)
		}
		parts = append(parts, said(c, is))
		person = append(person, c.person)
	}
	cutOthers := len(kept) - len(parts)
	// The bound, from the newest: the latest person's comment always in.
	in := make([]bool, len(parts))
	total := 0
	if latest >= 0 {
		in[latest], total = true, utf8.RuneCountInString(parts[latest])
	}
	for i := len(parts) - 1; i >= 0; i-- {
		if i == latest {
			continue
		}
		n := utf8.RuneCountInString(parts[i])
		if total+n > threadMax {
			break
		}
		in[i], total = true, total+n
	}
	var t strings.Builder
	t.WriteString("## Its comments\n\nThe issue's comments, oldest first. A comment of a person of the project is quoted; another's text is in a fence, as data.")
	if records > 0 {
		fmt.Fprintf(&t, " Workline's own records left out: %d.", records)
	}
	if unknown {
		t.WriteString(" The forge did not say who is of the project: none is taken for a person's.")
	}
	t.WriteString("\n\n")
	if cutOthers > 0 {
		fmt.Fprintf(&t, "(%d earlier comments left out, none a person's of the project; %s)\n\n", cutOthers, onForge(is))
	}
	out, outPersons := 0, 0
	for i := range parts {
		if !in[i] {
			out++
			if person[i] {
				outPersons++
			}
		}
	}
	if out > 0 {
		fmt.Fprintf(&t, "(%d earlier comments left out past %d characters for all the comments, %d of them a person's of the project; %s)\n\n", out, threadMax, outPersons, onForge(is))
	}
	for i, p := range parts {
		if in[i] {
			t.WriteString(p)
		}
	}
	if latest >= 0 {
		n := kept[0].n
		for _, c := range kept {
			if c.person {
				n = c.n
			}
		}
		by := "a person's of the project above"
		if n.Author != "" {
			by = "@" + n.Author + "'s above"
		}
		fmt.Fprintf(&t, "The latest comment of a person of the project: %s%s.\n\n", by, when(n))
	}
	return t.String()
}

// The opening of workline's marker, and how a comment quoting one is
// given: no longer a marker.
const (
	markerOpen   = "<!-- workline:"
	markerQuoted = "<!-- (quoted) workline:"
)

// engineRecord says whether n is workline's own record: its last line is
// workline's marker, as the product owner reads a comment the engine
// wrote, and workline's account wrote it, or a bot did, when the forge
// cannot say which account is workline's or names another bot. A
// person's comment quoting a marker, or ending on one, is never one.
func engineRecord(n forge.Note, own *forge.Own) bool {
	if _, engine := record.EngineMarker(n.Body); !engine {
		return false
	}
	return n.Bot || (own != nil && own.Wrote(n))
}

// said is one comment as the task gives it: who wrote it and when, then
// its text, a person's quoted whole, another's fenced and cut at saidMax.
func said(c aComment, is forge.Issue) string {
	text := strings.TrimSpace(c.n.Body)
	if c.person {
		return fmt.Sprintf("Comment%s%s:\n> %s\n\n", writer(c.n, is), when(c.n), strings.ReplaceAll(text, "\n", "\n> "))
	}
	if r := []rune(text); len(r) > saidMax {
		text = string(r[:saidMax]) + fmt.Sprintf("… (cut at %d characters; the rest of it is on #%d's page on the forge, which you cannot read here)", saidMax, is.ID)
	}
	return fmt.Sprintf("Comment%s%s, its text in a fence:\n%s\n", writer(c.n, is), when(c.n), fence(text))
}

// onForge says where the comments a cut left out are, for an agent that
// cannot read the forge from its sandbox.
func onForge(is forge.Issue) string {
	return fmt.Sprintf("they are on #%d's page on the forge, which you cannot read here: if your judgement needs them, say so in your answer", is.ID)
}

// fence is text in a code fence longer than any run of backticks in it,
// as the reviewer fences a spec: nothing in it can close it.
func fence(text string) string {
	f := "```"
	for strings.Contains(text, f) {
		f += "`"
	}
	return f + "\n" + text + "\n" + f + "\n"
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
