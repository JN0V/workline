package developer

// What its agent cannot do goes to who can (#2573): each
// item of its LeftFile names who does it in its `to` field, the product
// owner or a person, a person when none; the engine routes by that
// field, never by the item's words. An ask on a frozen test is the
// tester's, through ObjectionsFile, as before. Each item new since the
// last list is posted once, in one new comment on the issue, which the
// forge mails; the pull request lists them all under what is left.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
)

// leftTo is the field of a LeftFile item that names who does it.
const leftTo = "to"

// The lead of an item of what is left, on its pull request and in its
// record: by its `to` field, the product owner's or a person's;
// leftLead, an item that names no one the engine posts to: a person's.
const (
	leftLead       = "- Left, as its agent lists it: "
	leftLeadOwner  = "- Left for the product owner, as its agent lists it: "
	leftLeadPerson = "- Left for a person, as its agent lists it: "
)

// leftToTask tells its agent how an item names who does it.
const leftToTask = "Name who does each item you cannot do in its `" + leftTo + "` field, the line under it, `  " + leftTo + ": product-owner` for an issue to open or this one to change, `  " + leftTo + ": person` for the rest (the default): " +
	"the engine posts each new item to them, once. " +
	"An item with a `" + leftTo + "` is a map, its text the key: `- \"what is left\": why`, then `  " + leftTo + ": person` under it; a quoted line alone takes no `" + leftTo + "`. " +
	"A change a frozen test needs is the tester's: object to that test, never list it. "

// leftLeads are the leads by the `to` an item names.
var leftLeads = map[string]string{"product-owner": leftLeadOwner, "person": leftLeadPerson}

// leftSent is the new comment on issue that hands each item of now that
// before did not hold to who can do it, by the lead the engine wrote
// from its `to` field: none when nothing is new. before, the list its
// record kept from the last run.
func leftSent(issue int, before, now []string) []intent.Intention {
	var owner, person []string
	for _, l := range now {
		if slices.Contains(before, l) {
			continue
		}
		if t, ok := strings.CutPrefix(l, leftLeadOwner); ok {
			owner = append(owner, "- "+t)
			continue
		}
		t, ok := strings.CutPrefix(l, leftLeadPerson)
		if !ok {
			t, ok = strings.CutPrefix(l, leftLead)
		}
		if ok {
			person = append(person, "- "+t)
		}
	}
	if len(owner)+len(person) == 0 {
		return nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "**The developer**: what its change for #%d leaves, as its agent lists it in `%s`, each to who its `%s` field names. Its pull request says `Part of #%d` while one is listed.\n", issue, LeftFile, leftTo, issue)
	if len(owner) > 0 {
		fmt.Fprintf(&b, "\n**For the product owner**, an issue to open or this one to change:\n\n%s\n", strings.Join(owner, "\n"))
	}
	if len(person) > 0 {
		fmt.Fprintf(&b, "\n**For a person**:\n\n%s\n", strings.Join(person, "\n"))
	}
	// {body, issue} alone: a new comment, one the forge mails (#2352).
	return []intent.Intention{{Kind: "comment", Value: map[string]any{"issue": issue, "body": b.String()}}}
}
