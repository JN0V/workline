package acts

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// RoundsMax is how many times an issue's reporter is written to — asked, or
// proposed a refined text — before a person takes it: acts.ask.rounds,
// three when it is not set (ADR-0021).
func RoundsMax(settings map[string]record.Setting) int {
	if n := settings["ask"].Rounds; n > 0 {
		return n
	}
	return 3
}

// ByPerson says whether a person opened an issue: not through Openings
// (no key of a finding or an import on a line of its own in its body, as
// Openings writes it — one quoted or inside a sentence is a person's text)
// and not by a bot — a GitHub app's `[bot]` login, a GitLab project or
// group bot. A person's new issue is read before an import's catch-up
// (ADR-0018, amended).
func ByPerson(is forge.Issue) bool {
	return !openedKey.MatchString(is.Body) && !record.Bot(is.Author)
}

// Outsider says whether an issue is its reporter's, someone without
// write access (ADR-0018): neither a person of the project's nor a bot's
// — the project's, nobody there to ask (#429), a split's children and a
// role's findings the line's own App opened among them. A role's marker
// counts only with a bot as its author, as a person's description reads
// (plain.go): anyone may type it in an issue. GitHub Actions' own bot
// counts only with that marker, a role's finding opened through the one
// way (ADR-0018): a workflow may open an issue holding an outsider's text.
func Outsider(is forge.Issue) bool {
	if is.Insider || !record.Bot(is.Author) {
		return !is.Insider
	}
	return is.Author == actionsBot && record.OpenedBy(is.Body) == ""
}

// AgreeWord is the reply that agrees to a text proposed to a reporter: its
// first line, case, spaces and a final "." or "!" aside (ADR-0021).
const AgreeWord = "agreed"

// actionsBot is the bot a GitHub workflow's own token writes as.
const actionsBot = "github-actions[bot]"

var openedKey = regexp.MustCompile(`(?m)^<!-- workline:(import|issue|opened-by)=[^\n]*-->[ \t\r]*$`)

// Exchange is the conversation with an issue's reporter, read from its
// comments: the engine's asks and proposals, in order, and whether a
// person wrote after the last one.
type Exchange struct {
	Rounds   int      // the engine's comments to the reporter
	Answered bool     // a person's comment after the last of them
	Asked    []string // each one's text, its marker left out
}

// ReadExchange reads the conversation with an issue's reporter.
func ReadExchange(comments []string, role string) Exchange {
	var e Exchange
	for _, c := range comments {
		_, engine := record.EngineMarker(c)
		switch {
		case record.Round(c, role):
			e.Rounds++
			e.Answered = false
			e.Asked = append(e.Asked, askedIn(c))
		case !engine:
			e.Answered = true
		}
	}
	return e
}

// The leads the engine writes before the questions: an ask's (Ask), and a
// proposal's paragraph of what it still needs (ProposalComment).
var askLead = regexp.MustCompile(`(?is)^.*?to refine this issue(?:, still)?: `)

const needsLead = "**What it still needs:** "

// askedIn is the questions an engine comment asked, its lead and marker
// left out: in a proposal, only what it still needs.
func askedIn(comment string) string {
	c := strings.TrimSpace(record.EngineMarkerPattern.ReplaceAllString(comment, ""))
	if _, rest, ok := strings.Cut(c, needsLead); ok {
		line, _, _ := strings.Cut(rest, "\n\n")
		return line
	}
	if strings.Contains(comment, "/proposal=") {
		return "" // a proposal that needed nothing asked nothing
	}
	return askLead.ReplaceAllString(c, "")
}

// conversation checks an ask, or a refine proposed to an outsider, against
// the conversation so far: never twice without an answer, never the same
// question twice; it sets the round the comment would be. A question
// asked before is left out, the rest of the act kept (left): an ask with
// no question left is dropped, a refine keeps its drafts.
func conversation(role string, comments []string, c *record.Proposal) (rule, why string, left []string) {
	e := ReadExchange(comments, role)
	if e.Rounds > 0 && !e.Answered {
		if c.Do == "ask" {
			return "already-asked", "its reporter was asked and has not answered since: an issue is asked again only after an answer", nil
		}
		return "already-proposed", "its reporter was proposed a text, or asked, and has not answered since: nothing more is written before an answer", nil
	}
	// The same question, whole: the leads the engine wrote are not in
	// e.Asked (ReadExchange).
	var asked []string
	for _, a := range e.Asked {
		asked = append(asked, questions(a)...)
	}
	kept, left := withoutAsked(c.Questions, asked)
	if len(left) > 0 && c.Do == "ask" && len(questions(kept)) == 0 {
		return "asked-before", fmt.Sprintf("%q was asked before: a question is never asked twice", left[0]), left
	}
	c.Questions = kept
	c.Round = e.Rounds + 1
	return "", "", left
}

// withoutAsked is a text of questions with those asked before left out,
// each from where it starts — its sentence or its list item — to its
// "?"; what comes before it stays. No question left, nothing is. left
// are the questions taken out, as written.
func withoutAsked(text string, asked []string) (kept string, left []string) {
	var b strings.Builder
	for _, part := range strings.SplitAfter(text, "?") {
		start, q := question(part)
		if q == "" || !slices.Contains(asked, q) {
			b.WriteString(part)
			continue
		}
		b.WriteString(part[:start])
		left = append(left, bullet.ReplaceAllString(record.Squeeze(part[start:]), ""))
	}
	if len(left) == 0 {
		return text, nil
	}
	if kept = strings.TrimSpace(b.String()); len(questions(kept)) == 0 {
		kept = ""
	}
	return kept, left
}

// leftOut says, in plain words, the questions a refine or an ask was
// written without.
func leftOut(left []string) string {
	quoted := make([]string, len(left))
	for i, q := range left {
		quoted[i] = `"` + q + `"`
	}
	if len(left) == 1 {
		return fmt.Sprintf("The question %s was asked before, so it was left out; the rest was kept.", quoted[0])
	}
	return fmt.Sprintf("The questions %s were asked before, so they were left out; the rest was kept.", record.And(quoted))
}

// sentenceEnd is where a sentence ends before a question, spaces as
// written.
var sentenceEnd = regexp.MustCompile(`[.!]\s+(?:[-*•]\s+|\d+[.)]\s+)?\p{Lu}`)

// listItem starts a list's item on a line of its own, a sentence of its
// own: an option of one question ("- the CLI or") starts in lower case.
var listItem = regexp.MustCompile(`\n\s*(?:[-*•]|\d+[.)])\s+\p{Lu}`)

// bullet is a list's bullet or number before a question.
var bullet = regexp.MustCompile(`^\s*(?:[-*•]|\d+[.)])\s+`)

// questions cuts a text into its questions, each squeezed and lowercased,
// to tell one asked before.
func questions(text string) []string {
	var out []string
	for _, part := range strings.SplitAfter(text, "?") {
		if _, q := question(part); q != "" {
			out = append(out, q)
		}
	}
	return out
}

// question is where the question a part of a text ends with starts, and
// that question squeezed and lowercased; "" when the part ends with none.
func question(part string) (start int, q string) {
	if !strings.HasSuffix(part, "?") {
		return 0, ""
	}
	// A list's item on a line of its own is a question of its own.
	if m := listItem.FindAllStringIndex(part, -1); len(m) > 0 {
		start = m[len(m)-1][0]
	}
	// The question alone, not the sentence before it: a sentence ends at a
	// "." or "!", spaces, then a capital — perhaps after a bullet —, not at
	// a file's or a version's dot, nor at "e.g.".
	if m := sentenceEnd.FindAllStringIndex(part[start:], -1); len(m) > 0 {
		start += m[len(m)-1][0] + 1
	}
	text := bullet.ReplaceAllString(record.Squeeze(part[start:]), "") // a list's bullet or number aside
	if q = strings.ToLower(strings.Trim(text, " *")); len(q) > 3 {
		return start, q
	}
	return start, ""
}

// Ask is the comment asking the reporter what is missing; a later round
// says it follows their answer.
func Ask(author, questions string, round int) string {
	lead := "to refine this issue"
	if round > 1 {
		lead = "thank you; to refine this issue, still"
	}
	if author == "" {
		return strings.ToUpper(lead[:1]) + lead[1:] + ": " + strings.TrimSpace(questions)
	}
	return fmt.Sprintf("@%s, %s: %s", author, lead, strings.TrimSpace(questions))
}

// ProposalComment is the comment proposing an outsider's issue refined: what the
// role understood, its sections as it would write them, what it needs, and
// how to agree. Nothing is written in the body before (ADR-0021). The
// sections are kept in a YAML block, read back when it is agreed to.
func ProposalComment(author string, c record.Proposal, role string) string {
	// No fence of the agent's: it would end the engine's block, or be read
	// for it, when the text is agreed to.
	for _, s := range []*string{&c.Why, &c.Need, &c.Verification, &c.Validation, &c.Scope, &c.Questions} {
		*s = strings.ReplaceAll(*s, "```", "'''")
	}
	var b strings.Builder
	who := ""
	if author != "" {
		who = "@" + author + ", "
	}
	name := strings.ReplaceAll(role, "-", " ")
	fmt.Fprintf(&b, "%sthe %s read this issue and would refine it as below. Nothing is changed in your issue until you agree.\n\n", who, name)
	if w := strings.TrimSpace(c.Why); w != "" {
		fmt.Fprintf(&b, "**What it understood:** %s\n\n", w)
	}
	for _, m := range record.Layout() {
		name, ok := worktext.Headings.In(c.Added, m)
		if !ok {
			continue
		}
		draft := ""
		if record.DraftedMeaning(m) {
			draft = " (yours to state: a draft from your words)"
		}
		fmt.Fprintf(&b, "**%s**%s\n\n%s\n\n", name, draft, strings.TrimSpace(c.Text(m)))
	}
	if q := strings.TrimSpace(c.Questions); q != "" {
		fmt.Fprintf(&b, "**What it still needs:** %s\n\n", q)
	}
	fmt.Fprintf(&b, "To agree, reply `%s` alone: the sections are then written in your issue at its next run. Or copy them into your issue (edit it), changing what is wrong; or reply what is wrong, and it reads your answer at its next run. A maintainer may agree for the project with the label `%s`: the sections are then written in the issue, and it moves to ready.\n\n", AgreeWord, record.LabelAccepted)
	kept := struct {
		Need         string   `yaml:"need,omitempty"`
		Example      string   `yaml:"example,omitempty"`
		Steps        string   `yaml:"steps,omitempty"`
		Verification string   `yaml:"verification,omitempty"`
		Validation   string   `yaml:"validation,omitempty"`
		Scope        string   `yaml:"scope,omitempty"`
		Sources      []string `yaml:"sources,flow,omitempty"`
	}{}
	for _, name := range c.Added {
		switch worktext.MeaningOf(name) {
		case worktext.Need:
			kept.Need = c.Need
		case worktext.Example:
			kept.Example = c.Example
		case worktext.Steps:
			kept.Steps = c.Steps
		case worktext.Verification:
			kept.Verification = c.Verification
		case worktext.Validation:
			kept.Validation = c.Validation
		case worktext.Scope:
			kept.Scope, kept.Sources = c.Scope, c.Sources
		}
	}
	data, _ := yaml.Marshal(kept)
	b.WriteString(engineBlock + "\n\n" + yamlFenced(string(data)) + "\n</details>")
	return b.String()
}

// yamlFenced puts YAML in a code block whose fence is longer than any run
// of backticks it holds: a fence in a bug's steps or an example neither
// ends it nor is read for it (#391); YAMLBlock reads it back.
func yamlFenced(data string) string {
	fence := record.FenceFor(data)
	return fence + "yaml\n" + data + fence
}

// engineBlock opens the block of a proposal the engine reads back.
const engineBlock = "<details><summary>As the engine reads it</summary>"

// LastProposal reads the sections of the last refined text proposed to an
// issue's reporter; nil when none was, or it does not read
// (ProposalUnread says so).
func LastProposal(comments []string, role string) *record.Proposal {
	p, _ := lastProposal(comments, role)
	return p
}

// ProposalUnread says why the engine's block of the last text proposed to
// an issue's reporter does not read; nil when it reads, or none was
// proposed. An agreement to it writes nothing: said (#302), never left
// for a person to wonder at.
func ProposalUnread(comments []string, role string) error {
	_, err := lastProposal(comments, role)
	return err
}

func lastProposal(comments []string, role string) (*record.Proposal, error) {
	prefix := "<!-- workline:" + role + "/proposal="
	for i := len(comments) - 1; i >= 0; i-- {
		if last, _ := record.EngineMarker(comments[i]); !record.Round(comments[i], role) || !strings.HasPrefix(last, prefix) {
			continue
		}
		// The engine's own block, after its summary: the agent's words come
		// before it, their fences neutralised (ProposalComment).
		at := strings.LastIndex(comments[i], engineBlock)
		if at < 0 {
			return nil, fmt.Errorf("no %q block in it", "As the engine reads it")
		}
		text, ok := record.YAMLBlock(comments[i][at:])
		if !ok {
			return nil, fmt.Errorf("no YAML in its %q block", "As the engine reads it")
		}
		var p record.Proposal
		if err := yaml.Unmarshal([]byte(text), &p); err != nil {
			return nil, fmt.Errorf("its YAML: %v", err)
		}
		return &p, nil
	}
	return nil, nil
}
