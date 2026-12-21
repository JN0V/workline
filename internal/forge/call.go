package forge

// A call (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act): when the line waits on a person, a new comment,
// which a forge mails, naming them and saying what to do, posted once for
// its key; what the line says of the item stays in its state comment,
// edited, which mails nobody. On GitLab, an edit mails a user it newly
// mentions: the mention is in the call only, never in the state comment.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/JN0V/workline/internal/checks/steer"
)

// gitlabBot is a GitLab project or group bot's username.
var gitlabBot = regexp.MustCompile(`^(project|group)_\d+_bot(_|$)`)

// Bot says whether an author is a bot: a GitHub app's `[bot]` login, a
// GitLab project or group bot. Nobody there answers a question (#429).
func Bot(author string) bool {
	return strings.HasSuffix(author, "[bot]") || gitlabBot.MatchString(author)
}

// settingsFile is the file whose CODEOWNERS owners own the project's
// settings, `.workline/`: whom a call names when no person opened its issue.
const settingsFile = ".workline/config.yaml"

// Person says whether login is a person a call may name: neither a bot nor
// workline's own account.
func Person(f any, login string) bool {
	if login == "" || strings.ContainsAny(login, " \t\n") || Bot(login) {
		return false
	}
	if _, ok := f.(*Local); ok && login == LocalApp {
		return false
	}
	if o, err := OwnAccount(f); err == nil && !o.said && o.Wrote(Note{Author: login}) {
		return false
	}
	return true
}

// Whom is the person a call about issue names (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act): the
// issue's author when a person; else the first owner CODEOWNERS names for
// the project's settings (`.workline/`), an optional section's (`^[…]`)
// never; else "", nobody named. The local
// forge keeps no author: its issues are the clone's person's.
func Whom(f Forge, repo string, issue int) string {
	author := ""
	if issue > 0 {
		if is, err := f.Issue(issue); err == nil && is != nil {
			author = is.Author
		}
	}
	if author == "" {
		if l, ok := f.(*Local); ok && issue > 0 {
			author = l.person()
		}
	}
	if Person(f, author) {
		return author
	}
	return SettingsOwner(f, repo)
}

// PersonsOwn is who opened mr when a person did, the one a call about
// it names; "" when it is workline's own or a bot's. The local forge names
// no author but workline's: the others are the clone's person's.
func PersonsOwn(f Forge, mr MergeRequest) string {
	if mr.Bot {
		return ""
	}
	author := mr.Author
	if l, ok := f.(*Local); ok && author == "" {
		author = l.person()
	}
	if Person(f, author) {
		return author
	}
	return ""
}

// SettingsOwner is the first owner CODEOWNERS names for the project's
// settings, `.workline/`, out of its optional sections (`^[…]`), as a
// login a mention takes; "" when none is named, or the file cannot be read.
func SettingsOwner(f any, repo string) string {
	if repo == "" {
		return ""
	}
	for _, p := range steer.PlacesOf(repo) {
		data, err := os.ReadFile(filepath.Join(repo, p))
		if err != nil {
			continue
		}
		for _, o := range steer.ParseCodeowners(p, data).OwnersOf(settingsFile) {
			if login, ok := strings.CutPrefix(o, "@"); ok && Person(f, login) {
				return login
			}
		}
		return "" // the first found is the one the forge enforces
	}
	return ""
}

// CallMarker is the hidden mark of the call keyed key: a forge posts no
// second comment carrying it.
func CallMarker(key string) string { return Marker("call=" + key) }

// Call posts on t a new comment naming who ("" names nobody), body after
// the name, and a link to the state comment carrying state when the forge
// has an address for it; once for marker (CallMarker, or the one a call
// carried when it was a comment of its own), a comment carrying it
// already there posting none.
func Call(f Forge, t Target, who, body, marker, state string) error {
	text := body
	if who != "" {
		text = "@" + who + ": " + body
	}
	if link := stateLink(f, t, state); link != "" {
		text += "\n\nWhat the line says of it: [its comment](" + link + ")."
	} else if state != "" {
		text += "\n\nWhat the line says of it: its comment above."
	}
	return f.Comment(t, text, marker)
}

// stateLink is the address of the last comment on t carrying marker, ""
// when the forge has none: GitLab's merge requests are not at its issues'
// address.
func stateLink(f Forge, t Target, marker string) string {
	if marker == "" {
		return ""
	}
	if _, ok := f.(*gitlab); ok && t.Kind != "issue" {
		return ""
	}
	b, ok := f.(Backlog)
	if !ok {
		return ""
	}
	notes, err := b.Notes(t)
	if err != nil {
		return ""
	}
	for i := len(notes) - 1; i >= 0; i-- {
		if strings.Contains(notes[i].Body, marker) {
			return CommentLink(f, t.ID, notes[i].ID)
		}
	}
	return ""
}

// Assign assigns issue id to login, beside whom it has already (#2186):
// a `For a person: …` issue goes to whom Whom names for the project's
// settings. "" assigns nobody, and a forge that keeps no assignee — the
// local one, whose issues are all the clone's person's — changes nothing.
func Assign(f any, id int, login string) error {
	if login == "" {
		return nil
	}
	a, ok := f.(interface {
		assign(id int, login string) error
	})
	if !ok {
		return nil
	}
	return a.assign(id, login)
}
