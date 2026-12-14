package judgepick

import "strings"

// Levels of independence, strongest first (ADR-0005).
var Levels = map[string]int{"provider": 3, "model": 2, "context": 1}

// Provider is the provider part of an agent spec ("claude" in "claude:opus").
func Provider(spec string) string {
	p, _, _ := strings.Cut(spec, ":")
	return p
}

// Independence is how far a judge stands from the models that produced the
// work: another provider, another model of it, or the same model.
func Independence(judgeSpec, judgeModel, authorSpec string, authorModels []string) string {
	if p := Provider(judgeSpec); p == "cmd" || p != Provider(authorSpec) {
		return "provider"
	}
	for _, m := range authorModels {
		if m == judgeModel {
			return "context"
		}
	}
	return "model"
}

// Pick is the judge for work an agent produced, when no judge is named: of
// Claude, the other of its two strongest models; otherwise the same agent,
// in a context of its own.
func Pick(authorSpec, authorModel string) string {
	if Provider(authorSpec) != "claude" {
		return authorSpec
	}
	if strings.Contains(authorModel, "opus") {
		return "claude:sonnet"
	}
	return "claude:opus"
}
