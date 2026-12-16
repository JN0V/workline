package record

// A guard's judgement (the line's max-hops): the product owner, woken on
// an issue its line reached the guard on, weighs it and answers with
// the acts of a blocked issue read again — `unblock` to the state it is
// in (on) or to refine (another course), `blocked` for a person —, said
// in words the line reads back (GuardRead) to know whether its step goes
// on.

import (
	"fmt"
	"regexp"
	"strings"
)

// GuardSaid says c, an unblock or blocked answering a guard; done: it
// was done, not proposed. A blocked naming no person (`person: true`)
// asks none and blocks nothing: the issue goes on in its state, its
// reason said.
func GuardSaid(c Proposal, done bool) string {
	why := strings.TrimSpace(c.Why)
	verb := map[bool]string{true: "Weighed", false: "Weigh"}[done]
	switch {
	case c.Do == "blocked" && c.Person:
		return fmt.Sprintf("%s #%d at its guard and blocked it, for a person to lift: %s", verb, c.Issue, why)
	case c.Do == "blocked":
		return fmt.Sprintf("%s #%d at its guard and sent it on, in %s, naming no person: %s", verb, c.Issue, c.Guard, why)
	case c.To == c.Guard:
		return fmt.Sprintf("%s #%d at its guard and sent it on, in %s: %s", verb, c.Issue, c.To, why)
	}
	return fmt.Sprintf("%s #%d at its guard and moved it to %s (`%s` on): %s", verb, c.Issue, c.To, StateLabel(c.To), why)
}

// guardRead reads GuardSaid's words back.
var guardRead = regexp.MustCompile(`^Weighed #(\d+) at its guard and (?:(blocked) it|sent it (on)|moved it to (\S+))`)

// GuardRead reads, in a finding's message, a guard's judgement on issue
// id done: to, the state it moved the issue to ("" sent on, "blocked"
// for a person); ok false when it says none.
func GuardRead(msg string, id int) (to string, ok bool) {
	m := guardRead.FindStringSubmatch(msg)
	if m == nil || m[1] != fmt.Sprint(id) {
		return "", false
	}
	switch {
	case m[2] != "":
		return "blocked", true
	case m[3] != "":
		return "", true
	}
	return m[4], true
}
