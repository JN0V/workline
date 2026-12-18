package record

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// BlockedElsewhere opens the line's reason for a block it did not make:
// the reason is in the comment of whoever blocked it.
const BlockedElsewhere = "a role or a person blocked it"

// stateLabels are the labels of the line's states as shipped
// (defaults/routing.yaml), by the state's name.
var stateLabels = map[string]string{"refine": LabelToRefine, "tests": LabelNeedsTests, "ready": LabelReady, "doing": LabelDoing, "blocked": LabelBlocked}

// StateLabel is the label of the line's state name, as shipped; the name
// itself for a state it does not know.
func StateLabel(name string) string {
	if l, ok := stateLabels[name]; ok {
		return l
	}
	return name
}

// scopeAsk is the developer's mark on the comment that blocks its issue
// to ask the product owner for files outside its Scope (#921): the head
// of its pull request it asked at, and the files.
var scopeAsk = regexp.MustCompile(`<!-- workline:scope-ask at=(\S+) files=(\S+) -->`)

// ScopeAskRefine is what the developer's first step says when it sends
// its issue back to refine to ask the product owner for files outside
// its Scope (ADR-0063, §9): the product owner's state, not Blocked.
const ScopeAskRefine = "sends this issue back to refine"

// ScopeAsked reads the files a developer asks to add to the issue's
// Scope from the comment blocking it, or sending it back to refine, when
// that comment is its ask; none otherwise. Only the last such comment is
// read, the line's pointing to it aside: a block after the ask is
// another.
func ScopeAsked(comments []string) []string {
	for _, c := range slices.Backward(comments) {
		if !strings.Contains(c, "blocks this issue") && !strings.Contains(c, ScopeAskRefine) || strings.Contains(c, BlockedElsewhere) {
			continue
		}
		if m := scopeAsk.FindStringSubmatch(c); m != nil {
			return strings.Split(m[2], ",")
		}
		return nil
	}
	return nil
}

// ScopeKeptMark is the mark of the new test files the developer kept
// beside the issue's Scope.
func ScopeKeptMark(files []string) string {
	return fmt.Sprintf("<!-- workline:scope-kept files=%s -->", strings.Join(files, ","))
}

// lineRecord marks the line's record of an issue (internal/line's
// Record): its sticky comment, and the record's own line in it.
const (
	lineRecordSticky = "<!-- workline:sticky=line/state -->"
	lineRecordMark   = "<!-- workline:line-record "
)

// BlockedWhy is the reason the line recorded for blocking an issue, as
// it wrote it, read from its record among the issue's comments, the last
// first: "" when it recorded none (#2679), or when that record has no
// version (`v`), an engine's before v0.73.0, which the line does not read.
func BlockedWhy(comments []string) string {
	for _, c := range slices.Backward(comments) {
		if !strings.Contains(c, lineRecordSticky) {
			continue
		}
		_, after, ok := strings.Cut(c, lineRecordMark)
		if !ok {
			continue
		}
		data, _, _ := strings.Cut(after, " -->")
		var r struct {
			Why string `json:"why"`
			V   int    `json:"v"`
		}
		if json.Unmarshal([]byte(data), &r) == nil {
			if r.V < 1 {
				return ""
			}
			return r.Why
		}
	}
	return ""
}
