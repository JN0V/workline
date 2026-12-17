package reviewer

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/JN0V/workline/internal/base/wording"
)

// tokensSpent is what the engine says of a call it did not make, the run
// having spent its ai-max-tokens.
const tokensSpent = "the run spent its ai-max-tokens"

// spent is what each call of the run used, as the engine kept it
// (out/calls.jsonl): a lens's part, or a judge's question, each told by the
// lenses it was for (#147); the one reader's, by its task (#2894), each of
// its parts by its name (reader-1). One spec of several a run reads: its
// own calls only, its parts by their names, its judges by their questions
// (#433).
func spent(runDir string, st state, c candidates) []Spent {
	f, err := os.Open(filepath.Join(runDir, "out", "calls.jsonl"))
	if err != nil {
		return nil
	}
	defer f.Close()
	judged := map[string]Finding{} // a judge's question, by its key
	for _, a := range c.Asked {
		i := strings.LastIndex(a, "\x00")
		if i < 0 {
			continue
		}
		parts := strings.Split(a[:i], "\x00") // JudgeKey: where, lens, …
		if len(parts) >= 2 {
			judged[a[i+1:]] = Finding{Where: parts[0], Lens: parts[1]}
		}
	}
	var out []Spent
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, math.MaxInt) // a call's line of any length: memory its only bound
	for sc.Scan() {
		var call struct {
			For       string `json:"for"`
			Task      string `json:"task"`
			Model     string `json:"model"`
			TokensIn  int    `json:"tokens-in"`
			TokensOut int    `json:"tokens-out"`
		}
		if json.Unmarshal(sc.Bytes(), &call) != nil || call.For == "" && call.Task != "verify" {
			continue
		}
		if call.For == "" { // the one reader, asked after the review settled
			out = append(out, Spent{For: "reader", Lenses: verifierLens, Model: call.Model, TokensIn: call.TokensIn, TokensOut: call.TokensOut})
			continue
		}
		if strings.HasPrefix(call.For, "reader-") { // a part of the reader's, the change read in parts
			out = append(out, Spent{For: call.For, Lenses: verifierLens, Model: call.Model, TokensIn: call.TokensIn, TokensOut: call.TokensOut})
			continue
		}
		s := Spent{For: call.For, Model: call.Model, TokensIn: call.TokensIn, TokensOut: call.TokensOut}
		name, mine := call.For, true
		if st.Part != "" {
			name, mine = strings.CutPrefix(call.For, st.Part+"-")
		}
		if key, ok := strings.CutPrefix(call.For, "judge/"); ok {
			f, asked := judged[key]
			if st.Part != "" && !asked {
				continue // another spec's judge
			}
			s.Lenses, s.Where = f.Lens, f.Where
		} else if !mine {
			continue // another spec's part
		} else if _, part, _ := strings.Cut(name, "-"); !st.Together {
			s.Lenses = part
		} else {
			s.Lenses = strings.Join(st.Lenses, ", ")
		}
		out = append(out, s)
	}
	return out
}

// recount says again what the review's calls used once the reader was
// asked, its call made after the summary was settled with the others. A
// summary that said no tokens, no lens asked (no code changed, a reader's
// block standing: #2736), says them once a call was made.
func recount(runDir string, s Settings, st state, c candidates, v *Review) {
	before := strings.TrimPrefix(tokensLine(v.Calls, s.AIMaxTokens), "; ")
	v.Calls = spent(runDir, st, c)
	after := strings.TrimPrefix(tokensLine(v.Calls, s.AIMaxTokens), "; ")
	switch {
	case strings.Contains(v.Summary, before):
		v.Summary = strings.Replace(v.Summary, before, after, 1)
	case len(v.Calls) > 0:
		v.Summary = strings.TrimPrefix(v.Summary+"; "+after, "; ")
	}
}

// tokensLine says, after the summary, what the review's calls used, all
// together, against what a run may spend.
func tokensLine(calls []Spent, max int) string {
	in, out := 0, 0
	for _, c := range calls {
		in, out = in+c.TokensIn, out+c.TokensOut
	}
	s := fmt.Sprintf("; tokens: %d in, %d out (%d %s)", in, out, len(calls), wording.Plural(len(calls), "call", "calls"))
	if max > 0 {
		return s + fmt.Sprintf(", of %d a run (ai-max-tokens)", max)
	}
	return s + ", no ai-max-tokens"
}
