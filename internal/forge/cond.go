package forge

// Conditional reads (#1762): a listing read again sends its last answer's
// ETag as If-None-Match; GitHub answers 304 Not Modified, at no cost to
// the token's hourly quota, when nothing changed, and that last answer is
// used. The answers are kept in the clone's git folder, from one command
// to the next: what a loop ticking every minute reads again.

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
)

// conditional: the GitHub listings that can are read conditionally. On
// for a command run again and again, the tick, and for a line run in CI
// (#2378): every workflow of a repository shares its token's quota, and
// a busy hour's runs list the same issues again and again. Their answers
// are kept in the clone's git folder, read again by the job's later
// steps; none is kept from one run to the next, a shared CI cache of
// answers being one that can be forged.
var conditional = InCI() != ""

// incremental: a read-only command run again and again, the tick, reads
// only what moved since its last run (#2443). Each listing is read once
// a process; an open issue's comments and timeline, its blockers and
// sub-issues, read once, are kept with the time the issues' listing said
// it last changed (its updated_at), and read again only when it moved
// (its blockers and sub-issues also when the listing counts another
// number of them), or past keptFor: a quiet beat reads
// nothing but its listings, each answered 304 Not Modified. The
// timelines of the issues that moved are read together, one GraphQL call
// a hundred. On GitLab (#2581), an open issue's notes and label events
// are kept so, by the listing's updated_at: read again only when it
// moved, or past keptFor. Never on for a command that writes: what it wrote is not
// in the listing it read before.
var incremental bool

// ReadIncrementally turns incremental reads on or off (#2443), and the
// conditional reads with them: `workline tick` turns them on.
func ReadIncrementally(on bool) {
	incremental = on
	if on {
		conditional = true
	}
}

// issueKept: an issue's comments, timeline, blockers or sub-issues kept
// are read again past it, moved or not: a pull request naming it, a
// comment edited, may leave the time it last changed as it was. Each
// issue's a share of issueSpread more, by its number (keptFor): the
// reads a first beat kept are not all read again on one beat, but a
// tenth of them a beat over the next half hour of beats at 180 s. The
// comments are read again with their last ETag, a 304 Not Modified
// costing no quota; the timelines due that beat, one GraphQL call.
const (
	issueKept   = time.Hour
	issueSpread = 30 * time.Minute
)

// keptFor is how long issue id's reads kept hold: issueKept, and its
// tenth of issueSpread by its last digit.
func keptFor(id int) time.Duration {
	return issueKept + issueSpread*time.Duration(id%10)/10
}

// aged says whether a, issue id's read kept, is past keptFor, on the
// line's clock (a tick's --now).
func aged(a keptAnswer, id int) bool { return clock.Now().Sub(a.Read) > keptFor(id) }

// calls counts the GitHub calls this process sent: each page an answer,
// and those answered 304 Not Modified, which cost no quota.
var calls struct {
	sync.Mutex
	sent, free int
}

// Calls says how many GitHub calls this process sent, and how many of
// them cost no quota (a 304 Not Modified).
func Calls() (sent, free int) {
	calls.Lock()
	defer calls.Unlock()
	return calls.sent, calls.free
}

func counted(pages int, notModified bool) {
	calls.Lock()
	defer calls.Unlock()
	calls.sent += max(pages, 1)
	if notModified {
		calls.free++
	}
}

// keptAnswer is a listing's last answer kept: its ETag, what --jq made of it,
// whether a next page followed, and when it was last used. An issue's
// read kept (#2443) has no ETag: Moved, the time the issue last changed
// when it was read, and Read, when.
type keptAnswer struct {
	ETag  string    `json:"etag"`
	Body  string    `json:"body"`
	Next  bool      `json:"next,omitempty"`
	Used  time.Time `json:"used"`
	Moved string    `json:"moved,omitempty"`
	Read  time.Time `json:"read,omitzero"`
}

// answerKept: an answer unused this long is dropped.
const answerKept = 24 * time.Hour

var answers struct {
	sync.Mutex
	repo, path string
	m          map[string]keptAnswer
	// once: the listings read this process, incrementally (#2443);
	// moved, each open issue's last change as the issues' listing said;
	// pulls, each open pull request's, as the pull requests' listing said;
	// heads, each open pull request's head commit by its branch, as it said.
	once  map[string]keptAnswer
	moved map[int]string
	pulls map[int]string
	heads map[string]string
}

// keptAnswers is repo's answers kept, read once a process for each
// repository it reads: none when repo is no clone.
func keptAnswers(repo string) map[string]keptAnswer {
	if answers.m != nil && answers.repo == repo {
		return answers.m
	}
	answers.repo, answers.path, answers.m = repo, "", map[string]keptAnswer{}
	answers.once, answers.moved, answers.pulls = map[string]keptAnswer{}, map[int]string{}, map[int]string{}
	answers.heads = map[string]string{}
	out, err := exec.Command("git", "-C", repo, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return answers.m
	}
	answers.path = filepath.Join(strings.TrimSpace(string(out)), "workline", "etags.json")
	if data, err := os.ReadFile(answers.path); err == nil {
		_ = json.Unmarshal(data, &answers.m)
	}
	return answers.m
}

// keep writes the answers, those unused for answerKept dropped; a write
// that fails loses nothing but the next read's saving.
func keep() {
	if answers.path == "" {
		return
	}
	now := time.Now()
	for k, a := range answers.m {
		if now.Sub(a.Used) > answerKept {
			delete(answers.m, k)
		}
	}
	data, err := json.Marshal(answers.m)
	if err != nil || os.MkdirAll(filepath.Dir(answers.path), 0o755) != nil {
		return
	}
	// A file of its own, renamed in place: two ticks at once each write
	// a whole file, the last one kept.
	f, err := os.CreateTemp(filepath.Dir(answers.path), "etags-*.json")
	if err != nil {
		return
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr != nil || cerr != nil || os.Rename(f.Name(), answers.path) != nil {
		_ = os.Remove(f.Name())
	}
}

// listing reads one page of a GitHub listing, --jq applied: conditionally
// when on, its last answer used on a 304. next: a page follows (its Link).
func (g *github) listing(endpoint, jq string) (out []byte, next bool, err error) {
	if !conditional {
		body, header, err := runHeader(g.repo, "gh", "api", endpoint, "--jq", jq)
		return body, hasNext(header), err
	}
	answers.Lock()
	defer answers.Unlock()
	kept := keptAnswers(g.repo)
	key := endpoint + "\n" + jq
	if a, ok := answers.once[key]; ok && incremental {
		return []byte(a.Body), a.Next, nil // read already this process (#2443)
	}
	defer func() {
		if err == nil && incremental {
			answers.once[key] = keptAnswer{Body: string(out), Next: next}
		}
	}()
	args := []string{"api", endpoint, "--jq", jq}
	last, ok := kept[key]
	if ok && last.ETag != "" {
		args = append(args, "-H", "If-None-Match: "+last.ETag)
	}
	body, header, err := runHeader(g.repo, "gh", args...)
	if err != nil {
		return nil, false, err
	}
	if header.Get(statusHeader) == "304" && ok {
		last.Used = time.Now()
		kept[key] = last
		keep()
		return []byte(last.Body), last.Next, nil
	}
	a := keptAnswer{ETag: header.Get("Etag"), Body: string(body), Next: hasNext(header), Used: time.Now()}
	if a.ETag != "" {
		kept[key] = a
		keep()
	}
	return body, a.Next, nil
}

// statusHeader holds, in the headers runHeader returns, the answer's
// HTTP status.
const statusHeader = "X-Workline-Status"

func hasNext(h http.Header) bool { return strings.Contains(h.Get("Link"), `rel="next"`) }

// issueKey is the key an issue's read of kind, comments, timeline,
// blockers or sub-issues, is kept under.
func issueKey(kind string, id int) string { return kind + "\n#" + strconv.Itoa(id) }

// movedAt keeps, for this process, the time each open issue last
// changed, as the issues' listing said it (#2443).
func (g *github) movedAt(at map[int]string) { movedAt(g.repo, at) }

// movedAt keeps, for this process, the time each open issue of the clone
// repo last changed, as its forge's listing said it: GitHub's or
// GitLab's (#2581).
func movedAt(repo string, at map[int]string) {
	if !incremental {
		return
	}
	answers.Lock()
	defer answers.Unlock()
	keptAnswers(repo)
	for id, t := range at {
		if t != "" {
			answers.moved[id] = t
		}
	}
}

// pullsMovedAt keeps, for this process, the time each open pull request
// of the clone repo last changed, as the pull requests' listing said it:
// its comments and their editors are then kept as an issue's are, under
// a kind PullKind names. Apart from the issues': a timeline read of the
// issues that moved never asks for a pull request.
func pullsMovedAt(repo string, at map[int]string) {
	if !incremental {
		return
	}
	answers.Lock()
	defer answers.Unlock()
	keptAnswers(repo)
	for id, t := range at {
		if t != "" {
			answers.pulls[id] = t
		}
	}
}

// pullHeadsAt keeps, for this process, the head commit of each open
// pull request of the clone repo by its branch, as the pull requests'
// listing said it: a tip's checks are then kept by that commit (keptTip).
func pullHeadsAt(repo string, heads map[string]string) {
	if !incremental {
		return
	}
	answers.Lock()
	defer answers.Unlock()
	keptAnswers(repo)
	for branch, sha := range heads {
		if sha != "" {
			answers.heads[branch] = sha
		}
	}
}

// tipKey is the key a tip's checks are kept under: its commit.
func tipKey(sha string) string { return "tip\n" + sha }

// headOf is the head commit of the open pull request from branch, as
// the listing said it this process; "" when none was listed. Called with
// answers locked.
func headOf(branch string) string { return answers.heads[branch] }

// keptTip is the checks of branch's tip kept in the clone repo: only
// while the branch is a pull request's listed this process, at the
// commit kept, read within issueKept. A push moves the head, so a new
// commit is read again; the hour bounds a check run again on one commit.
// The head is the listing's, never read again: a push after this
// process's listing is not seen until the next process lists it.
func keptTip(repo, branch string) ([]byte, bool) {
	if !incremental {
		return nil, false
	}
	answers.Lock()
	defer answers.Unlock()
	kept := keptAnswers(repo)
	sha := headOf(branch)
	a, ok := kept[tipKey(sha)]
	if sha == "" || !ok || clock.Now().Sub(a.Read) > issueKept {
		return nil, false
	}
	a.Used = time.Now()
	kept[tipKey(sha)] = a
	return []byte(a.Body), true
}

// keepTip keeps the checks read of branch's tip at commit sha, when sha
// is the head the listing said this process: a tip read after a push
// the listing did not see is not kept. The caller keeps only checks
// settled, none pending.
func keepTip(repo, branch, sha string, body []byte) {
	if !incremental {
		return
	}
	answers.Lock()
	defer answers.Unlock()
	kept := keptAnswers(repo)
	if sha == "" || headOf(branch) != sha {
		return
	}
	kept[tipKey(sha)] = keptAnswer{Body: string(body), Used: time.Now(), Read: clock.Now()}
	keep()
}

// pullKind prefixes the kind of a pull request's read kept (pullsMovedAt).
const pullKind = "pull "

// keptKind is the kind t's read of kind is kept under: an issue's, or a
// pull request's (pullKind).
func keptKind(kind string, t Target) string {
	if t.Kind == "merge-request" {
		return pullKind + kind
	}
	return kind
}

// movedOf is when the issue or pull request id last changed, as its
// listing said this process, by the kind of its read kept; false when it
// was not listed. Called with answers locked.
func movedOf(kind string, id int) (string, bool) {
	if strings.HasPrefix(kind, pullKind) {
		m, ok := answers.pulls[id]
		return m, ok
	}
	m, ok := answers.moved[id]
	return m, ok
}

// keptRead is issue id's read of kind kept, when it holds still: the
// issue listed this process, not moved since the read, read within
// keptFor(id). Never with incremental reads off.
func (g *github) keptRead(kind string, id int) ([]byte, bool) { return keptRead(g.repo, kind, id) }

// keptRead is issue id's read of kind kept in the clone repo, GitHub's
// or GitLab's (#2581), when it holds still.
func keptRead(repo, kind string, id int) ([]byte, bool) {
	if !incremental {
		return nil, false
	}
	answers.Lock()
	defer answers.Unlock()
	kept := keptAnswers(repo)
	moved, listed := movedOf(kind, id)
	a, ok := kept[issueKey(kind, id)]
	if !listed || !ok || a.Moved != moved || aged(a, id) {
		return nil, false
	}
	a.Used = time.Now()
	kept[issueKey(kind, id)] = a
	return []byte(a.Body), true
}

// keepRead keeps issue id's read of kind, with the time the issue last
// changed as listed this process; an issue not listed is not kept.
func (g *github) keepRead(kind string, id int, body []byte) { keepRead(g.repo, kind, id, body) }

// keepRead keeps issue id's read of kind in the clone repo, GitHub's or
// GitLab's (#2581).
func keepRead(repo, kind string, id int, body []byte) {
	if !incremental {
		return
	}
	answers.Lock()
	defer answers.Unlock()
	kept := keptAnswers(repo)
	moved, listed := movedOf(kind, id)
	if !listed {
		return
	}
	kept[issueKey(kind, id)] = keptAnswer{Body: string(body), Used: time.Now(), Moved: moved, Read: clock.Now()}
	keep()
}

// unkept are the issues listed this process whose read of kind is not
// kept, or no longer holds, id first: what one read of them all reads
// together.
func (g *github) unkept(kind string, id int) []int {
	if !incremental {
		return []int{id}
	}
	answers.Lock()
	defer answers.Unlock()
	kept := keptAnswers(g.repo)
	ids := []int{id}
	for n, moved := range answers.moved {
		a, ok := kept[issueKey(kind, n)]
		if n != id && (!ok || a.Moved != moved || aged(a, n)) {
			ids = append(ids, n)
		}
	}
	slices.Sort(ids[1:])
	return ids
}
