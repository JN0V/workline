package steer

import (
	"path"
	"strings"
)

// CIFiles are the files and folders a CI runs from: GitHub's workflows
// and actions, GitLab's pipeline, workline's own settings and gates. The
// line never changes them: only a person does.
var CIFiles = []string{".workline", ".github/workflows", ".github/actions", ".gitlab-ci.yml", ".gitlab/ci"}

// CI says whether p is one of CIFiles or in one of them.
func CI(p string) bool {
	p = path.Clean(p)
	for _, r := range CIFiles {
		if p == r || strings.HasPrefix(p, r+"/") {
			return true
		}
	}
	return false
}

// Persons is, at tip, what says whether a file is one only a person
// changes, so a part of an issue the line cannot write (#2186): one of
// CIFiles, or one the project's CODEOWNERS gives an owner, or, with
// none, a file that steers agents (Files). A CODEOWNERS that gives every
// file an owner (CatchAll) tells no part apart: CIFiles, the agent files
// and CODEOWNERS itself are then a person's, no other.
func Persons(repo, tip string) (func(string) bool, error) {
	held, co, err := FilesOf(repo, tip)
	if err != nil {
		return nil, err
	}
	return func(p string) bool {
		p = path.Clean(p)
		switch {
		case CI(p), Agent(p), IsCodeowners(p):
			return true
		case co != nil && co.CatchAll() != "":
			return false
		}
		return held(p) != ""
	}, nil
}
