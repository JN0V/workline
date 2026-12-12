package backlog

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// TesterRole is the role that writes an issue's Verification, from its
// acceptance tests, as a human tester writes the test plan (ADR-0066).
const TesterRole = "tester"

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

// actionsBot is the bot a GitHub workflow's own token writes as.
const actionsBot = "github-actions[bot]"

var openedKey = regexp.MustCompile(`(?m)^<!-- workline:(import|issue|opened-by)=[^\n]*-->[ \t\r]*$`)

// TitleKey is the subject of a finding that names no code: its title,
// spaces and case aside.
func TitleKey(title string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(record.Squeeze(title))))
	return "issue=title#" + hex.EncodeToString(sum[:])[:8]
}
