package backlog

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// maxSources bounds the files an issue names.
const maxSources = 5

// PathLike is a path a text names: `src/a.go`, `docs/x.md`, a folder
// `internal/doctor`, a file named alone `csv.go`, or a link's address.
var PathLike = regexp.MustCompile(`[\w.-]+(?:/[\w.-]+)+|[\w-]+\.[A-Za-z]{1,5}\b`)

// fileLink is the part of a forge's address that shows a file or a
// folder of the repository: `…/blob/main/`, GitLab's `…/-/tree/HEAD/`.
var fileLink = regexp.MustCompile(`/(?:-/)?(?:blob|tree)/[^/]+/(.+)$`)

// RepoPath is the path of the repository a name stands for: a link's
// address to a file on the forge read as that file, the punctuation
// around it left out.
func RepoPath(p string) string {
	p, _, _ = strings.Cut(p, "#")
	if m := fileLink.FindStringSubmatch(p); m != nil {
		p = m[1]
	}
	p = strings.TrimPrefix(strings.Trim(p, "`'\""), "./")
	return strings.TrimRight(p, ".,;:/")
}

// InCommit says whether the commit the run is on holds path, a file or a
// folder.
func InCommit(repo, path string) bool {
	return path != "" && exec.Command("git", "-C", repo, "cat-file", "-e", "HEAD:"+path).Run() == nil
}

// Ignored are those of paths the repository's ignore rules match,
// as git reads them: a build's outputs, `app/build/…`, none when they
// cannot be read.
func Ignored(repo string, paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	// The repository's rules alone, never a machine's own excludes: the
	// same on a laptop and in CI.
	cmd := exec.Command("git", "-C", repo, "-c", "core.excludesFile=/dev/null", "check-ignore", "-z", "--stdin")
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\x00") + "\x00")
	// Exit 1: none is ignored; any other failure reads as none as well.
	out, _ := cmd.Output()
	var ignored []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			ignored = append(ignored, p)
		}
	}
	return ignored
}

// Tracked are the files of the commit the run is on, nil when they
// cannot be read.
func Tracked(repo string) []string {
	out, err := exec.Command("git", "-C", repo, "ls-tree", "-r", "-z", "--name-only", "HEAD").Output()
	if err != nil {
		return nil
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files
}

// PathsIn are the files and folders a text names that the commit holds,
// in the order named, at most maxSources.
func PathsIn(repo, text string) []string {
	var out []string
	for _, m := range PathLike.FindAllString(text, -1) {
		if p := RepoPath(m); strings.Contains(p, "/") && !slices.Contains(out, p) && len(out) < maxSources && InCommit(repo, p) {
			out = append(out, p)
		}
	}
	return out
}

// MovedPercent reads the role's `moved-percent-max` setting: the share of
// the open issues a run may move, in percent; a fifth when it is not set.
func MovedPercent(settings map[string]any) int {
	if n, ok := settings["moved-percent-max"].(int); ok && n > 0 {
		return n
	}
	return 20
}

// Decide plans the acts proposed, given at their place in the run, as far
// as the config lets the role go (ADR-0026). read lists the issues the run
// read: a proposal made only for a cap is dropped once its issue was read
// again, decided again or not. A run moves at most cfg.MovedPercent of the
// open issues (milestone and order). judged holds the second judge's
// answers on the issues announced obsolete (ADR-0024); changes, what open
// issues were built on that pre found changed, and the issues it read
// again for them (ADR-0032); answers, a person's comments pre read as
// "revise" (ADR-0038).
func Decide(f forge.Backlog, repo, role string, cfg Config, closes map[int]Proposal, read []int, judged map[int]Judged, changes []Change, answers map[int]*Answer) (*Plan, error) {
	settings, movedPercent := cfg.Acts, cfg.MovedPercent
	p := &Plan{read: read, judged: judged, settings: settings, config: cfg, Answers: answers, ProposalsMax: cfg.ProposalsMax}
	if err := p.readRecord(f, role); err != nil {
		return nil, err
	}
	p.readChanges(changes)
	p.codeFirst = map[int]bool{}
	p.firstNamed = map[int][]string{}
	p.readAgain = map[int]bool{}
	p.askedNow, p.assumedNow = map[int]int{}, map[int]bool{}
	p.drops = map[int][]string{}
	p.refining = map[int]bool{}
	p.doneAdvised = map[int]bool{}
	p.closeDropped = map[int]bool{}
	for _, c := range closes {
		if c.Do == "refine" && !c.Own && strings.TrimSpace(c.Need+c.Example+c.Steps+c.Validation+c.Scope) != "" {
			p.refining[c.Issue] = true // a section of the spec drafted: not the tester's Verification alone
		}
	}
	for _, c := range closes {
		if closeBeside(c, p.refining) {
			p.closeDropped[c.Issue] = true // known before the refine is said (#2646)
		}
	}
	dropped := func(c Proposal, rule, msg string) {
		if rule == "sources-same" {
			// Its code given already: no act to do, nothing refused.
			p.Findings = append(p.Findings, verdict.Finding{Rule: rule, Level: "info", Where: c.Where(), Message: msg})
			return
		}
		p.Findings = append(p.Findings, verdict.Finding{Rule: rule, Where: c.Where(), Message: msg})
		if c.Issue > 0 {
			// Nobody named in it is called: said, never a mention.
			why := strings.ReplaceAll(strings.TrimSuffix(strings.TrimSpace(msg), "."), "@", "")
			p.drops[c.Issue] = append(p.drops[c.Issue], fmt.Sprintf("`%s` dropped: %s", c.Do, why))
		}
	}
	done := map[string]int{}
	moved := map[int]bool{} // the issues moved in this run
	backlogSize := 0
	for id := range p.open {
		if id != p.Report {
			backlogSize++
		}
	}
	movedMax := max(1, (backlogSize*movedPercent+99)/100)
	var indexes []int
	for i := range closes {
		indexes = append(indexes, i)
	}
	slices.Sort(indexes)
	// A sources is decided first: the acts after it on the same issue know
	// its code is named in this run, read at the next (codeFirst, #970).
	// A blocked issue's unblock or keep after the acts on its text: a
	// narrowing or widening of its Scope is decided first, whatever the
	// agent's order, so one dropped holds the unblock (#1193, #1061).
	// An assumption after the rest: one taken at once follows an ask
	// done in this run; a ready last, after both.
	slices.SortStableFunc(indexes, func(a, b int) int {
		first := func(i int) int {
			switch closes[i].Do {
			case "sources":
				return 0
			case "unblock", "blocked":
				return 2
			case "assume":
				return 3
			case "ready":
				return 4
			}
			return 1
		}
		return first(a) - first(b)
	})
	decided := map[string]bool{}
	for _, i := range indexes {
		c := closes[i]
		if c.Do == "refine" && !c.ToReporter && p.closeDropped[c.Issue] {
			c.CloseDropped = true // said on the issue, beside what it changed (#2646)
		}
		if c.Do != "open" && c.Issue <= 0 {
			// An act that names no issue (an issue's own state leaves it
			// out): there is no issue to act on, and never an "#0" to name.
			p.Findings = append(p.Findings, verdict.Finding{Rule: "no-issue", Where: c.Do, Message: "the act names no issue: dropped"})
			p.Decisions = append(p.Decisions, Decision{Index: i, Mode: Off, Act: c})
			continue
		}
		if c.IfRefined && !p.refinedAlone(c.Issue, closes) {
			continue // its text unchanged, or the agent decided on it: nothing to do
		}
		if c.Ticked != "" {
			// A proposal a person of the project accepted, by the label on
			// its issue: the act as its state holds it, checked again
			// against the forge's label.
			var why string
			if c, why = p.tickedAct(c); why != "" {
				if c.Do == "close" && c.Parent {
					// A yes left on a split parent with no closing
					// proposed (#1213): early, or one to an act done
					// already, it is never one to close it, from what its
					// parts delivered (ADR-0029): taken off, said.
					dropped(c, "parent-not-proposed", why)
					p.unaccept(c, why, "a yes to its closing is asked once all its parts are closed")
					p.Decisions = append(p.Decisions, Decision{Index: i, Mode: Off, Act: c})
					continue
				}
				dropped(c, "not-accepted", why)
				p.Decisions = append(p.Decisions, Decision{Index: i, Mode: Off, Act: c})
				continue
			}
		}
		if (c.Do == "ready" || c.Do == "unready" || c.Do == "unblock" || c.Do == "blocked" || c.Do == "assume" || c.Do == "keep" || c.Do == "milestone" || c.Do == "order" || c.Do == "effort" || c.Do == "kind" || c.Do == "size" || c.Do == "split" || c.Do == "rename" || p.ticked[c.Key()]) && decided[c.Key()] {
			p.Decisions = append(p.Decisions, Decision{Index: i, Mode: Off, Act: c}) // the engine's own and the agent's: one
			if c.Do == "split" || c.Do == "rename" {
				// Both checked against the state before either is applied:
				// a second would split or rename it again.
				dropped(c, "once-a-run", c.Do+": one an issue a run; the first that passed its check is kept")
			}
			continue
		}
		if c.Ticked == "" && p.aside(c.Issue) && c.Do != "keep" && (c.Do != "undepend" || !p.allClosed(c.BlockedBy)) && (c.Do != "milestone" || c.From == "") {
			// A person took workline:proposed off, without a yes: not now,
			// on that issue, until it changes (ADR-0038).
			dropped(c, "set-aside", "a person took "+p.ledger.States[c.Issue].LabelOr()+" off this issue: nothing is proposed nor done on it until it changes")
			p.Decisions = append(p.Decisions, Decision{Index: i, Mode: Off, Act: c})
			continue
		}
		if c.Do == "ready" && c.Ticked == "" && p.doneAdvised[c.Issue] {
			// A close proposed as done on it in this run, decided first: it
			// is not ready beside it (#2479). Said in the run's findings,
			// the issue's comment holding the close proposal alone.
			p.Findings = append(p.Findings, verdict.Finding{Rule: "ready-looks-done", Level: "info", Where: c.Where(),
				Message: "ready dropped: a close is proposed on it in this run, what it asks looking done already; a person's answer under it brings it back"})
			p.Decisions = append(p.Decisions, Decision{Index: i, Mode: Off, Act: c})
			continue
		}
		once := c.Do == "split" || c.Do == "rename"
		if !once {
			decided[c.Key()] = true
		}
		// A narrowing of the Scope of an issue asked on its size (ADR-0064,
		// step 3): one not written holds the unblock beside it (#1193).
		narrowing := c.Do == "refine" && strings.TrimSpace(c.Scope) != "" && p.sizeAsked(c.Issue)
		mode, why := p.check(f, repo, role, &c)
		if narrowing {
			// Dropped until it is done, its Scope written: a refine
			// proposed, or held by a cap, leaves the Scope as it was.
			if p.narrowDropped == nil {
				p.narrowDropped = map[int]bool{}
			}
			p.narrowDropped[c.Issue] = true
		}
		narrowed := func(c Proposal) {
			if narrowing && !c.ToReporter && worktext.Has(c.Added, worktext.Scope) {
				p.narrowDropped[c.Issue] = false
			}
		}
		if once && why == "" {
			decided[c.Key()] = true // the first that passes its check is kept
		}
		if c.Ticked != "" {
			decided[c.Key()] = true // a person's yes: the agent's act on it is not done again
		}
		d := Decision{Index: i, Mode: Off, Act: c}
		var extra *Decision // a refine's drafts proposed beside what it writes
		switch {
		case why != "" && c.Ticked != "" && mode == "parent-part-open":
			// Their yes was to close it with all its parts closed: one is
			// open again, so the yes is taken off, said (#1208).
			dropped(c, mode, why)
			p.unaccept(c, why, "its closing is proposed again once all its parts are closed")
		case why != "":
			dropped(c, mode, why)
		case c.Ticked != "":
			// Their yes: done, whatever its mode, a kind back to propose or a
			// cap — a person decided it, not the role.
			d.Mode = Act
			done[c.Kind()]++
			if slices.Contains(moves, c.Do) {
				moved[c.Issue] = true
			}
			if c.Do == "close" {
				p.Record.Closed = append(p.Record.Closed, Closing{Issue: c.Issue, Act: c.Kind(), Level: p.config.Level})
			}
			if c.Do == "undepend" {
				p.recordUndepend(c)
			}
			narrowed(c)
			p.recordDid(c)
		default:
			s, ok := settings[c.Kind()]
			if !ok {
				s = Setting{Mode: Propose}
			}
			if c.Do == "split" && c.TooBig && s.Mode == Off && !p.config.SplitOff() {
				// Past the issue's size, split turns on (ADR-0064, §3):
				// done at normal and enterprising, proposed at cautious.
				s = Setting{Mode: Act, Max: max(s.Max, 1)}
				if p.config.Level == "cautious" {
					s.Mode = Propose
				}
			}
			if c.Do == "split" && !c.TooBig && s.Mode == Off && p.asked[c.Issue] && !p.config.SplitOff() {
				// A person asked this split, their comment quoted: on for
				// this issue, proposed for their yes, the reading of their
				// words being the role's.
				s = Setting{Mode: Propose, Max: max(s.Max, 1)}
			}
			if c.Do == "keep" {
				s = Setting{Mode: Act} // keeping an issue open is never held back
			}
			if c.Do == "close" && c.Reason == NotPlanned {
				// Not worth doing: the role recommends, a person decides;
				// never done alone, whatever the project sets.
				s = Setting{Mode: Propose}
			}
			if c.Do == "close" && c.Parent {
				// A parent is accepted by a person (ADR-0029), but a bug's
				// whose reporter's symptom its own test proves gone on the
				// default branch, past cautious (#1212).
				s = Setting{Mode: Propose}
				if c.Symptom != "" && p.config.Level != "cautious" {
					s = Setting{Mode: Act}
				}
			}
			if c.Do == "unready" || c.Do == "unblock" || c.Do == "blocked" || c.Do == "assume" {
				// Back to refine, out of Blocked: cheap, undone by putting
				// the label back; kept blocked, only said — done alone, its
				// reason on the issue (ADR-0059, amended); the rules below
				// still hold it for a person.
				s = Setting{Mode: Act}
			}
			cleanup := c.Do == "undepend" && p.allClosed(c.BlockedBy)
			switch {
			case cleanup:
				s = Setting{Mode: Act} // its blockers closed: the link's reason is gone, the engine's to take off (ADR-0028)
			case c.Do == "undepend":
				s = Setting{Mode: Propose} // a blocker still open: whether its reason is gone is a person's to say
			}
			d.Mode = s.Mode
			if closeBeside(c, p.refining) {
				// Refined in this run to what is left, it is not done: the
				// role's two acts disagree, the close is dropped and said
				// beside the refine (#2646).
				dropped(c, "close-beside-refine", closeBesideRefine)
				p.Decisions = append(p.Decisions, Decision{Index: i, Mode: Off, Act: c})
				continue
			}
			if d.Mode == Off && c.Do == "close" && c.Ticked == "" {
				// Its kind is off: what the code shows is said on the issue,
				// for a person to close; the role closes nothing.
				c.Advice, c.Announce, c.Until = true, false, ""
				c.Back, c.Claimed = false, false
				// An issue that looks done is not ready (#2479): moved
				// back to refine, a ready of it in this run dropped; a
				// developer's claim kept, said; a person who put it back
				// to ready after such a move has said no.
				is := p.issues[c.Issue]
				backKey := Proposal{Do: "unready", Issue: c.Issue}.Key()
				p.doneAdvised[c.Issue] = true
				switch {
				case slices.Contains(is.Labels, StateLabel("doing")):
					c.Claimed = true
				case Readied(is) && !decided[backKey] && !slices.Contains(p.ledger.UndoneOn(c.Issue), "unready"):
					decided[backKey] = true
					c.Back = true
					back := Proposal{Do: "unready", Issue: c.Issue,
						Why: "what it asks looks done already, a close proposed to a person: no developer run picks it while a person decides."}
					extra = &Decision{Index: -1, Mode: Act, Act: back}
					done[back.Kind()]++
					p.recordDone(back)
					p.recordDid(back)
				}
				d.Mode, d.Act = Propose, c
			}
			if d.Mode == Act && slices.Contains(p.Record.Propose, c.Kind()) {
				d.Mode = Propose
			}
			if d.Mode == Act && c.Do != "keep" && !cleanup && slices.Contains(p.ledger.UndoneOn(c.Issue), c.Kind()) {
				// A person undid an act of this kind on this issue: proposed
				// here from then on (ADR-0038, amended).
				d.Mode = Propose
				p.Findings = append(p.Findings, verdict.Finding{Rule: "undone-here", Level: "info", Where: c.Where(),
					Message: fmt.Sprintf("a person undid a %s of the role's on this issue: proposed here, not done", c.Kind())})
			}
			if d.Mode == Act && c.Hearsay {
				// Its only evidence is the word of someone outside the
				// project: proposed, never done alone (ADR-0038).
				d.Mode = Propose
				p.Findings = append(p.Findings, verdict.Finding{Rule: "outsider-evidence", Where: c.Where(),
					Message: "the words it quotes are only in a comment by someone outside the project: proposed, not done"})
			}
			if ch, ok := p.changedFor[c.Issue]; ok && d.Mode == Act && c.Do != "keep" && c.Do != "unready" && c.Do != "unblock" && c.Do != "blocked" && c.Do != "assume" && !cleanup {
				// Read again for a change to what it was built on: what the
				// change asks of it is a person's to decide (ADR-0032); back to
				// refine excepted, cheap to undo (ADR-0059, amended).
				d.Mode = Propose
				p.Findings = append(p.Findings, verdict.Finding{Rule: "need-changed", Level: "info", Where: c.Where(),
					Message: fmt.Sprintf("read again for %s: %s is proposed, not done", ch.said(), c.Kind())})
			}
			if what, ok := theirs[c.Do]; ok && d.Mode == Act && Outsider(p.issues[c.Issue]) && !Accepted(p.issues[c.Issue]) {
				// The reporter has no write access: the issue is theirs
				// (ADR-0018), the act is for a person to decide. A role's
				// finding, or a bot's issue — a split's children the
				// line's App opened (#1195) —, is the project's (#429).
				d.Mode = Propose
				p.Findings = append(p.Findings, verdict.Finding{Rule: "reporter-outside", Where: c.Where(),
					Message: "opened by someone without write access to the project: " + what + " is proposed, not done"})
			}
			if c.Do == "milestone" && c.Milestone == "" {
				d.Mode = Propose // slipped, no open milestone to move it to: a person's to place
			}
			if rounds := RoundsMax(settings); d.Mode == Act && c.Round > rounds {
				// Its reporter written to as many times as allowed: a person
				// takes it from here, in the report.
				d.Mode, c.Spent = Propose, true
				d.Act = c
				p.Findings = append(p.Findings, verdict.Finding{Rule: "asks-spent", Where: c.Where(),
					Message: fmt.Sprintf("its reporter was written to %d times (acts.ask.rounds): what is left is proposed to a person on the issue", rounds)})
			}
			if d.Mode == Act && c.Announced != "" && s.Max > 0 && done[c.Kind()] >= s.Max {
				// The engine's closing after an announcement: it stays
				// announced, and is closed at a later run.
				d.Mode = Off
				p.Findings = append(p.Findings, verdict.Finding{Rule: "act-cap", Where: c.Where(),
					Message: fmt.Sprintf("%s: at most %d a run; it stays announced, closed at a later run", c.Kind(), s.Max)})
				p.Decisions = append(p.Decisions, d)
				continue
			}
			if d.Mode == Act && s.Max > 0 && done[c.Kind()] >= s.Max && c.Do == "ask" {
				// A question past the cap is the role's to ask at a later
				// run, never a person's to answer (#430): held, its issue
				// read again first; no label, nothing shown on it.
				d.Mode, d.Capped = Off, true
				p.Findings = append(p.Findings, verdict.Finding{Rule: "act-cap", Where: c.Where(),
					Message: fmt.Sprintf("past this run's limit of %d (ask): asked at a later run, its issue read again first", s.Max)})
				p.Decisions = append(p.Decisions, d)
				continue
			}
			if d.Mode == Act && s.Max > 0 && done[c.Kind()] >= s.Max {
				d.Mode, d.Capped = Propose, c.From == ""
				p.Findings = append(p.Findings, verdict.Finding{Rule: "act-cap", Where: c.Where(),
					Message: fmt.Sprintf("past this run's limit of %d (%s): proposed instead of done", s.Max, c.Kind())})
			}
			if d.Mode == Act && slices.Contains(moves, c.Do) && !moved[c.Issue] {
				if len(moved) >= movedMax {
					// The engine's own move (a slip) is found again at the
					// next run: its issue is not read again for it.
					d.Mode, d.Capped = Propose, c.From == ""
					p.Findings = append(p.Findings, verdict.Finding{Rule: "moved-cap", Where: c.Where(),
						Message: fmt.Sprintf("a run moves at most %d of the %d open issues (moved-percent-max: %d); this move is proposed", movedMax, backlogSize, movedPercent)})
				} else {
					moved[c.Issue] = true
				}
			}
			var correction *Decision // a correction of a person's section, proposed beside what it writes
			if d.Mode == Act && c.Do == "refine" && c.Ticked == "" && len(c.Correct) > 0 {
				facts, corr := splitCorrection(p.issues[c.Issue].Body, c, role)
				if len(facts.Added) == 0 {
					c, d.Mode = corr, Propose
				} else {
					c, correction = facts, &Decision{Index: -1, Mode: Propose, Act: corr}
				}
				d.Act = c // said with the run's proposals (summary)
			}
			if d.Mode == Act && c.Do == "refine" && s.Drafts == Propose {
				// Cautious (ADR-0026): what the code shows is written, the
				// Need and Validation drafts proposed to a person.
				if facts, drafts, ok := p.splitDrafts(c, role); ok {
					if len(facts.Added) == 0 {
						c, d.Mode = drafts, Propose
					} else {
						c, extra = facts, &Decision{Index: -1, Mode: Propose, Act: drafts}
					}
					d.Act = c
					p.Findings = append(p.Findings, verdict.Finding{Rule: "drafts-proposed", Level: "info", Where: c.Where(),
						Message: fmt.Sprintf("its %s and %s are proposed on the issue, not written in it: the role is set to propose them (autonomy cautious, or acts.refine.drafts)", worktext.Name(worktext.Need), worktext.Name(worktext.Validation))})
				}
			}
			if correction != nil {
				if extra == nil {
					extra = correction
				} else {
					// One proposal a refine an issue: the drafts and the
					// correction, one yes.
					for _, h := range correction.Act.Correct {
						m := worktext.MeaningOf(h)
						extra.Act.SetText(m, correction.Act.Text(m))
					}
					extra.Act.Correct = correction.Act.Correct
					extra.Act.Added = append(extra.Act.Added, correction.Act.Added...)
				}
			}
			if src, ok := axisOf(c); ok && src.Hidden() && d.Mode == Propose {
				// A proposal shows its value on the issue, and its state
				// keeps it: one visible to organization members only is
				// never proposed on a public repository (ADR-0040).
				d.Mode, d.Capped = Off, false
				p.Findings = append(p.Findings, verdict.Finding{Rule: src.Family.Scale.Axis + "-hidden", Where: c.Where(),
					Message: "proposing it would show on the issue a value visible to organization members only: nothing proposed; turn the act to `act`, or set it yourself"})
			}
			if d.Mode == Act {
				done[c.Kind()]++
				narrowed(c)
				if c.Do == "refine" && !c.ToReporter {
					// A ready later in the run reads the body as this leaves it.
					is := p.issues[c.Issue]
					is.Body, _, _ = Refine(is.Body, c, role)
					p.issues[c.Issue] = is
					p.recordDrafted(c)
				}
				if c.Do == "close" && !c.Announce {
					p.Record.Closed = append(p.Record.Closed, Closing{Issue: c.Issue, Act: c.Kind(), Level: p.config.Level})
				}
				if c.Do == "depend" {
					p.added[c.Issue] = append(p.added[c.Issue], c.BlockedBy...)
				}
				if c.Do == "undepend" {
					p.recordUndepend(c)
				}
				if c.Do == "sources" && c.Ticked == "" {
					p.codeFirst[c.Issue] = true // its code read at the next run
					p.firstNamed[c.Issue] = append(p.firstNamed[c.Issue], c.Sources...)
				}
				if c.Do == "ask" {
					p.askedNow[c.Issue] = c.Round
				}
				p.assumedNow[c.Issue] = p.assumedNow[c.Issue] || c.Do == "assume"
				p.recordDone(c)
				p.recordDid(c)
			}
		}
		if d.Mode != Off && len(c.LeftOut) > 0 {
			// Written or proposed: the question asked before left out is
			// said; an act dropped writes nothing, and says only why.
			p.Findings = append(p.Findings, verdict.Finding{Rule: "question-left-out", Level: "info", Where: c.Where(), Message: leftOut(c.LeftOut)})
		}
		if d.Mode != Off && len(c.Unquoted) > 0 {
			p.Findings = append(p.Findings, verdict.Finding{Rule: "sources-unquoted", Level: "info", Where: c.Where(),
				Message: fmt.Sprintf("Named without a quote, so left out of its sources: %s, whose code was given; the rest, not given, is read at the next run.", strings.Join(c.Unquoted, ", "))})
		}
		p.Decisions = append(p.Decisions, d)
		if extra != nil {
			p.Decisions = append(p.Decisions, *extra)
		}
	}
	p.keepProposed()
	p.summary(role)
	return p, nil
}

// summary says, in the job's summary, what the run did alone and what it
// proposed, issue by issue (ADR-0038); what waits on a person is a filter
// on workline:proposed.
func (p *Plan) summary(role string) {
	for _, d := range p.Decisions {
		switch {
		case d.Mode == Act && d.Act.Ticked != "":
			p.Findings = append(p.Findings, verdict.Finding{Rule: "done-as-accepted", Level: "info", Where: d.Act.Where(),
				Message: strings.TrimSpace(Describe(d.Act, "Closed")) + " Accepted by " + Bare(d.Act.Ticked) + "."})
		case d.Mode == Act:
			p.Findings = append(p.Findings, verdict.Finding{Rule: "done", Level: "info", Where: d.Act.Where(),
				Message: strings.TrimSpace(Describe(d.Act, "Closed"))})
			if d.Act.Do == "order" && d.Act.Priority == 1 && scale.Used.Detected && !scale.Used.Priority.Hidden() {
				// Urgent is set like any level, said apart for a person to
				// see at once (ADR-0040).
				p.Findings = append(p.Findings, verdict.Finding{Rule: "urgent-set", Level: "info", Where: d.Act.Where(),
					Message: p.issues[d.Act.Issue].Title})
			}
		case d.Mode == Propose:
			p.Findings = append(p.Findings, verdict.Finding{Rule: "proposed", Level: "info", Where: d.Act.Where(),
				Message: strings.TrimSpace(Offer(d.Act))})
		}
	}
	// The code an issue is about named in this run, its Scope or question
	// left for that code (codeFirst): the agent lacked it, a needs-input
	// of the engine (ADR-0063, §6), which reads it at the run that
	// follows. None for an issue this run readied, closed or split.
	// A Scope written from code the task gave, the sources naming only
	// that code, settles it too: nothing is left to read (#1089). So does
	// the role's own decision beside its sources, a ready another rule
	// holds or a note to a person: it decided on the code it had, its
	// sources record what the issue is about, it lacks nothing (#2377).
	named, settled := map[int][]string{}, map[int]bool{}
	for _, d := range p.Decisions {
		switch {
		case d.Act.Do == "ready" || d.Act.Do == "close" || d.Act.Do == "split":
			settled[d.Act.Issue] = true
		case d.Mode != Act:
		case d.Act.Do == "sources" && d.Act.Ticked == "" && p.codeFirst[d.Act.Issue] && p.given(d.Act.Issue, d.Act.Sources):
			// Only files the task gave: naming them records what the
			// issue is about, nothing is left to read (#1440).
		case d.Act.Do == "sources" && d.Act.Ticked == "" && p.codeFirst[d.Act.Issue]:
			named[d.Act.Issue] = append(named[d.Act.Issue], d.Act.Sources...)
		case d.Act.Do == "refine" && strings.TrimSpace(d.Act.Scope) != "" && (p.given(d.Act.Issue, p.firstNamed[d.Act.Issue]) || p.readAgain[d.Act.Issue] && p.covered(d.Act.Issue, p.firstNamed[d.Act.Issue])):
			settled[d.Act.Issue] = true
		}
	}
	for _, id := range sortedKeys(named) {
		if !settled[id] && len(named[id]) > 0 && !noted(id, p.config.Notes, len(p.read)) {
			p.Findings = append(p.Findings, verdict.Finding{Rule: verdict.NeedsCode, Level: "info", Where: fmt.Sprintf("#%d", id),
				Message: strings.Join(named[id], ", ")})
		}
	}
	// An issue read that lacks a section and got nothing at all — no
	// draft, no question, no act dropped with its reason —: said, never
	// left in silence.
	acted, moved, refined := map[int]bool{}, map[int]bool{}, map[int]bool{}
	for _, d := range p.Decisions {
		if d.Mode == Off && d.Act.Do == "sources" {
			continue // its code named already, or refused with its reason: no act on it
		}
		acted[d.Act.Issue] = true
		moved[d.Act.Issue] = moved[d.Act.Issue] || d.Mode != Off
		// A kind, an order, a link or a title is no step of its refining:
		// one with nothing else left it as it was (#951).
		refined[d.Act.Issue] = refined[d.Act.Issue] || d.Mode != Off && !slices.Contains(bookkeeping, d.Act.Do)
	}
	for _, id := range p.read {
		// The tester found no test possible, and the run picked no proof
		// nor rewrote it (#815): it waits on a person, said on it, not
		// moved to its tests again unchanged.
		is, ok := p.issues[id]
		if !ok || moved[id] || p.aside(id) {
			continue
		}
		if reason, _, _ := NoTest(forge.Bodies(p.ledger.Notes[id])); NoTestStands(is, forge.Bodies(p.ledger.Notes[id]), role) {
			p.Findings = append(p.Findings, verdict.Finding{Rule: "no-test-waits", Level: "info", Where: fmt.Sprintf("#%d", id),
				Message: "the tester found no test possible, and no proof was picked nor its text rewritten: it waits in refine for a person"})
			if p.Silent == nil {
				p.Silent = map[int]string{}
			}
			p.Silent[id] = NoTestSilent + strings.Join(strings.Fields(reason), " ")
		}
	}
	for _, id := range sortedKeys(p.unread) {
		// A ready held, no scenario the tester reads (#855): said on it,
		// unless something else moved it in this run.
		if _, said := p.Silent[id]; said || moved[id] || p.aside(id) {
			continue
		}
		if p.Silent == nil {
			p.Silent = map[int]string{}
		}
		p.Silent[id] = p.unread[id]
	}
	for _, id := range p.read {
		is, ok := p.issues[id]
		if _, said := p.Silent[id]; said {
			continue
		}
		if !ok || refined[id] || acted[id] && !moved[id] && len(p.drops[id]) == 0 || p.aside(id) {
			continue
		}
		if p.broughtBack(id) {
			// Their comment asked for nothing more, or the agent proposed
			// nothing: the issue stays as they left it.
			p.Findings = append(p.Findings, verdict.Finding{Rule: "set-aside", Level: "info", Where: fmt.Sprintf("#%d", id),
				Message: "a person's comment brought it back and nothing was proposed on it (the agent's note says why): it stays set aside until it changes or someone comments"})
			continue
		}
		if lacks := MissingSections(is, p.ledger.States[id]); len(lacks) > 0 {
			p.Findings = append(p.Findings, verdict.Finding{Rule: "nothing-proposed", Level: "info", Where: fmt.Sprintf("#%d", id),
				Message: fmt.Sprintf("read, and the run wrote no draft nor question; its body holds no text under a heading named %s: read again once it changes or a person comments", strings.Join(lacks, ", "))})
			if p.Silent == nil {
				p.Silent = map[int]string{}
			}
			p.Silent[id] = silentWhy(id, lacks, p.drops[id], p.config.Notes, len(p.read))
		} else if unread, own := ScenariosUnread(is, p.ledger.States[id]); unread && p.config.Tester && !Readied(is) {
			// Complete, but its Validation names no scenario the tester
			// reads, and nothing rewritten nor asked (#1036): held, said
			// on it, never left in refine with no word.
			p.Findings = append(p.Findings, verdict.Finding{Rule: "nothing-proposed", Level: "info", Where: fmt.Sprintf("#%d", id),
				Message: "read, and nothing was rewritten or asked though " + ScenariosNoneSilent + ": it stays in refine, said on it"})
			if p.Silent == nil {
				p.Silent = map[int]string{}
			}
			p.Silent[id] = scenariosUnreadWhy(own)
		}
	}
	// An issue read in full that no kind tells, and the answer gave it
	// none (#895): said, never silent; the light read gives it one.
	if s, ok := p.settings["kind"]; !ok || s.Mode != Off {
		kinded, closed := map[int]bool{}, p.closedInRun()
		for _, d := range p.Decisions {
			if d.Act.Do == "kind" {
				kinded[d.Act.Issue] = true // done, proposed or dropped: said either way
			}
		}
		for _, id := range p.read {
			is, ok := p.issues[id]
			if !ok || kinded[id] || closed[id] || p.aside(id) {
				continue
			}
			if k, _ := KindOf(is.Labels); k != "" {
				continue
			}
			if st := p.ledger.States[id]; st != nil && st.Kind != "" {
				continue // set once; a person's change or removal stands
			}
			p.Findings = append(p.Findings, verdict.Finding{Rule: "kind-missing", Level: "warn", Where: fmt.Sprintf("#%d", id),
				Message: "read in full, and the agent gave it no kind: read for its kind alone, by its title and body, at a later scheduled run"})
		}
	}
	for _, id := range sortedKeys(p.SetAside) {
		p.Findings = append(p.Findings, verdict.Finding{Rule: "set-aside", Level: "info", Where: fmt.Sprintf("#%d", id),
			Message: p.ledger.States[id].LabelOr() + " taken off without a yes: nothing more is proposed until it changes or someone comments"})
	}
	if p.Report != 0 && p.Moved {
		p.Findings = append(p.Findings, verdict.Finding{Rule: "report-closed", Level: "info", Where: fmt.Sprintf("#%d", p.Report),
			Message: "the old report's record moved to each issue's state; the report is closed: what waits on a person bears " + LabelProposed + " (GitLab: workline::proposed)"})
	}
}

// Missing names the required sections an issue's body lacks, or has
// empty, st its product owner's state: the line's word on an issue left
// unrefined (#951). A person's text on top is its Need (NeedOnTop,
// #2554), whatever it opens on.
func Missing(is forge.Issue, st *State) []string { return MissingSections(is, st) }

// missingSections names the required sections an issue's body lacks, or
// has empty; a person's text on top is its Need (NeedOnTop).
func MissingSections(is forge.Issue, st *State) []string {
	var lacks []string
	have := worktext.ByMeaning(is.Body)
	for _, m := range worktext.Required {
		if strings.TrimSpace(have[m].Text) == "" && (m != worktext.Need || !NeedOnTop(is, st)) {
			lacks = append(lacks, worktext.Name(m))
		}
	}
	return lacks
}

// silentMax bounds the agent's note said on an issue, in characters: its
// word posted whole, only a runaway cut.
const silentMax = 6000

// silentWhy is what a read that left an issue with nothing observed: the
// headings its body holds no text under, and the agent's note on it — one naming the issue, or any when
// the run read it alone —, its whitespace folded, clipped.
func silentWhy(id int, lacks, drops, notes []string, read int) string {
	why := fmt.Sprintf("its body holds no text under a heading named %s, and the run wrote no draft nor question for it", And(lacks))
	if len(drops) > 0 {
		why += "; " + strings.Join(drops, "; ")
	}
	names := regexp.MustCompile(fmt.Sprintf(`#%d\b`, id))
	var said []string
	for _, n := range notes {
		if n = strings.Join(strings.Fields(n), " "); n != "" && (read == 1 || names.MatchString(n)) {
			said = append(said, n)
		}
	}
	if note := strings.Join(said, " "); note != "" {
		if r := []rune(note); len(r) > silentMax {
			note = string(r[:silentMax]) + "…"
		}
		why += "; its note: " + note
	}
	return why
}

// noted says whether one of the agent's notes is about an issue: it
// names it, or the run read that issue alone.
func noted(id int, notes []string, read int) bool {
	names := regexp.MustCompile(fmt.Sprintf(`#%d\b`, id))
	return slices.ContainsFunc(notes, func(n string) bool {
		return strings.TrimSpace(n) != "" && (read == 1 || names.MatchString(n))
	})
}

// aside says whether an issue was set aside by a person — workline:proposed
// taken off without a yes — and has not changed since, its body nor a
// person's word on it: nothing is proposed nor done on it (ADR-0038). One
// the run read is not: read while aside, a comment brought it back under
// an older way of reading (BroughtBack) — pre reads no other.
func (p *Plan) aside(id int) bool {
	if p.SetAside[id] {
		return true
	}
	return StillAside(p.ledger.States[id], p.issues[id], p.ledger.Notes[id]) && p.Answers[id] == nil && !slices.Contains(p.read, id)
}

// broughtBack says whether an issue set aside was read only for a
// person's comment, its body as it was: nothing decided on it, it stays
// set aside.
func (p *Plan) broughtBack(id int) bool {
	st := p.ledger.States[id]
	return st != nil && st.Aside != "" && st.Aside == BodyDigest(p.issues[id].Body) && slices.Contains(p.read, id)
}

// labelOr is the label the role set, or its usual name.
func (s *State) LabelOr() string {
	if s != nil && s.Label != "" {
		return s.Label
	}
	return LabelProposed
}

// tickedAct is the act an accepted intention stands for: the proposal the
// issue's state holds under its key, its issue bearing workline:accepted,
// as the forge says; or why it is not done.
func (p *Plan) tickedAct(c Proposal) (Proposal, string) {
	key := c.Key()
	if !Accepted(p.issues[c.Issue]) {
		return c, "its issue does not bear " + LabelAccepted + ", as the forge says"
	}
	for _, q := range p.Record.Proposed {
		if q.ID() == key && q.Doable() {
			act := *q.Proposal
			act.Ticked = c.Ticked
			p.ticked[key] = true
			return act, ""
		}
	}
	if c.Do == "ready" {
		return c, "" // the drafts accepted: ready, as the engine checks it
	}
	if c.Do == "close" && c.Parent {
		return c, fmt.Sprintf("no closing of #%d is proposed, and a yes left on a parent never stands for one", c.Issue)
	}
	return c, "no such proposal in its issue's state"
}

// keepProposed carries over the acts proposed by earlier runs whose issue
// is still open and not set aside, that this run did not decide again nor
// a person accept, then adds this run's: a proposal stays on its issue
// until a person settles it. An issue to open (an import's, past its cap)
// is not kept: the import finds it again.
func (p *Plan) keepProposed() {
	decided := map[string]bool{}
	for _, d := range p.Decisions {
		if d.Mode != Off {
			decided[d.Act.Key()] = true
		}
	}
	// The day each was first proposed: kept while it stays, carried to the
	// same act decided again; one with none gets today's.
	since := map[string]string{}
	for _, q := range p.Record.Proposed {
		since[q.ID()] = q.Since
	}
	var kept []Pending
	for _, q := range p.Record.Proposed {
		if q.Since == "" {
			q.Since = today()
		}
		key := q.ID()
		settled := q.Key != "" || q.Issue <= 0 || !p.open[q.Issue] || p.SetAside[q.Issue]
		switch {
		case p.ticked[key]:
			settled = true // a person's yes, done or said why not
		case Accepted(p.issues[q.Issue]):
			settled = true // a yes to the issue: its proposals are done, or left
		case (q.Capped || q.Undrafted()) && slices.Contains(p.read, q.Issue):
			settled = true // read again: the agent decided it anew, or not at all
		}
		if !settled && !decided[key] {
			kept = append(kept, q)
		}
	}
	for _, d := range p.Decisions {
		held := d.Mode == Off && d.Capped && d.Act.Do == "ask" // asked at a later run (Held)
		if (d.Mode == Propose || held) && d.Act.Do != "open" && d.Act.Issue > 0 {
			act := d.Act
			q := Pending{Issue: d.Act.Issue, Act: d.Act.Kind(), Line: Describe(d.Act, "Close"), Capped: d.Capped, Proposal: &act}
			if q.Since = since[q.ID()]; q.Since == "" {
				q.Since = today()
			}
			kept = append(kept, q)
		}
	}
	p.Record.Proposed = kept
}

// readRecord reads what the role holds from each open issue's state, and
// an earlier engine's report the first time; it looks for wrong closings
// — an issue the role closed, open again — and the acts a person undid:
// each proposed on its issue from then on, and a kind undone too often
// proposed everywhere (ADR-0038, amended).
func (p *Plan) readRecord(f forge.Backlog, role string) error {
	open, err := f.Issues()
	if err != nil {
		return err
	}
	p.open, p.seen, p.issues, p.ticked, p.added = map[int]bool{}, map[string]bool{}, map[int]forge.Issue{}, map[string]bool{}, map[int][]int{}
	for _, is := range open {
		p.open[is.ID] = true
		p.issues[is.ID] = is
		p.bodies = append(p.bodies, is.Body)
	}
	// Where the project keeps each axis, as its settings ask (ADR-0040):
	// the values read and checked there; pre said it once.
	scheme, _, err := Where(f, p.config, open)
	if err != nil {
		return err
	}
	scale.Use(scheme)
	var scope []int // a run an event woke for one issue reads its record alone (#804)
	if len(p.config.Scope) > 0 {
		scope = p.config.Scope
	}
	if p.ledger, err = ReadLedger(f, role, open, scope); err != nil {
		return err
	}
	for _, is := range open {
		if scope != nil && !slices.Contains(scope, is.ID) && slices.Contains(is.Labels, ProposedLabel(f)) {
			p.Elsewhere++
		}
	}
	p.Report = p.ledger.Report
	p.Visit = sortedKeys(p.ledger.States)
	p.SetAside = map[int]bool{}
	for id := range p.ledger.Aside {
		p.SetAside[id] = true
	}
	if p.Report != 0 {
		if err := p.ledger.Broken; err != nil {
			// What the old report recorded cannot be read: it stays open,
			// for a person; nothing of it moves.
			p.Findings = append(p.Findings, verdict.Finding{Rule: "record-broken", Level: "warn", Where: fmt.Sprintf("#%d", p.Report),
				Message: "the old report's record does not read (" + err.Error() + "): it is left open, nothing of it moved to the issues"})
		} else {
			p.Moved = true
		}
	}
	p.Record = p.ledger.Record
	p.Record.Proposed = slices.Clone(p.ledger.Record.Proposed)
	var kept []Closing
	for _, c := range p.Record.Closed {
		if !p.open[c.Issue] {
			kept = append(kept, c)
			continue
		}
		p.Record.Wrong = append(p.Record.Wrong, c)
		p.Findings = append(p.Findings, verdict.Finding{Rule: "wrong-closing", Where: fmt.Sprintf("#%d", c.Issue),
			Message: fmt.Sprintf("closed by the role (%s), open again: %s is proposed on it from now on", c.Act, c.Act)})
	}
	p.Record.Closed = kept
	// Any other act of the role's a person undid: that kind proposed on
	// its issue, as a closing reopened (ADR-0026; ADR-0038, amended).
	p.Record.Done = slices.Clone(p.ledger.Standing)
	for _, u := range p.ledger.Undone {
		if u.Day == "" {
			u.Day = today()
		}
		p.Record.Undone = append(p.Record.Undone, u)
		p.Findings = append(p.Findings, verdict.Finding{Rule: "undone", Where: fmt.Sprintf("#%d", u.Issue),
			Message: fmt.Sprintf("%s: %s is proposed on #%d from now on", u.Evidence, u.Act, u.Issue)})
	}
	p.Record.Propose = demoted(p.Record.Undone, p.Record.Wrong, p.config.UndoneMax)
	for _, kind := range p.Record.Propose {
		p.Findings = append(p.Findings, verdict.Finding{Rule: "demoted", Level: "warn",
			Message: fmt.Sprintf("%s: undone %d times or more by people, across the issues: proposed on every issue, never done alone, until fewer stand (undone-max)", kind, max(p.config.UndoneMax, 1))})
	}
	return nil
}

// check says why a closing cannot be done, as a finding's rule and
// message, or nothing.
func (p *Plan) check(f forge.Backlog, repo, role string, c *Proposal) (rule, why string) {
	if c.Do == "open" {
		// An issue opened from a file: its text is the file's, quoted, never
		// written by the agent; opened once.
		if t := strings.TrimSpace(c.Title); t == "" || len(t) > 120 || strings.Contains(t, "\n") {
			return "open-title", "an issue's title is one line, 120 characters at most"
		}
		if c.Quote == nil || c.Quote.Path == "" || strings.TrimSpace(c.Quote.Text) == "" {
			return "no-quote", "an issue opened from a file quotes its text: {path, text}"
		}
		if !p.found(f, repo, *c.Quote) {
			return "no-quote", fmt.Sprintf("the quote is not found in %s", c.Quote.Path)
		}
		key := forge.Marker(ImportKey(*c.Quote))
		if p.seen[key] || slices.ContainsFunc(p.bodies, func(b string) bool { return strings.Contains(b, key) }) {
			return "already-open", "an open issue already holds this text"
		}
		p.seen[key] = true
		return "", ""
	}
	if is, ok := p.issues[c.Issue]; ok && c.Issue != p.Report && Tracking(is, role) {
		// The weekly sample, a role's issue kept in place: workline's own
		// work, never the backlog's (#429).
		return "workline-issue", fmt.Sprintf("#%d is one workline keeps for its own work: nothing is done nor proposed on it", c.Issue)
	}
	if rule, why := p.checkAgreed(f, role, c); rule != "" {
		return rule, why
	}
	if rule, why := p.checkRefining(f, repo, role, c); rule != "" {
		return rule, why
	}
	if c.Do == "split" && f != nil {
		if err := p.markAsked(f, *c); err != nil {
			return "no-notes", fmt.Sprintf("the comments of #%d could not be read, to know whether a person asked a split: %v", c.Issue, err)
		}
	}
	if rule, why := p.checkSplitRename(repo, c); rule != "" {
		return rule, why
	}
	if rule, why := p.checkDepend(c); rule != "" {
		return rule, why
	}
	if rule, why := p.checkUndepend(c); rule != "" {
		return rule, why
	}
	if rule, why := p.checkBlocked(c); rule != "" {
		return rule, why
	}
	if rule, why := p.checkAssume(f, role, c); rule != "" {
		return rule, why
	}
	if c.Do == "unready" {
		is, ok := p.issues[c.Issue]
		switch {
		case !ok || c.Issue == p.Report:
			return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
		case !Readied(is):
			return "unready-not-ready", fmt.Sprintf("#%d is not %s: nothing to move back", c.Issue, LabelReady)
		}
	}
	if c.Do == "milestone" || c.Do == "order" || c.Do == "effort" {
		// Ordering says nothing of an issue's truth: no quote, its state
		// readable all the same.
		is, ok := p.issues[c.Issue]
		if !ok {
			return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
		}
		c.Before = Before(is)
		switch {
		case c.Do == "effort":
			// An effort is estimated only on code this run read (ADR-0040),
			// where the project keeps it.
			c.Had, c.Before = Effort(is), scale.EffortValue(Effort(is))
			switch {
			case !scale.Effort.Valid(c.Effort):
				return "effort-level", fmt.Sprintf("an effort is a level from 1, the lightest (hours), to %d (weeks)", scale.Effort.Count())
			case !scale.Used.Detected || scale.Used.Effort.Said == "":
				return "effort-nowhere", "the setting `effort` is unset: where the project keeps an effort is not known"
			case c.Ticked == "" && !slices.Contains(p.config.CodeRead, c.Issue):
				return "effort-unread", "its code was not read in this run: an effort is estimated only on the code it names"
			}
			if rule, why := Placeable(scale.Used.Effort, is, c.Effort); rule != "" {
				return rule, why
			}
		case c.Do == "order" && !scale.Priority.Valid(c.Priority):
			return "priority-level", fmt.Sprintf("a priority is a level from 1, the most pressing, to %d", scale.Priority.Count())
		case c.Do == "order":
			c.Had = Priority(is)
			if rule, why := Placeable(scale.Used.Priority, is, c.Priority); rule != "" {
				return rule, why
			}
		case c.From != "" && (c.From != is.Milestone || !Released(repo, c.From)):
			return "not-slipped", fmt.Sprintf("#%d is not in the released milestone %q", c.Issue, c.From)
		case c.From != "" && c.Milestone == "":
			// slipped, no milestone to move it to: proposed
		default:
			if t := strings.TrimSpace(c.Milestone); t == "" || len(t) > 60 || strings.ContainsAny(t, "\n") {
				return "milestone-title", "a milestone is a title of one line, 60 characters at most"
			}
		}
	} else if c.Do == "kind" {
		if rule, why := p.checkKind(f, c, nil); rule != "" {
			return rule, why
		}
	} else if c.Do == "size" {
		if rule, why := p.checkSize(c, nil); rule != "" {
			return rule, why
		}
	} else if c.Do == "sources" {
		if rule, why := checkSources(repo, *c); rule != "" {
			return rule, why
		}
		if st := p.ledger.States[c.Issue]; st != nil && len(st.Sources) > 0 && !slices.ContainsFunc(c.Sources, func(s string) bool { return !slices.Contains(st.Sources, s) }) {
			// Only code its state names already: nothing new to read
			// (#951); whether it was given whole is the run's input-cut. Said, never a refusal the
			// issue is held on.
			return "sources-same", fmt.Sprintf("#%d names %s already, sources its state records: nothing new to read", c.Issue, strings.Join(c.Sources, ", "))
		}
	} else if c.Do == "close" && !slices.Contains(closeReasons, c.Reason) && (!c.Parent || c.Reason != "completed") {
		return "close-reason", fmt.Sprintf("not closed: the role closes a duplicate, an issue the code made obsolete, or proposes one as not planned; %q is none of them", c.Reason)
	}
	if c.Reason == "duplicate" && (c.DuplicateOf <= 0 || c.DuplicateOf == c.Issue) {
		return "close-reason", "a duplicate names its original (duplicate-of)"
	}
	comments, err := f.Comments(forge.Target{Kind: "issue", ID: c.Issue})
	if err != nil {
		return "no-state", err.Error()
	}
	st, found, err := ReadState(comments, role)
	switch {
	case !found && slices.Contains(p.read, c.Issue):
		// A person's issue opened since the role's last run, read in this
		// one: pre wrote its first state, applied before any act
		// (ADR-0018, amended).
		st, err = &State{}, nil
	case !found:
		return "no-state", "the issue has no state comment yet: it is not acted on before the engine has one"
	}
	if err != nil {
		return "state-broken", "the issue's state comment does not read (" + err.Error() + "): nothing is written on it"
	}
	if c.Do == "order" {
		set := PriorityLabels(p.issues[c.Issue])
		switch {
		case scale.Used.Detected && st.Priority != 0:
			// Set once, never estimated again, so Next does not move on a
			// night its issues did not (ADR-0040); a person's change or
			// clearing since stands.
			return "priority-once", fmt.Sprintf("the role set its priority once already (%s): never estimated again; a person's change or clearing stands", onceSaid(st.Priority, scale.Said))
		case (len(set) != 0 || st.Priority != 0) && (len(set) != 1 || set[0] != st.Priority):
			return "priority-kept", "its priority was set by a person (a value the role did not set, or took off): it is kept"
		case len(set) == 1 && set[0] == c.Priority:
			return "priority-same", fmt.Sprintf("it has %s already", scale.Said(c.Priority))
		}
	}
	if c.Do == "effort" {
		// Only an empty value is written, once: a person's value, or the
		// role's they changed or cleared, stands (ADR-0040).
		switch set := EffortLabels(p.issues[c.Issue]); {
		case st.Effort != 0:
			return "effort-once", fmt.Sprintf("the role estimated its effort once already (%s): never again; a person's change or clearing stands", onceSaid(st.Effort, scale.Effort.Name))
		case len(set) > 0:
			return "effort-kept", "its effort was set by a person: it is kept"
		}
	}
	if c.Do == "kind" {
		if rule, why := p.checkKind(f, c, st); rule != "" {
			return rule, why
		}
	}
	if c.Do == "size" {
		if rule, why := p.checkSize(c, st); rule != "" {
			return rule, why
		}
	}
	if c.Do == "ready" && p.config.SpecReview {
		// The reviewer reads the spec first (#128): held while it has not
		// read the body as it is, or an important finding is open.
		// A bug's ready `too-big` is the way to the split an over-budget
		// review waits for: split once its tests are written, each part
		// read by the reviewer (#2551).
		if rule, why := SpecHold(p.issues[c.Issue], comments); rule != "" &&
			(rule != SpecOverBudget || !c.TooBig || p.splitAfterTests(p.issues[c.Issue], *c) != "") {
			return rule, why
		}
	}
	if author := p.issues[c.Issue].Author; c.Do == "ask" && Bot(author) {
		// Nobody answers a bot's issue: what it lacks is the project's to
		// say (#429).
		return "reporter-bot", fmt.Sprintf("opened by a bot, @%s: nobody to ask", author)
	}
	if c.Do == "ask" || c.ToReporter {
		rule, why, left := conversation(role, comments, c)
		if rule == "asked-before" && p.holdAnswer(p.issues[c.Issue]) {
			// Its reporter answered it (#2781): their answer held, read
			// once more at the next run, never a park with no status.
			why += "; its answer is read once more"
			if p.HeldAsk == nil {
				p.HeldAsk = map[int]string{}
			}
			p.HeldAsk[c.Issue] = left[0]
		}
		if rule != "" {
			return rule, why
		}
		// Only the question asked before is dropped, never the act: its
		// drafts, its other questions written — said once it is decided.
		c.LeftOut = left
	}
	switch {
	case c.Do == "close" && c.Ticked == "" && !c.Parent && len(SplitInto(p.issues[c.Issue], st)) > 0:
		return "parent-accepted-by-a-person", fmt.Sprintf("#%d is split into %s: the role never closes a parent; a person accepts it, from what its parts delivered (ADR-0029)", c.Issue, IssueList(SplitInto(p.issues[c.Issue], st)))
	case c.Do == "split" && len(st.Split) > 0:
		return "already-split", fmt.Sprintf("it was split already, into %s: an issue is split once", IssueList(st.Split))
	case c.Do == "rename" && st.Title != "" && st.Title != p.issues[c.Issue].Title:
		return "title-kept", "its title was set by a person after the role's: it is kept"
	}
	if c.Do == "keep" {
		return p.checkKeep(f, repo, role, st, c)
	}
	if c.Do == "close" && c.Parent {
		if rule, why := p.checkParent(c.Issue, st); rule != "" {
			return rule, why // its parts' comment is the evidence, a person's yes the act (ADR-0029, amended)
		}
		p.bugParent(c, st)
		return "", ""
	}
	if c.Do == "milestone" || c.Do == "order" || c.Do == "effort" || c.Do == "kind" || c.Do == "size" || c.Do == "refine" || c.Do == "ready" || c.Do == "unready" || c.Do == "unblock" || c.Do == "blocked" || c.Do == "ask" || c.Do == "assume" || c.Do == "split" || c.Do == "rename" || c.Do == "depend" || c.Do == "undepend" {
		return "", "" // writing a plan or asking says nothing of the issue's truth: no quote
	}
	if c.Do == "sources" && (c.Quote == nil || strings.TrimSpace(c.Quote.Text) == "") {
		// Named outside the code given, nothing of it to quote (#951,
		// #980): the issue is read again with that code, at the next run.
		// Each such file on its own (#1151): one its state names already
		// stays; one shown, new to it, wants its quote, and is left out
		// without one.
		if unshown, shown := p.unshown(repo, c.Issue, c.Sources); len(unshown) > 0 {
			var had []string
			if st := p.ledger.States[c.Issue]; st != nil {
				had = st.Sources
			}
			kept := slices.DeleteFunc(slices.Clone(c.Sources), func(s string) bool {
				return slices.Contains(shown, s) && !slices.ContainsFunc(had, func(h string) bool { return RepoPath(h) == RepoPath(s) })
			})
			c.Unquoted = slices.DeleteFunc(slices.Clone(shown), func(s string) bool { return slices.Contains(kept, s) })
			c.Quote, c.Sources = nil, kept
			return "", ""
		}
	}
	if c.Quote == nil || strings.TrimSpace(c.Quote.Text) == "" {
		return "no-quote", "nothing done: no evidence quoted from the code or an issue"
	}
	p.hearsay = false
	if !p.found(f, repo, *c.Quote) {
		return "no-quote", fmt.Sprintf("nothing done: the words quoted as evidence, %q, are not where it says", c.Quote.Text)
	}
	c.Hearsay = p.hearsay
	if c.Reason == "obsolete" {
		return p.checkObsolete(f, repo, role, st, c)
	}
	return "", ""
}

// checkParent holds a closing marked parent to what the mark claims, at
// its proposal and again at a person's yes (ADR-0029, amended): the
// issue was split — parts in the forge's relation, its task list or the
// role's split — and every part is closed now, none open again.
func (p *Plan) checkParent(id int, st *State) (rule, why string) {
	parts := SplitInto(p.issues[id], st)
	if len(parts) == 0 {
		return "parent-not-split", fmt.Sprintf("#%d has no parts: a closing for its parts closed is only a split parent's", id)
	}
	var open []int
	for _, n := range parts {
		if p.open[n] {
			open = append(open, n)
		}
	}
	if len(open) > 0 {
		return "parent-part-open", fmt.Sprintf("#%d's part %s is open: it is closed once all its parts are, a person's yes then", id, IssueList(open))
	}
	return "", ""
}

// bugParent reads a bug's parent's closing against the tester's proof of
// its reporter's symptom (#1212): green on the default branch once all
// its parts were closed, c.Symptom says it, the closing done alone past
// cautious; otherwise why it stays a person's is added to c.Why (a
// person's yes: to c.Symptom, its tests not merged, #2379). A
// feature's or a task's parent is left as it is: proposed.
func (p *Plan) bugParent(c *Proposal, st *State) {
	c.Symptom = ""
	if kind, _ := KindOf(p.issues[c.Issue].Labels); kind != KindBug {
		return
	}
	why := "no reproduction test of its own was run on the default branch: the tester writes it on the bug's Draft before its split"
	if p.config.Symptom != nil {
		s, found, err := p.config.Symptom(c.Issue)
		switch {
		case err != nil:
			why = "the tester's proof of its symptom could not be read (" + err.Error() + ")"
		case found:
			if why = s.Proves(SplitInto(p.issues[c.Issue], st)); why == "" {
				c.Symptom = s.Said()
				return
			}
		}
	}
	if c.Ticked != "" {
		c.Symptom = "its reproduction tests were not merged, unproven: " + why
		return
	}
	c.Why = strings.TrimSuffix(strings.TrimSpace(c.Why), ".") + "; its closing is a person's: " + why
}

// unshown splits sources into the code the run did not give for an
// issue, each path neither in, nor holding, one its state or its title
// and body name, and the code it gave. A quote is asked only of code the
// agent was shown (#980): one given a file the issue is not about names
// its code from the repository's folders, as one given no code does;
// one shown a file that calls into another names that other unquoted
// (#1151).
func (p *Plan) unshown(repo string, id int, sources []string) (unshown, shown []string) {
	var given []string
	if st := p.ledger.States[id]; st != nil {
		given = append(given, st.Sources...)
	}
	is := p.issues[id]
	given = append(given, PathsIn(repo, is.Title+"\n"+is.Body)...)
	for _, src := range sources {
		s := RepoPath(src)
		if slices.ContainsFunc(given, func(g string) bool {
			g = RepoPath(g)
			return holds(s, g) || holds(g, s)
		}) {
			shown = append(shown, src)
		} else {
			unshown = append(unshown, src)
		}
	}
	return unshown, shown
}

// given says whether this run gave the agent the code of each source
// named for an issue, a file each (CodeGiven): naming it is no reason
// to read the issue again (#1089).
func (p *Plan) given(id int, sources []string) bool {
	files := p.config.CodeGiven[id]
	return len(sources) > 0 && !slices.ContainsFunc(sources, func(s string) bool {
		s, _, _ = strings.Cut(RepoPath(s), "#")
		return !slices.Contains(files, s)
	})
}

// scopeRead says whether a Scope written at a run again for the code its
// issue named stands on the code given (#1433): each file it names given,
// or its paths marked a guess (`Guessed:`), which holds nothing back
// (#970). A module folder named is given by its files, cut or not: the
// Scope's own files are what must have been read.
func (p *Plan) scopeRead(repo string, c Proposal) bool {
	files := p.config.CodeGiven[c.Issue]
	if !p.config.RunAgain || !slices.Contains(p.config.Scope, c.Issue) || len(files) == 0 {
		return false
	}
	if worktext.Guessed(c.Scope) {
		return true
	}
	read := 0
	for _, m := range PathLike.FindAllString(c.Scope, -1) { // every path, never PathsIn's first few
		if n := RepoPath(m); strings.Contains(n, "/") && InCommit(repo, n) {
			if !slices.Contains(files, n) {
				return false
			}
			read++
		}
	}
	return read > 0
}

// covered says whether each source named for an issue is a file this run
// gave, or a folder a file given lies below: what a Scope standing on the
// code given (scopeRead) settles, nothing left to read (#1433).
func (p *Plan) covered(id int, sources []string) bool {
	files := p.config.CodeGiven[id]
	return !slices.ContainsFunc(sources, func(s string) bool {
		s = RepoPath(s)
		return !slices.ContainsFunc(files, func(f string) bool { return holds(s, f) })
	})
}

// noCodeGiven says whether the run gave no code for an issue: its state
// names no sources, nor its title and body a file of the commit — the
// task listed the repository's folders, nothing to quote from.
func (p *Plan) noCodeGiven(repo string, id int) bool {
	if st := p.ledger.States[id]; st != nil && len(st.Sources) > 0 {
		return false
	}
	is := p.issues[id]
	return len(PathsIn(repo, is.Title+"\n"+is.Body)) == 0
}

// scopeUnread says why a refine's Scope is left out, "" when it is not:
// no code of the issue was given in this run, or the run names other code
// for it — a Scope written now would name paths not read (#970).
func (p *Plan) scopeUnread(repo string, c Proposal) string {
	if c.Ticked != "" || strings.TrimSpace(c.Scope) == "" {
		return ""
	}
	if p.config.RunAgain && slices.Contains(p.config.Scope, c.Issue) && p.codeFirst[c.Issue] && p.given(c.Issue, p.firstNamed[c.Issue]) {
		// Run again for the code it said it lacked, each file it names
		// given this time, whole or in part: its Scope is written from
		// that code (#1146). A first run's stays left out (#970).
		return ""
	}
	// The code pre gave whole (CodeRead) counts too: files a comment
	// names, as the developer's ask for its Scope does (#921); so does a
	// run again for the code it named whose Scope stands on the files
	// given, module folders named, cut or not, its state keeping no
	// source (#1433).
	again := p.scopeRead(repo, c)
	if again {
		if p.readAgain == nil {
			p.readAgain = map[int]bool{}
		}
		p.readAgain[c.Issue] = true
	}
	given := slices.Contains(p.config.CodeRead, c.Issue) || !p.noCodeGiven(repo, c.Issue) || again
	if !given || p.codeFirst[c.Issue] && !p.given(c.Issue, p.firstNamed[c.Issue]) && !again {
		return fmt.Sprintf("its %[1]s was left out: no code of #%[2]d was given in this run, so its paths would be a guess. The code they name is read at the next run, and its %[1]s is written from that code", worktext.Name(worktext.Scope), c.Issue)
	}
	return ""
}

// checkKeep checks keeping an announced issue open: an announcement must
// be waiting on it.
func (p *Plan) checkKeep(f forge.Backlog, repo, role string, st *State, c *Proposal) (rule, why string) {
	o, err := p.obsoleteOn(f, repo, role, st, c.Issue)
	if err != nil {
		return "no-state", err.Error()
	}
	if o.Announcement == nil {
		return "not-announced", "no announcement as obsolete waits on it"
	}
	if strings.TrimSpace(c.Why) == "" {
		c.Why = o.Keep
	}
	q := o.Announcement.Quote
	c.Quote, c.Announced = &q, o.Announcement.Announced
	return "", ""
}

// checkSources checks the code a `sources` names for an issue: 1 to
// maxSources files the commit holds, the line quoted from one of them.
func checkSources(repo string, c Proposal) (rule, why string) {
	if len(c.Sources) == 0 || len(c.Sources) > maxSources {
		return "sources-unknown", fmt.Sprintf("could not tell which code #%d is about (1 to %d files named): nothing changed; add a %s naming them, or leave it", c.Issue, maxSources, worktext.Name(worktext.Scope))
	}
	for _, s := range c.Sources {
		path, _, _ := strings.Cut(s, "#")
		if exec.Command("git", "-C", repo, "cat-file", "-e", "HEAD:"+path).Run() != nil {
			return "sources-unknown", fmt.Sprintf("could not tell which code #%d is about: %s, named for it, is not in the repository; nothing changed", c.Issue, path)
		}
	}
	if c.Quote != nil && c.Quote.Path != "" && !slices.ContainsFunc(c.Sources, func(s string) bool { return holds(s, c.Quote.Path) }) {
		return "no-quote", "the line quoted to show its code is from none of the files named: nothing changed"
	}
	return "", ""
}

// plain decides whether a refine takes the issue's text on top into the
// Need it drafts (ADR-0039, amended): a role's text no person edited
// (RolesTop), never on an outsider's issue proposed in a comment. A
// proposal a person said yes to is done as they read it: taken only if it
// said so, and the text still the role's. A description given apart, as
// an earlier engine asked, is left out, said.
func (p *Plan) plain(is forge.Issue, st *State, c *Proposal) {
	if strings.TrimSpace(c.Description) != "" {
		c.Description = ""
		p.Findings = append(p.Findings, verdict.Finding{Rule: "description-kept", Level: "info", Where: c.Where(),
			Message: fmt.Sprintf("its description is left as it is: a role's text on top is taken into the %s it drafts, never rewritten apart", worktext.Name(worktext.Need))})
	}
	said := c.Lift
	c.Lift = false
	if strings.TrimSpace(c.Need) != "" && !c.ToReporter {
		roles, _ := RolesTop(is, st)
		c.Lift = roles && (said || !yes(*c))
	}
}

// yes says whether a refine is a person's yes to what was proposed: a
// label accepting it (Ticked), or the reporter's reply agreeing (Agreed).
// Its drafts are written as they read them.
func yes(c Proposal) bool { return c.Ticked != "" || c.Agreed != "" }

// repeats leaves out each draft of a refine that says again what is above
// it (ADR-0039, amended): a Need draft over a person's text on top; an
// example or a bug's steps against all above them, as the issue will read
// — the text on top, unless taken into the Need, and the Need. Past the
// role's repeated-percent-max, not written, said on the issue. How a
// person accepts it restates the case by design: never compared. A
// person's text is only read, and what they said yes to written whole.
func (p *Plan) repeats(is forge.Issue, st *State, c *Proposal) {
	if yes(*c) {
		return // measured when proposed: what a person said yes to is written whole
	}
	limit := p.config.RepeatedPercent
	if limit <= 0 {
		limit = RepeatedPercentMax
	}
	have := worktext.ByMeaning(is.Body)
	written := func(m worktext.Meaning) bool { // a draft this refine writes in the body
		return strings.TrimSpace(c.Text(m)) != "" && !worktext.Has(c.Refused, m) &&
			(strings.TrimSpace(have[m].Text) == "" || worktext.Has(c.Revise, m))
	}
	drop := func(m worktext.Meaning, n int) {
		name := Named(nil, m)
		if s, ok := have[m]; ok {
			name = s.Heading
		}
		switch m {
		case worktext.Need:
			c.Need = ""
		case worktext.Example:
			c.Example = ""
		case worktext.Steps:
			c.Steps = ""
		}
		c.Repeated = append(c.Repeated, name)
		p.Findings = append(p.Findings, verdict.Finding{Rule: "repeated", Level: "info", Where: c.Where(),
			Message: fmt.Sprintf("its %s draft was not written: %d%% of its words are said above it already, past %d (repeated-percent-max)", name, n, limit)})
	}
	c.Repeated = nil
	top := DescriptionOf(is.Body)
	if written(worktext.Need) && NeedOnTop(is, st) {
		if n := Repeated(c.Need, top); n > limit {
			drop(worktext.Need, n)
		}
	}
	need := have[worktext.Need].Text
	if written(worktext.Need) {
		need = c.Need
	}
	above := StripDrafts(need)
	if !c.Lift || !written(worktext.Need) {
		above = top + "\n\n" + above
	}
	for _, m := range []worktext.Meaning{worktext.Example, worktext.Steps} {
		if !written(m) {
			continue
		}
		if n := Repeated(c.Text(m), above); n > limit {
			drop(m, n)
		}
	}
}

// readable makes the sections a refine writes readable to a person, as
// the engine can tell (write.go): each decision cited bare linked to its
// page, each closed issue cited said closed.
func (p *Plan) readable(f forge.Backlog, repo string, c *Proposal) error {
	if f == nil {
		return nil
	}
	if p.pages == nil {
		p.pages = &[2]string{forge.FilePages(f), forge.IssuePages(f)}
		p.decisions = Decisions(repo)
	}
	files, issues := p.pages[0], p.pages[1]
	for _, t := range []*string{&c.Need, &c.Example, &c.Steps, &c.Verification, &c.Validation, &c.Scope} {
		*t = LinkDecisions(*t, files, p.decisions)
		if !slices.ContainsFunc(CitedIssues(*t, issues), func(n int) bool { return !p.open[n] }) {
			continue
		}
		if p.closed == nil {
			all, err := f.AllIssues()
			if err != nil {
				return err
			}
			p.closed = map[int]bool{}
			for _, is := range all {
				p.closed[is.ID] = is.Closed
			}
		}
		*t = MarkClosed(*t, issues, p.closed)
	}
	return nil
}

// holds says whether a source named for an issue's code holds the file a
// quote is from: that file, with an anchor or not, or a folder it is in
// (#392).
func holds(source, file string) bool {
	s, _, _ := strings.Cut(source, "#")
	s = strings.TrimSuffix(s, "/")
	return s != "" && (s == file || strings.HasPrefix(file, s+"/"))
}

// found says whether a quote is there, as written but for spaces: in a file
// at the commit the run is on, or in an issue's body or comments.
func (p *Plan) found(f forge.Backlog, repo string, q Quote) bool {
	want := Squeeze(q.Text)
	var where []string
	switch {
	case q.Path != "":
		out, err := exec.Command("git", "-C", repo, "show", "HEAD:"+q.Path).Output()
		if err != nil {
			return false
		}
		where = []string{string(out)}
	case q.Issue > 0:
		fi, ok := f.(forge.Forge)
		if !ok {
			return false
		}
		is, err := fi.Issue(q.Issue)
		if err != nil {
			return false
		}
		notes, _ := f.Notes(forge.Target{Kind: "issue", ID: q.Issue})
		where = []string{is.Title, is.Body}
		for _, n := range Counted(notes, *is) {
			where = append(where, n.Body)
		}
		if !slices.ContainsFunc(where, func(w string) bool { return strings.Contains(Squeeze(w), want) }) {
			// Only in a comment by someone outside the project, a bot's
			// or a stranger's: their word alone (ADR-0038).
			p.hearsay = slices.ContainsFunc(forge.Bodies(notes), func(w string) bool { return strings.Contains(Squeeze(w), want) })
			return p.hearsay
		}
	}
	for _, w := range where {
		if strings.Contains(Squeeze(w), want) {
			return true
		}
	}
	return false
}

func Squeeze(s string) string { return strings.Join(strings.Fields(s), " ") }

// describe says one closing in a line, its evidence quoted.
func Describe(c Proposal, verb string) string {
	if c.Do == "open" {
		v := "Opened"
		if verb == "Close" {
			v = "Open"
		}
		return fmt.Sprintf("%s %q, from %s.", v, c.Title, c.Quote.Path)
	}
	if c.Do == "milestone" && c.Milestone == "" {
		return fmt.Sprintf("Move #%d out of the milestone %q, released: no open milestone to move it to. %s", c.Issue, c.From, strings.TrimSpace(c.Why))
	}
	if c.Do == "milestone" {
		return fmt.Sprintf("Put #%d in the milestone %q (was: %s): %s", c.Issue, c.Milestone, c.Before, strings.TrimSpace(c.Why))
	}
	if c.Do == "order" {
		return fmt.Sprintf("Set #%d's priority to %s (was: %s): %s", c.Issue, scale.Value(c.Priority), c.Before, strings.TrimSpace(c.Why))
	}
	if c.Do == "effort" {
		return fmt.Sprintf("Set #%d's effort to %s (was: %s): %s", c.Issue, scale.EffortValue(c.Effort), c.Before, strings.TrimSpace(c.Why))
	}
	done := verb != "Close"
	if !done && c.Spent {
		// The rounds spent: a person's to settle, with the reporter.
		what := "would ask: " + strings.TrimSpace(c.Questions)
		if c.Do == "refine" {
			what = "would propose its refined text again. " + strings.TrimSpace(c.Why)
		}
		return fmt.Sprintf("Settle #%d with its reporter, written to %d times already: answer them, refine it, or close it. The product owner %s", c.Issue, c.Round-1, what)
	}
	switch c.Do {
	case "size":
		return fmt.Sprintf("%s #%d `%s`: %s Every size target of its runs ×%d. Wrong? Take the label off; the role does not grant it again.", map[bool]string{true: "Granted", false: "Grant"}[done], c.Issue, TierLabel(c.Tier), strings.TrimSuffix(strings.TrimSpace(c.Why), ".")+".", TierFactor(c.Tier))
	case "kind":
		return fmt.Sprintf("%s #%d `%s`, a %s: %s Wrong? Change the label; the role does not set it again.", map[bool]string{true: "Labelled", false: "Label"}[done], c.Issue, c.KindLabel, c.IssueKind, strings.TrimSpace(c.Why))
	case "rename":
		return fmt.Sprintf("%s #%d from %q to %q: %s", map[bool]string{true: "Renamed", false: "Rename"}[done], c.Issue, c.Before, strings.TrimSpace(c.Title), strings.TrimSpace(c.Why))
	case "split":
		var titles []string
		for _, ch := range c.Into {
			titles = append(titles, fmt.Sprintf("%q", strings.TrimSpace(ch.Title)))
		}
		return fmt.Sprintf("Split #%d into %d issues: %s. %s", c.Issue, len(c.Into), strings.Join(titles, ", "), strings.TrimSpace(c.Why))
	case "refine":
		if c.ToReporter {
			return fmt.Sprintf("%s #%d's reporter (an outsider) the sections %s, in a comment: nothing written in the issue until they or a maintainer agree. %s", map[bool]string{true: "Proposed to", false: "Propose to"}[done], c.Issue, strings.Join(c.Added, ", "), strings.TrimSpace(c.Why))
		}
		var names []string
		lifted := slices.Contains(c.Added, DescriptionName)
		for _, n := range c.Added {
			switch {
			case n == DescriptionName:
				continue
			case lifted && worktext.MeaningOf(n) == worktext.Need:
				n += " (draft, from the text on top)"
			case Drafted(n):
				n += " (draft)"
			}
			names = append(names, n)
		}
		return fmt.Sprintf("%s #%d: %s. %s", map[bool]string{true: "Refined", false: "Refine"}[done], c.Issue, strings.Join(names, ", "), strings.TrimSpace(c.Why))
	case "ready":
		tail := ""
		if c.Proof != nil {
			// No test possible, said the tester: the kind picked in place
			// of its Draft, and why.
			tail += fmt.Sprintf(", proved by %s in place of new tests (%s)", c.Proof.Kind, strings.TrimSuffix(strings.TrimSpace(c.Proof.Reason), "."))
		}
		if len(c.Assumed) > 0 {
			// Drafts no person accepted past the delay (ADR-0060).
			tail += fmt.Sprintf(", its %s taken as written after no answer, said under %s", And(c.Assumed), AssumptionsName)
		}
		return fmt.Sprintf("%s #%d to ready%s: %s", map[bool]string{true: "Moved", false: "Move"}[done], c.Issue, tail, strings.TrimSpace(c.Why))
	case "unready":
		if done {
			return fmt.Sprintf("Moved #%d back to refine (%s off, %s on; put %s back to undo): %s", c.Issue, LabelReady, LabelToRefine, LabelReady, strings.TrimSpace(c.Why))
		}
		return fmt.Sprintf("Move #%d back to refine (%s off, %s on): %s", c.Issue, LabelReady, LabelToRefine, strings.TrimSpace(c.Why))
	case "unblock":
		label := StateLabel(c.To)
		if done {
			return fmt.Sprintf("Moved #%d out of Blocked, to %s (%s off, %s on; put %s back to undo): %s", c.Issue, c.To, LabelBlocked, label, LabelBlocked, strings.TrimSpace(c.Why))
		}
		return fmt.Sprintf("Move #%d out of Blocked, to %s (%s off, %s on): %s", c.Issue, c.To, LabelBlocked, label, strings.TrimSpace(c.Why))
	case "blocked":
		who := ""
		if c.Person {
			who = ", for a person to lift"
		}
		return fmt.Sprintf("Kept #%d blocked%s, read again: %s", c.Issue, who, strings.TrimSpace(c.Why))
	case "depend":
		return fmt.Sprintf("%s #%d as waiting on %s: %s", map[bool]string{true: "Marked", false: "Mark"}[done], c.Issue, IssueList(c.BlockedBy), strings.TrimSpace(c.Why))
	case "undepend":
		return fmt.Sprintf("%s the link the role set from #%d to %s: %s", map[bool]string{true: "Took off", false: "Take off"}[done], c.Issue, IssueList(c.BlockedBy), strings.TrimSpace(c.Why))
	case "ask":
		again := ""
		if c.Round > 1 {
			again = fmt.Sprintf(" again, after their answer (round %d)", c.Round)
		}
		return fmt.Sprintf("%s #%d's reporter%s: %s", map[bool]string{true: "Asked", false: "Ask"}[done], c.Issue, again, strings.TrimSpace(c.Questions))
	case "assume":
		if c.Answered != "" {
			return fmt.Sprintf("Marked the assumptions on #%d as answered by @%s: their answer stands over them.", c.Issue, c.Answered)
		}
		return fmt.Sprintf("%s on #%d: %s Answer here, or edit its line under %s in the issue, to change it.",
			AssumedLead, c.Issue, strings.TrimSuffix(strings.Join(strings.Fields(c.Assumption), " "), ".")+".", AssumptionsName)
	}
	if c.Do == "sources" {
		v := "Named"
		if verb == "Close" {
			v = "Name"
		}
		if c.Quote == nil {
			return fmt.Sprintf("%s the code #%d is about: %s. %s", v, c.Issue, strings.Join(c.Sources, ", "), strings.TrimSpace(c.Why))
		}
		return fmt.Sprintf("%s the code #%d is about: %s. %s %s", v, c.Issue, strings.Join(c.Sources, ", "), Cite(*c.Quote), strings.TrimSpace(c.Why))
	}
	if c.Do == "keep" {
		return fmt.Sprintf("Kept #%d open, announced obsolete on %s: %s.", c.Issue, c.Announced, strings.TrimSuffix(strings.TrimSpace(c.Why), "."))
	}
	if c.Parent {
		why := strings.TrimSpace(c.Why)
		if c.Symptom != "" {
			why = strings.TrimSuffix(why, ".") + "; " + c.Symptom // a bug's, its symptom gone (#1212)
		}
		return fmt.Sprintf("%s #%d as completed: %s", map[bool]string{true: "Closed", false: "Close"}[done], c.Issue, why)
	}
	what := fmt.Sprintf("%s #%d as obsolete", verb, c.Issue)
	if c.Reason == NotPlanned {
		return fmt.Sprintf("%s #%d as not planned, if a person of the project agrees: %s %s", verb, c.Issue, Cite(*c.Quote), strings.TrimSpace(c.Why))
	}
	switch {
	case c.Announce && done:
		return fmt.Sprintf("Announced #%d as obsolete, to be closed at a run from %s if nobody writes on it and a second judge agrees: %s %s", c.Issue, c.Until, Cite(*c.Quote), strings.TrimSpace(c.Why))
	case c.Announced != "":
		judge := ""
		if c.Judge != "" {
			judge = " (" + c.Judge + ")"
		}
		what += fmt.Sprintf(", announced on %s: nobody wrote since, a second judge agreed%s", c.Announced, judge)
	}
	if c.Reason == "duplicate" {
		what = fmt.Sprintf("%s #%d as a duplicate of #%d", verb, c.Issue, c.DuplicateOf)
	}
	return fmt.Sprintf("%s: %s %s", what, Cite(*c.Quote), strings.TrimSpace(c.Why))
}

func Cite(q Quote) string {
	where := q.Path
	if q.Issue > 0 {
		where = fmt.Sprintf("#%d", q.Issue)
	}
	return fmt.Sprintf("%s says `%s` —", where, strings.ReplaceAll(Squeeze(q.Text), "`", "'"))
}

// Comment is what the closed issue is told.
func Comment(c Proposal, role string) string {
	if c.Parent {
		by := "Closed by the " + role + " role"
		if c.Ticked != "" {
			by += ", " + c.Ticked + " having accepted it (" + LabelAccepted + ")"
		}
		if c.Symptom != "" && c.Ticked == "" {
			// A bug's, its reporter's symptom proven gone (#1212).
			return fmt.Sprintf("Fixed: its parts are closed, and %s; what each part delivered is said in the comment on its parts.\n\nClosed by the %s role. Reopen it to undo.", c.Symptom, role)
		}
		return fmt.Sprintf("Accepted: its parts are closed, what each delivered said in the comment on its parts%s.\n\n%s. Reopen it to undo.", strings.TrimSuffix("; "+strings.TrimSuffix(c.Symptom, "."), "; "), by)
	}
	head := "Obsolete: the code it is about changed."
	switch c.Reason {
	case "duplicate":
		head = fmt.Sprintf("Duplicate of #%d", c.DuplicateOf)
	case NotPlanned:
		head = "Not planned: not worth doing, as the product owner proposed."
	}
	by := "Closed by the " + role + " role"
	if c.Ticked != "" {
		by += ", " + c.Ticked + " having accepted it (" + LabelAccepted + ")"
	}
	return fmt.Sprintf("%s\n\n%s %s\n\n%s. Reopen it to undo: a closing undone puts this kind of act back to a person.",
		head, Cite(*c.Quote), strings.TrimSpace(c.Why), by)
}

// Decision is what becomes of the act at index i, nil when it is none.
func (p *Plan) Decision(i int) *Decision {
	if p == nil {
		return nil
	}
	for k := range p.Decisions {
		if p.Decisions[k].Index == i {
			return &p.Decisions[k]
		}
	}
	return nil
}

// Acts says whether the act at index i is done, not proposed nor dropped.
func (p *Plan) Acts(i int) bool {
	d := p.Decision(i)
	return d != nil && d.Mode == Act
}

// ImportKey is the marker key of an issue opened from a file's text: the
// file and a digest of the text, so the same text is never opened twice.
func ImportKey(q Quote) string {
	sum := sha256.Sum256([]byte(Squeeze(q.Text)))
	return fmt.Sprintf("import=%s:%x", q.Path, sum[:6])
}

// Locate finds a quote in a file, as written but for spaces: the lines it
// spans, from 1, and those lines as the file has them.
func Locate(repo, path, text string) (from, to int, original string, ok bool) {
	out, err := exec.Command("git", "-C", repo, "show", "HEAD:"+path).Output()
	if err != nil {
		return 0, 0, "", false
	}
	return LocateIn(strings.Split(string(out), "\n"), text)
}

// LocateIn finds a quote in a file's lines, as Locate does.
func LocateIn(lines []string, text string) (from, to int, original string, ok bool) {
	want := Squeeze(text)
	if want == "" {
		return 0, 0, "", false
	}
	first := strings.Fields(want)[0]
	for i := range lines {
		if !strings.Contains(lines[i], first) {
			continue
		}
		acc := ""
		for j := i; j < len(lines) && len(Squeeze(acc)) <= len(want)+len(lines[j]); j++ {
			acc += lines[j] + "\n"
			if strings.Contains(Squeeze(acc), want) {
				// The first line holding the quote's first word may come
				// before it: start at the last line that still holds it all.
				k := i
				for k < j && strings.Contains(Squeeze(strings.Join(lines[k+1:j+1], "\n")), want) {
					k++
				}
				return k + 1, j + 1, strings.Join(lines[k:j+1], "\n"), true
			}
		}
	}
	return 0, 0, "", false
}

// recordDrafted notes, in the plan's copy of an issue's state, the drafts a
// refine just wrote into its body as the role's own, so that a ready later
// in the run reads them as apply will: drafts no person accepted.
func (p *Plan) recordDrafted(c Proposal) {
	if p.ledger == nil {
		return
	}
	if p.ledger.States == nil {
		p.ledger.States = map[int]*State{}
	}
	is := p.issues[c.Issue]
	have := worktext.ByMeaning(is.Body)
	st := State{}
	if old := p.ledger.States[c.Issue]; old != nil {
		st = *old
		st.Wrote = maps.Clone(old.Wrote)
	}
	for _, m := range Layout() {
		if !DraftedMeaning(m) || worktext.Has(c.Refused, m) || strings.TrimSpace(c.Text(m)) == "" {
			continue
		}
		if sec, ok := have[m]; ok {
			st.SetWrote(sec.Heading, BodyDigest(sec.Text))
		}
	}
	p.ledger.States[c.Issue] = &st
}

// namesPath says whether the line holds the path whole: never as a part
// of a longer path or name (#1355).
func namesPath(line, path string) bool {
	isPath := func(c byte) bool {
		return c == '_' || c == '-' || c == '/' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for off := 0; ; {
		i := strings.Index(line[off:], path)
		if i < 0 {
			return false
		}
		i += off
		end := i + len(path)
		before := i == 0 || !isPath(line[i-1])
		after := end == len(line) || !isPath(line[end]) ||
			(line[end] == '.' && (end+1 == len(line) || !isPath(line[end+1])))
		if before && after {
			return true
		}
		off = i + 1
	}
}

// answerQuoted says whether a person answered the role's open question on
// an issue with the words q quotes: in a comment of a person who counts
// after the ask, or on lines of the body a person wrote or changed since
// the ask (State.AskedLines): never words there when it asked, nor words
// the line wrote. Whether those words answer it is the role's judgement;
// that a person wrote them after it asked, the engine's.
func (p *Plan) answerQuoted(is forge.Issue, st *State, q *Quote) bool {
	if q == nil || q.Issue != is.ID || strings.TrimSpace(q.Text) == "" || p.ledger == nil {
		return false
	}
	want := Squeeze(q.Text)
	notes := p.ledger.Notes[is.ID]
	after := -1 // the last question of the role's
	for i, n := range notes {
		if Round(n.Body, Keeper) {
			after = i
		}
	}
	if after < 0 {
		return false
	}
	if slices.ContainsFunc(Counted(notes[after+1:], is), func(n forge.Note) bool { return strings.Contains(Squeeze(n.Body), want) }) {
		return true
	}
	return st != nil && st.AskedOn != "" && st.WrittenSince(is.Body, want)
}
