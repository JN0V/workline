package devmark

import (
	"fmt"
	"strings"

	"github.com/JN0V/workline/internal/forge"
)

// DraftReady says whether the developer's Draft is ready for review at
// head: its record holds no cap reached, nor its agent's failure that no
// round followed, and the project's checks there are all done and green;
// with no project check, on the forge or at head, its last proof green.
// Not ready, kept says why when a person is the one to mark it, "" else:
// with no check to end and wake a round, its proof not green is a
// person's (#3176). head "" reads no check: the proof decides only where
// the forge reads none.
func DraftReady(f forge.Forge, a Act, head string) (ready bool, kept string) {
	switch {
	case len(a.Caps) > 0:
		names := make([]string, len(a.Caps))
		for i, c := range a.Caps {
			names[i] = c.Setting
		}
		return false, "its record holds a cap reached (" + strings.Join(names, ", ") + "): a person marks it ready"
	case a.AgentFailed != "" && a.Round == 0:
		return false, "its agent failed (" + a.AgentFailed + "), and no round followed: a person marks it ready"
	}
	if pc, ok := f.(forge.ProjectChecked); ok {
		if head == "" {
			return false, ""
		}
		cs, err := pc.ProjectChecks(head)
		if err != nil {
			return false, "" // said as the checks unread
		}
		for _, c := range cs {
			if c.State != "success" {
				return false, "" // red: a round; pending: its end wakes one
			}
		}
		if len(cs) > 0 {
			return true, ""
		}
	}
	if a.Proof != nil && a.Proof.Result == Green {
		return true, ""
	}
	proof := "none"
	if a.Proof != nil {
		proof = a.Proof.Said()
	}
	return false, "its last proof is not green (" + proof + "), and no project check runs to wake a round: a person marks it ready, comments, or takes the claim off"
}

// DraftHolder says who acts next on mr, the developer's open Draft, when
// no round is due on it (#1271): a person, why said, when its record
// holds a cap reached, its agent's failure no round followed, its rounds
// handed off, or its proof not green on a forge with no project check;
// "" when it is the developer's, its next round woken by its checks'
// end, a red one, or a comment of a person's.
func DraftHolder(f forge.Forge, mr forge.MergeRequest) (string, error) {
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: mr.ID})
	if err != nil {
		return "", err
	}
	body, ok := kept.Last(forge.Marker("sticky=developer/" + RecordKey))
	a, read := ReadAct(body)
	switch {
	case !ok || !read:
		return "", ErrRecordUnread
	case a.Handed:
		return fmt.Sprintf("past round %d, the developer handed it to a person", a.Round), nil
	}
	_, why := DraftReady(f, a, "")
	return why, nil
}

// ConflictFailed says a merge round failed at head, as the developer's
// record on mr keeps it: no second one there, a person's.
func ConflictFailed(f forge.Forge, mr forge.MergeRequest, head string) (bool, error) {
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: mr.ID})
	if err != nil {
		return false, err
	}
	body, ok := kept.Last(forge.Marker("sticky=developer/" + RecordKey))
	a, read := ReadAct(body)
	return ok && read && a.Conflict == head, nil
}
