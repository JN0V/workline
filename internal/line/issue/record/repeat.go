package record

import (
	"regexp"
)

// Markup is what a reader does not read as words: a hidden comment, an
// HTML tag around a fold.
var Markup = regexp.MustCompile(`(?s)<!--.*?-->|</?(?:details|summary)[^>]*>`)
