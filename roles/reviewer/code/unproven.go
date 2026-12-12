package reviewer

// The scenarios the tester said no test proves, as the developer's pull
// request lists them under `## Unproven`: given to the tests lens, which
// finds a test missing where one can prove the scenario. The usual path
// settles it — the tester adds the test or says none is needed, the
// judge weighs —, a person only for what the judge refuses.

import (
	"os"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
)

// unprovenAsked marks a record whose tests lens was given the list
// once: never asked again, once the tester and the judge settled it.
const unprovenAsked = "<!-- workline:unproven=asked -->"

// unprovenOf is the list the developer's pull request the run reviews
// holds, cut past limit lines as the author's testimony is; "" on another
// branch or one from a fork, with no forge, or none listed.
func unprovenOf(repo string, limit int) string {
	t := mergeRequest()
	if t == nil {
		return ""
	}
	f, err := forge.Open(os.Getenv("WORKLINE_FORGE"), repo)
	if err != nil || f == nil {
		return ""
	}
	mr, err := f.MergeRequest(t.ID)
	if err != nil || !mr.Here || !strings.HasPrefix(mr.Branch, devmark.Branch) { // only there is the list the engine's own; a fork's branch may bear the name
		return ""
	}
	list, _ := cutLines(unprovenListed(mr.Body), limit, "the unproven scenarios are cut here, past testimony-lines-max")
	return list
}

// unprovenHeading is the developer's heading for them.
const unprovenHeading = "Unproven"

// unprovenListed are the bullets under `## Unproven` in the pull
// request's text, "" for none.
func unprovenListed(text string) string {
	var out []string
	in := false
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "#"):
			in = strings.TrimSpace(strings.TrimLeft(t, "#")) == unprovenHeading
		case in && strings.HasPrefix(t, "- "):
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}
