// Package wording holds the small helpers on text that the engine and the
// roles share, one copy each: a commit's short id, a word for a count.
package wording

// Short is a commit's id cut to its first seven characters, as a person
// reads it; a shorter id whole.
func Short(sha string) string { return sha[:min(7, len(sha))] }
