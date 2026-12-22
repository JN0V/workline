package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/mask"
	"github.com/JN0V/workline/internal/base/proc"
	"github.com/JN0V/workline/internal/forge"
)

// claude runs Claude Code headless. It gets no tools, no MCP servers and no
// session, not even the Claude Code session it may be started from
// (claudeEnv), and runs outside the repository so the project's CLAUDE.md is
// not loaded: the role's facets are its whole context. Where the role gave
// it a worktree (WorktreeDir), it runs there instead, with the tools to
// read, edit, search and run commands (claudeTools), none of them asking a
// person, nor the repository's settings nor CLAUDE.md loaded: its edits
// are its code (ADR-0056). Where the role gave it a read tree instead
// (ReadTreeDir), it runs there with the tools to read and search alone
// (claudeReadTools), and what it read is logged (ADR-0063 §8). model and
// effort, when set,
// replace what the role's tier and effort ask: to compare models on the
// same cases, or to run a project on one model.
type claude struct{ model, effort string }

// claudeTier is the model of each tier, by its exact id: the ones the
// roles were measured on, so that an update of Claude Code, which moves
// its aliases, moves no role (docs/adr/0081-a-release-names-its-models.md).
var claudeTier = map[string]string{"light": "claude-haiku-5-5", "standard": "claude-sonnet-5-5", "frontier": "claude-opus-5-5"}
var claudeEffort = map[string]string{"none": "low", "low": "low", "medium": "medium", "high": "high", "xhigh": "xhigh", "max": "max"}

// ClaudeEffort is the --effort claude is given for a level, and whether
// the level is one Parse reads: another caller of claude says it alike.
func ClaudeEffort(level string) (string, bool) {
	e, ok := claudeEffort[level]
	return e, ok
}

func (c claude) Propose(req Request) (Call, error) {
	call := Call{Agent: "claude", Tier: req.tier(), Effort: req.Role.Model.Effort}
	if c.effort != "" {
		call.Effort = c.effort
	}
	bin, err := exec.LookPath("claude")
	if err != nil {
		return call, fmt.Errorf("%w: claude is not installed", ErrUnavailable)
	}
	if err := shellTools(Worktree(req.RunDir), runtime.GOOS); err != nil {
		return call, err
	}
	system, user, err := Prompt(req)
	if err != nil {
		return call, err
	}
	// The system prompt is what every call of the role shares (Prompt):
	// Claude Code caches it, the role's next call reads it back (#1128).
	// In a file, not on the command line: tens of kilobytes, past what
	// Windows passes to an npm claude.cmd (8,191 characters).
	systemFile, err := os.CreateTemp("", "workline-system-*.md")
	if err != nil {
		return call, err
	}
	defer func() { _ = os.Remove(systemFile.Name()) }()
	_, err = systemFile.WriteString(system)
	if cerr := systemFile.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return call, err
	}
	args := []string{"-p", "--output-format", "json", "--tools", "", "--strict-mcp-config",
		"--no-session-persistence", "--system-prompt-file", systemFile.Name()}
	tree := Worktree(req.RunDir)
	if req.ReadOnly {
		tree = "" // it reads: never a worktree's tools
	}
	reads := ""
	if tree == "" {
		reads = ReadTree(req.RunDir)
	}
	if reads != "" {
		// An agent that reads (ADR-0063 §8): Read, Glob and Grep, no
		// shell, nothing it may write; none allowed by name, so that
		// dontAsk keeps them in the tree, where Claude Code reads without
		// asking: a file out of it (the clone's .git/config, a CI token
		// there) is denied, never read. Its prompt the role's alone, as
		// with no tools; each message on stdout, to log what it read. The
		// person's settings only, as in a worktree.
		args = []string{"-p", "--output-format", "stream-json", "--verbose", "--tools", claudeReadTools,
			"--permission-mode", "dontAsk", "--strict-mcp-config",
			"--setting-sources", "user", "--no-session-persistence", "--system-prompt-file", systemFile.Name()}
		if req.MaxTurns > 0 {
			// Its session kept, to be resumed once at its turn cap
			// (answerAtCap), then removed: never left behind.
			args = slices.DeleteFunc(args, func(a string) bool { return a == "--no-session-persistence" })
		}
	}
	if tree != "" {
		// An agent that works (ADR-0056): its tools, each allowed so that
		// none waits on a person (dontAsk denies any other), Claude Code's
		// own prompt kept for them, the role's after it; each message on
		// stdout, to count the tools it used. The person's settings only:
		// the repository's (.claude/, CLAUDE.md) are what it works on, not
		// what runs it: a hook there would run, a permission widen it.
		args = []string{"-p", "--output-format", "stream-json", "--verbose", "--tools", claudeTools,
			"--allowedTools", claudeTools, "--permission-mode", "dontAsk", "--strict-mcp-config",
			"--setting-sources", "user", "--no-session-persistence", "--append-system-prompt-file", systemFile.Name()}
	}
	if call.Asked = claudeTier[call.Tier]; c.model != "" {
		call.Asked = c.model
	}
	if call.Asked != "" {
		args = append(args, "--model", call.Asked)
	}
	if e := claudeEffort[call.Effort]; e != "" {
		args = append(args, "--effort", e)
	}
	if req.MaxTurns > 0 {
		args = append(args, "--max-turns", fmt.Sprint(req.MaxTurns))
	}
	limit, err := req.Role.Model.AnswerTimeout()
	if err != nil {
		return call, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.WaitDelay = os.TempDir(), waitAfterTimeout
	if tree != "" {
		cmd.Dir = tree
	} else if reads != "" {
		cmd.Dir = reads
	}
	cmd.Env = claudeEnv(os.Environ())
	if tree != "" {
		// The commands it runs never see its login (ANTHROPIC_API_KEY,
		// CLAUDE_CODE_OAUTH_TOKEN…): Claude Code takes them out of its
		// tools' environment, as it does by default in GitHub Actions.
		cmd.Env = append(cmd.Env, "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=1")
	}
	cmd.Stdin = strings.NewReader(user)
	// In a group of its own, worktree or not: the commands its tools
	// start are killed with it, at its time and once it answered.
	proc.InGroup(cmd)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	before := rootNames(tree)
	runErr := settled(ctx, cmd.Run())
	proc.KillGroup(cmd)
	removeStubs(tree, before)
	stdout := out.Bytes()
	if tree != "" || reads != "" {
		var read []string
		stdout, call.Tools, read = claudeStream(stdout)
		if reads != "" {
			call.Reads = readLog(reads, read)
		}
	}
	answer, parsed := claudeAnswer(stdout, &call)
	if reads != "" && req.MaxTurns > 0 {
		// Its session kept: removed, with its read tree's whole folder of
		// sessions, its id read or not (a call killed never says it).
		defer removeProjectOf(reads)
		if answer.SessionID != "" {
			defer removeSession(answer.SessionID)
		}
	}
	// Its turns spent is a cap reached, not a failure: in a worktree, what
	// it did so far is its answer (ADR-0056); out of one, its text is. Only its whole JSON says so: a stdout cut
	// short, or a run killed, is a failure.
	maxed := parsed && answer.Subtype == "error_max_turns" && ctx.Err() == nil && exitedItself(runErr)
	if !maxed && (runErr != nil || (parsed && answer.IsError)) {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return call, fmt.Errorf("%w: claude did not answer within %s (the role's model.timeout)", ErrUnavailable, limit)
		}
		said := out.String()
		if parsed {
			said = answer.Result
		} else if tree != "" || reads != "" {
			// A raw stream may hold the files it read and the output of
			// what it ran: never quoted, its stderr alone (#1245).
			said = ""
		}
		return call, fmt.Errorf("%w: claude failed: %s", ErrUnavailable, lastLine(errOut.String()+said))
	}
	if !parsed && tree != "" {
		// The raw stream may hold file contents and command output: never
		// kept nor posted as the agent's words (#750). Its edits are its code.
		_ = os.WriteFile(filepath.Join(req.RunDir, "out", ClosingUnread),
			[]byte("The agent's closing words could not be read: its output held no result message.\n"), 0o644)
		call.Mended = []string{"the agent's closing words could not be read: its output held no result message, and none of it is kept"}
		return call, os.WriteFile(filepath.Join(req.RunDir, "out", "intentions.yaml"), []byte("[]\n"), 0o644)
	}
	if !parsed && reads != "" {
		// Not the JSON asked for, from a read tree: what it read may be in
		// it, never kept nor read as its answer (#1245). Its answer
		// unread, as any answer the engine cannot read.
		return call, fmt.Errorf("%w: the agent's words could not be read: its output held no result message, and none of it is kept", ErrInvalidOutput)
	}
	if !parsed {
		// Not the JSON asked for, with no tools: nothing but its own words
		// can be in it, read as the answer itself (a judge's plain verdict).
		answer.Result = out.String()
	}
	// The answer as it came, kept for audit: what the engine reads of it
	// may drop what it holds (claims are judged, never applied).
	_ = os.WriteFile(filepath.Join(req.RunDir, "out", "agent-answer.txt"), []byte(answer.Result), 0o644)
	// In a worktree, its edits are its code: its closing words, cut short
	// by its turns or unreadable, lose nothing of it (closingWords, #746).
	var proposals []byte
	if tree != "" {
		proposals, call.Mended = closingWords(req.RunDir, answer.Result, req.Role.Intentions)
	} else {
		proposals, call.Mended, err = proposalsFrom(answer.Result, req.Role.Intentions...)
		if err != nil && maxed && reads != "" && answer.SessionID != "" {
			// Its turns spent reading: its session resumed once, no tool,
			// one turn, to answer with what it read (decision 16 of
			// ADR-0078's 2026-12-13 amendment: 3 calls of 12-11 lost
			// their reading at the cap).
			var at string
			if at, err = answerAtCap(ctx, bin, systemFile.Name(), reads, answer.SessionID, req, &call); err == nil {
				answer.Result = at
				_ = os.WriteFile(filepath.Join(req.RunDir, "out", "agent-answer.txt"), []byte(at), 0o644)
				proposals, call.Mended, err = proposalsFrom(at, req.Role.Intentions...)
				call.Mended = append([]string{fmt.Sprintf("it stopped at its turn cap (ai-max-turns %d) before it wrote its answer: its session resumed once, no tool, one turn, to answer with what it read", req.MaxTurns)}, call.Mended...)
			}
		}
		if err != nil && maxed {
			// A role that answers in text and stopped at its turn cap
			// before writing it did no work: an answer unread, asked
			// again with its cap said, never "nothing to propose" (#1194).
			err = fmt.Errorf("it stopped at its turn cap (%d turns, ai-max-turns %d) before it wrote its answer: read fewer files, and answer within your turns", call.Turns, req.MaxTurns)
		}
	}
	if err != nil {
		return call, fmt.Errorf("%w: %v", ErrInvalidOutput, err)
	}
	return call, os.WriteFile(filepath.Join(req.RunDir, "out", "intentions.yaml"), proposals, 0o644)
}

// atCap is what an agent stopped at its turn cap is told, its session
// resumed with no tool and one turn. It names the kinds the call answers with, whatever its task: a second
// reader's note, an objection's answer, a tester's tests.
func atCap(kinds []string) string {
	s := "Your turns are spent: you may read nothing more. Answer now, with what you read, as # Answer in your instructions says"
	if len(kinds) > 0 {
		s += ", with its kinds alone: `" + strings.Join(kinds, "`, `") + "`"
	}
	return s + "."
}

// answerAtCap resumes a session that stopped at its turn cap, in the same
// read tree, with no tool and one turn, and gives its answer; its tokens,
// cost and turn are the call's too.
func answerAtCap(ctx context.Context, bin, systemFile, dir, session string, req Request, call *Call) (string, error) {
	args := []string{"-p", "--output-format", "json", "--tools", "", "--strict-mcp-config", "--setting-sources", "user",
		"--system-prompt-file", systemFile, "--resume", session, "--max-turns", "1"}
	if call.Asked != "" {
		args = append(args, "--model", call.Asked)
	}
	if e := claudeEffort[call.Effort]; e != "" {
		args = append(args, "--effort", e)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.WaitDelay, cmd.Env = dir, waitAfterTimeout, claudeEnv(os.Environ())
	var kinds []string
	if req.Role != nil {
		kinds = req.Role.Asked().Intentions
	}
	cmd.Stdin = strings.NewReader(atCap(kinds))
	proc.InGroup(cmd)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := settled(ctx, cmd.Run())
	proc.KillGroup(cmd)
	var more Call
	more.Asked = call.Asked
	answer, parsed := claudeAnswer(out.Bytes(), &more)
	call.TokensIn += more.TokensIn
	call.TokensCached += more.TokensCached
	call.TokensCacheW += more.TokensCacheW
	call.TokensOut += more.TokensOut
	call.CostUSD += more.CostUSD
	call.Turns += more.Turns
	if runErr != nil || !parsed || answer.IsError {
		return "", fmt.Errorf("it stopped at its turn cap (ai-max-turns %d) before it wrote its answer, and resumed to answer, it did not: %s", req.MaxTurns, lastLine(errOut.String()))
	}
	return answer.Result, nil
}

// removeSession removes what Claude Code kept of a session it was let
// keep (answerAtCap): its transcript, in its config folder's projects.
func removeSession(id string) {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		dir = filepath.Join(home, ".claude")
	}
	if strings.ContainsAny(id, `/\.`) {
		return
	}
	for _, pattern := range []string{id + ".jsonl", id} {
		m, _ := filepath.Glob(filepath.Join(dir, "projects", "*", pattern))
		for _, f := range m {
			_ = os.RemoveAll(f)
		}
	}
}

// removeProjectOf removes Claude Code's folder of the sessions it kept for
// a call run in dir, a run's own read tree that no other call shares: in
// its config folder's projects, named after dir, each character but a
// letter or a digit a dash.
func removeProjectOf(dir string) {
	config := os.Getenv("CLAUDE_CONFIG_DIR")
	if config == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		config = filepath.Join(home, ".claude")
	}
	paths := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		paths = append(paths, real)
	}
	for _, p := range paths {
		if name := projectName.ReplaceAllString(p, "-"); strings.Trim(name, "-") != "" {
			_ = os.RemoveAll(filepath.Join(config, "projects", name))
		}
	}
}

// projectName is what Claude Code's projects folder names turn into a dash.
var projectName = regexp.MustCompile(`[^A-Za-z0-9]`)

// claudeTools are the tools Claude Code gets in a worktree (ADR-0056):
// read, edit, search, and a shell to run the project's tests. Not the web
// tools, nor agents of its own: the network is the shell's, as the
// project's CI allows it.
const claudeTools = "Read,Edit,Write,Glob,Grep,Bash"

// claudeReadTools are the tools Claude Code gets in a read tree (ADR-0063
// §8): read and search, no shell, no edit.
const claudeReadTools = "Read,Glob,Grep"

// claudeShellTools are what Claude Code's shell needs on Linux once its
// commands' environment is scrubbed: it runs each command boxed by
// bubblewrap, its network through socat. Either missing, every command
// fails, and the agent writes code it never ran (#900).
var claudeShellTools = []string{"bwrap", "socat"}

// shellTools says, before the agent is asked, which of claudeShellTools
// a run in a worktree lacks on Linux: the agent unavailable, the role's
// finding naming what to install, rather than an agent with no shell. No
// worktree, no shell: nothing needed.
func shellTools(tree, goos string) error {
	if tree == "" || goos != "linux" {
		return nil
	}
	var missing []string
	for _, t := range claudeShellTools {
		if _, err := exec.LookPath(t); err != nil {
			missing = append(missing, t)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: claude's shell needs bubblewrap and socat, %s not installed: no command would run (apt-get install bubblewrap socat)",
			ErrUnavailable, strings.Join(missing, " and "))
	}
	// Installed is not enough: a container the runner does not let create
	// a namespace (Docker's default profile, not privileged) refuses
	// bubblewrap, and every command with it (#906). Its sandbox kept, not
	// dropped: without it, the commands would hold the agent's login.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bwrap", "--ro-bind", "/", "/", "true").CombinedOutput()
	if err != nil {
		said := err.Error()
		if strings.TrimSpace(string(out)) != "" {
			said = lastLine(string(out))
		}
		return fmt.Errorf("%w: claude's shell cannot start its sandbox here, no command would run (%s): the runner must let a job's container create a namespace, as gitlab.com's shared runners do (a privileged runner)",
			ErrUnavailable, said)
	}
	return nil
}

// rootNames are the names at tree's root before Claude Code runs there;
// no tree, nil. Its sandbox creates empty files at the root, which vary
// by its version (#745, #2685): an empty file new at the root is its
// sandbox's, none listed here.
func rootNames(tree string) map[string]bool {
	if tree == "" {
		return nil
	}
	entries, err := os.ReadDir(tree)
	if err != nil {
		return nil
	}
	names := make(map[string]bool, len(entries))
	for _, e := range entries {
		names[e.Name()] = true
	}
	return names
}

// removeStubs removes each file at tree's root that was not there before
// (rootNames) and is an empty plain file: a file its agent wrote there
// holds something, and stays. Below the root nothing is removed: an empty
// __init__.py is code. No tree, or its root unread before, nothing.
func removeStubs(tree string, before map[string]bool) {
	if before == nil {
		return
	}
	entries, err := os.ReadDir(tree)
	if err != nil {
		return
	}
	for _, e := range entries {
		if before[e.Name()] || !e.Type().IsRegular() {
			continue
		}
		p := filepath.Join(tree, e.Name())
		if st, err := os.Lstat(p); err == nil && st.Mode().IsRegular() && st.Size() == 0 {
			_ = os.Remove(p)
		}
	}
}

// claudeStream reads `claude -p --output-format stream-json --verbose`:
// its result message, the shape claudeAnswer reads, how many times it
// used each tool, and the files its Read tool was given, in order, each
// once. No result message: stdout as it came, which claudeAnswer then
// does not read.
func claudeStream(stdout []byte) ([]byte, map[string]int, []string) {
	var result []byte
	var tools map[string]int
	var read []string
	for _, line := range bytes.Split(stdout, []byte("\n")) {
		var m struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Type  string `json:"type"`
					Name  string `json:"name"`
					Input struct {
						FilePath string `json:"file_path"`
					} `json:"input"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		switch m.Type {
		case "result":
			result = line
		case "assistant":
			for _, c := range m.Message.Content {
				if c.Type == "tool_use" && c.Name != "" {
					if tools == nil {
						tools = map[string]int{}
					}
					tools[c.Name]++
					if p := c.Input.FilePath; c.Name == "Read" && p != "" && !slices.Contains(read, p) {
						read = append(read, p)
					}
				}
			}
		}
	}
	if result == nil {
		return stdout, tools, read
	}
	return result, tools, read
}

// readLog is what an agent read in its read tree, each `<blob> <path>`:
// the path from the tree's root, the blob the tree's commit holds there
// (git ls-tree), "-" for none (a folder, a file not there); a path out of
// the tree as the agent gave it, after "-".
func readLog(tree string, read []string) []string {
	if len(read) == 0 {
		return nil
	}
	root, err := filepath.EvalSymlinks(tree)
	if err != nil {
		root = tree
	}
	rels := make([]string, len(read))
	args := []string{"-C", tree, "ls-tree", "-z", "HEAD", "--"}
	for i, p := range read {
		abs := filepath.Clean(p)
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(root, abs)
		} else if dir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
			abs = filepath.Join(dir, filepath.Base(abs))
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		rels[i] = filepath.ToSlash(rel)
		args = append(args, ":(literal)"+rels[i])
	}
	blobs := map[string]string{}
	if out, err := exec.Command("git", args...).Output(); err == nil {
		for _, l := range strings.Split(string(out), "\x00") { // -z: paths unquoted
			meta, path, ok := strings.Cut(l, "\t")
			if f := strings.Fields(meta); ok && len(f) == 3 && f[1] == "blob" {
				blobs[path] = f[2]
			}
		}
	}
	log := make([]string, 0, len(read))
	for i, r := range rels {
		switch {
		case r == "":
			log = append(log, "- "+read[i])
		case blobs[r] != "":
			log = append(log, blobs[r]+" "+r)
		default:
			log = append(log, "- "+r)
		}
	}
	return log
}

// exitedItself says the agent's process ended by its own exit, whatever
// its code: not killed by a signal, nor failed to start.
func exitedItself(err error) bool {
	if err == nil {
		return true
	}
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.Exited()
}

// claudeSession are the variables a Claude Code session exports to every
// process it starts. Passed on, they made a role's call that session's
// child, at twice the tokens in (https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/claude-session-env.md).
// They are dropped, even one a person set: a call with no tools needs
// none, and its effort is the role's. The login (CLAUDE_CODE_OAUTH_TOKEN,
// ANTHROPIC_API_KEY, ANTHROPIC_BASE_URL…) and other settings pass.
var claudeSession = []string{
	"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_CHILD_SESSION",
	"CLAUDE_CODE_SESSION_ATTENDED", "CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_MESSAGING_TOKEN",
	"CLAUDE_CODE_EXECPATH", "CLAUDE_PID", "CLAUDE_EFFORT", "CLAUDE_AGENT_SDK_VERSION",
	"CLAUDE_CODE_ENABLE_TASKS", "CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING",
	"CLAUDE_CODE_EMIT_STARTUP_TIMING", "CLAUDE_CODE_QUESTION_PREVIEW_FORMAT",
	"MCP_CONNECTION_NONBLOCKING", "AI_AGENT",
}

// claudeEnv is environ without the session's variables.
func claudeEnv(environ []string) []string {
	return without(withoutTokens(environ), claudeSession)
}

// withoutTokens is the environment an agent is called with: no forge
// token, nor the line's own settings for its forge calls.
func withoutTokens(environ []string) []string {
	return forge.ProjectEnv(without(environ, mask.Tokens))
}

func without(environ, names []string) []string {
	env := make([]string, 0, len(environ))
	for _, kv := range environ {
		if name, _, _ := strings.Cut(kv, "="); !slices.Contains(names, name) {
			env = append(env, kv)
		}
	}
	return env
}

// claudeResult is the part of `claude -p --output-format json` workline reads.
type claudeResult struct {
	Result     string  `json:"result"`
	IsError    bool    `json:"is_error"`
	Subtype    string  `json:"subtype"`    // error_max_turns: its --max-turns spent
	SessionID  string  `json:"session_id"` // its session, resumed once at its turn cap (answerAtCap)
	NumTurns   int     `json:"num_turns"`  // the turns it took
	CostUSD    float64 `json:"total_cost_usd"`
	ModelUsage map[string]struct {
		InputTokens              int `json:"inputTokens"`
		OutputTokens             int `json:"outputTokens"`
		CacheReadInputTokens     int `json:"cacheReadInputTokens"`
		CacheCreationInputTokens int `json:"cacheCreationInputTokens"`
	} `json:"modelUsage"`
}

// claudeAnswer reads Claude Code's JSON answer, and records in call the model
// that wrote it and what the call used. Claude Code may call a small model on
// the side; the model that wrote the most is the one answering, the others
// count in the cost only. false: stdout was not that JSON.
func claudeAnswer(stdout []byte, call *Call) (claudeResult, bool) {
	var r claudeResult
	if err := json.Unmarshal(bytes.TrimSpace(stdout), &r); err != nil {
		return r, false
	}
	// The model asked answers, when one of those used is it: a short answer
	// ("[]") can be outwritten by the small model on the side, which then
	// passed for the one answering (#126,
	// https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md#2026-10-06--intent-and-claims-126).
	asked := func(m string) bool { return call.Asked != "" && strings.Contains(m, call.Asked) }
	most, mostAsked := -1, false
	for m, u := range r.ModelUsage {
		better := u.OutputTokens > most || (u.OutputTokens == most && m < call.Model)
		if a := asked(m); a != mostAsked {
			better = a
		}
		if better {
			call.Model, most, mostAsked = m, u.OutputTokens, asked(m)
		}
		call.TokensIn += u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens
		call.TokensCached += u.CacheReadInputTokens
		call.TokensCacheW += u.CacheCreationInputTokens
		call.TokensOut += u.OutputTokens
	}
	call.CostUSD, call.Turns = r.CostUSD, r.NumTurns
	return r, true
}

// proposalsFrom extracts the YAML list from an answer, tolerating a code fence,
// and says what Mend mended of it; kinds, those the role writes, tell an
// item holding several keys where they go. The answer itself is tried first: a
// proposal may hold a code fence of its own (a doc's code block, moved by a
// patch). Only when it does not read is it taken from between the first and
// the last fence lines.
func proposalsFrom(answer string, kinds ...string) ([]byte, []string, error) {
	s := strings.TrimSpace(answer)
	if s == "[]" { // nothing to propose, said: a part whose share says nothing of the doc
		return []byte("[]\n"), nil, nil
	}
	s, mended := Mend(s)
	var list []map[string]any
	if err := yaml.Unmarshal([]byte(s), &list); err != nil && slices.Contains(kinds, "covers") {
		// A tester's `covers:` written at the top level, not as an item
		// (#2092): read as the `- covers:` item(s) it means.
		if lifted, n := topLevelCovers(s, kinds); n > 0 && yaml.Unmarshal([]byte(lifted), &list) == nil {
			s = lifted
			mended = append(mended, fmt.Sprintf("%d `covers:` block(s) written at the top level, not as a list item: read as `- covers:` item(s)", n))
		}
	}
	if err := yaml.Unmarshal([]byte(s), &list); err != nil || len(list) == 0 {
		// What the reader says is kept: the agent is asked again with it.
		why := "an empty list"
		if err != nil {
			why = err.Error()
		}
		lines := strings.Split(s, "\n")
		first, last := -1, -1
		for i, l := range lines {
			if strings.HasPrefix(l, "```") {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		// Between the fences, read as an answer of its own: a fenced `[]`
		// is nothing to propose too (#2281).
		if first >= 0 && last > first {
			out, m, err := proposalsFrom(strings.Join(lines[first+1:last], "\n"), kinds...)
			outside := slices.ContainsFunc(append(slices.Clone(lines[:first]), lines[last+1:]...), func(l string) bool {
				l = strings.TrimPrefix(strings.TrimSpace(l), "- ")
				return slices.ContainsFunc(kinds, func(k string) bool { return strings.HasPrefix(l, k+":") })
			})
			if err != nil || !outside {
				return out, m, err
			}
			why = "a proposal outside the fenced list; give every proposal in the one list" // never dropped
		} else if out, m, ok := afterProse(lines, kinds); ok {
			return out, m, nil
		}
		return nil, nil, fmt.Errorf("expected a YAML list of proposals (%s)", why)
	}
	dropped := false
	for i, m := range list {
		if len(m) > 1 {
			said, err := besidePatch(m)
			if err != nil {
				return nil, nil, fmt.Errorf("proposal %d: %w", i+1, err)
			}
			if said != "" {
				dropped = true
				mended = append(mended, fmt.Sprintf("proposal %d held %s", i+1, said))
			}
		}
		switch len(m) {
		case 1:
		case 0:
			return nil, nil, fmt.Errorf("proposal %d holds no kind; each holds exactly one", i+1)
		default:
			return nil, nil, fmt.Errorf("proposal %d holds %d kinds (%s); each holds exactly one%s", i+1, len(m), strings.Join(slices.Sorted(maps.Keys(m)), ", "), whereKeysGo(m, kinds))
		}
	}
	if dropped {
		out, err := yaml.Marshal(list)
		if err != nil {
			return nil, nil, err
		}
		return out, mended, nil
	}
	return []byte(s + "\n"), mended, nil
}

// afterProse reads an answer that opens on prose, then its list: the list
// from its first item of a kind the role writes (`- patch:`), the prose
// said as skipped (decision 16 of ADR-0078's 2026-12-13 amendment: 1 of 8
// unreadable answers of 12-11 was a sentence before the YAML). Never when
// the prose itself holds a key of a kind (`patch:` with no `- `): it may
// be a proposal, and is never cut (#1148).
func afterProse(lines, kinds []string) ([]byte, []string, bool) {
	if len(kinds) == 0 {
		kinds = slices.Collect(maps.Keys(contracts))
	}
	isKind := func(l string, dash bool) bool {
		if dash {
			var ok bool
			if l, ok = strings.CutPrefix(l, "- "); !ok {
				return false
			}
		}
		return slices.ContainsFunc(kinds, func(k string) bool { return strings.HasPrefix(l, k+":") })
	}
	first := slices.IndexFunc(lines, func(l string) bool { return isKind(l, true) })
	if first <= 0 {
		return nil, nil, false
	}
	prose := lines[:first]
	if slices.ContainsFunc(prose, func(l string) bool {
		return isKind(strings.TrimPrefix(strings.TrimSpace(l), "- "), false)
	}) {
		return nil, nil, false
	}
	out, mended, err := proposalsFrom(strings.Join(lines[first:], "\n"), kinds...)
	if err != nil {
		return nil, nil, false
	}
	said := Clip(strings.Join(strings.Fields(strings.Join(prose, " ")), " "), 200)
	return out, append([]string{fmt.Sprintf("prose before the list, %d line(s), skipped: %q", first, said)}, mended...), true
}

// BeforeProse reads an answer whose list is followed by prose: the list
// from its first line, an item of a kind the role writes (`- note:`), to
// its last line, such an item, a line indented under one, or an empty
// one; the prose after it said as skipped, and given back, for the role
// to read what it may hold. Never when the prose holds a key of a kind:
// it may be a proposal, and is never cut (#1148).
func BeforeProse(answer string, kinds []string) (list []byte, prose string, mended []string, ok bool) {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(answer, "\r\n", "\n")), "\n")
	isKind := func(l string) bool {
		l = strings.TrimPrefix(strings.TrimSpace(l), "- ")
		return slices.ContainsFunc(kinds, func(k string) bool { return strings.HasPrefix(l, k+":") })
	}
	if len(kinds) == 0 || !strings.HasPrefix(lines[0], "- ") || !isKind(lines[0]) {
		return nil, "", nil, false
	}
	end := 1
	for end < len(lines) && (strings.TrimSpace(lines[end]) == "" || strings.HasPrefix(lines[end], " ") || strings.HasPrefix(lines[end], "\t") || strings.HasPrefix(lines[end], "- ") && isKind(lines[end])) {
		end++
	}
	after := lines[end:]
	if len(after) == 0 || slices.ContainsFunc(after, isKind) {
		return nil, "", nil, false
	}
	out, mended, err := proposalsFrom(strings.Join(lines[:end], "\n"), kinds...)
	if err != nil {
		return nil, "", nil, false
	}
	prose = strings.Join(after, "\n")
	said := Clip(strings.Join(strings.Fields(prose), " "), 200)
	return out, prose, append([]string{fmt.Sprintf("prose after the list, %d line(s), skipped: %q", len(after), said)}, mended...), true
}

// topLevelCovers rewrites each `covers:` block written at the top level of
// an answer, a mapping or a list of them under it, as the `- covers:`
// item(s) it means, one an entry, in its place: the answer's other items
// are kept as written. It says how many blocks it rewrote; a block that
// does not read as covers entries is left as it is (#2092).
func topLevelCovers(answer string, kinds []string) (string, int) {
	lines := strings.Split(answer, "\n")
	isKind := func(l string) bool { // a top-level item of a kind: `- patch:`
		l = strings.TrimPrefix(l, "- ")
		return slices.ContainsFunc(kinds, func(k string) bool { return strings.HasPrefix(l, k+":") })
	}
	var out []string
	n := 0
	for i := 0; i < len(lines); i++ {
		head := strings.TrimRight(lines[i], " \t\r")
		if head != "covers:" && !strings.HasPrefix(head, "covers: ") {
			out = append(out, lines[i])
			continue
		}
		end, list := i+1, false
		if head == "covers:" {
			for j := i + 1; j < len(lines); j++ {
				if strings.TrimSpace(lines[j]) != "" {
					list = strings.HasPrefix(lines[j], "- ")
					break
				}
			}
		block:
			for ; end < len(lines); end++ {
				l := lines[end]
				switch {
				case strings.TrimSpace(l) == "", strings.HasPrefix(l, " "), strings.HasPrefix(l, "\t"):
				case list && strings.HasPrefix(l, "- ") && !isKind(l):
				default:
					break block
				}
			}
			for end > i+1 && strings.TrimSpace(lines[end-1]) == "" {
				end--
			}
		}
		var block map[string]any
		if yaml.Unmarshal([]byte(strings.Join(lines[i:end], "\n")), &block) != nil || len(block) != 1 {
			out = append(out, lines[i])
			continue
		}
		var entries []any
		switch v := block["covers"].(type) {
		case map[string]any:
			entries = []any{v}
		case []any:
			entries = v
		}
		items := make([]map[string]any, 0, len(entries))
		for _, e := range entries {
			if _, ok := e.(map[string]any); !ok {
				items = nil
				break
			}
			items = append(items, map[string]any{"covers": e})
		}
		text, err := yaml.Marshal(items)
		if len(items) == 0 || err != nil {
			out = append(out, lines[i])
			continue
		}
		out = append(out, strings.Split(strings.TrimRight(string(text), "\n"), "\n")...)
		n++
		i = end - 1
	}
	return strings.Join(out, "\n"), n
}

// Clip is a text cut to n runes, "…" said where it was cut.
func Clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// besidePatch drops from an item holding a diff under `patch` the keys an
// agent wrote beside it that the diff already says (#1148): a `file` or
// `path` naming the file it changes, a `content` that is the text the diff
// gives a new file. It says what it dropped; "" when none, the item then
// left to be refused as it is. A key that says otherwise than the diff is
// refused, named.
func besidePatch(m map[string]any) (string, error) {
	diff, ok := m["patch"].(string)
	if !ok {
		return "", nil
	}
	files := intent.PatchFiles(diff)
	var said []string
	for _, key := range []string{"file", "path"} {
		v, ok := m[key]
		if !ok {
			continue
		}
		f, _ := v.(string)
		if f == "" || !slices.Contains(files, path.Clean(strings.TrimPrefix(f, "b/"))) {
			return "", fmt.Errorf("its `%s:` (%v) beside its patch is not a file the patch changes (%s): write the patch alone, its file named in its `+++` line", key, v, strings.Join(files, ", "))
		}
		delete(m, key)
		said = append(said, fmt.Sprintf("a `%s:` beside its patch, the patch's own file: left out", key))
	}
	if v, ok := m["content"]; ok {
		c, _ := v.(string)
		if len(files) != 1 || !strings.Contains(diff, "--- /dev/null") || strings.TrimRight(c, "\n") != strings.TrimRight(newFileText(diff), "\n") {
			return "", fmt.Errorf("its `content:` beside its patch is not the text the patch gives a new file: send either the patch or the file's content, not both")
		}
		delete(m, "content")
		said = append(said, "a `content:` beside its patch, the text the patch gives its new file: left out")
	}
	return strings.Join(said, "; "), nil
}

// newFileText is the text a diff gives the file it creates: its added
// lines.
func newFileText(diff string) string {
	var b strings.Builder
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "+++") {
			b.WriteString(l[1:] + "\n")
		}
	}
	return b.String()
}

// whereKeysGo says, of an item holding several keys where one kind goes,
// where they go. Several kinds: an item each. A key no kind is named by is
// a key of a proposal, written under its kind, indented: the kind whose
// shape holds them all is named, among those the role writes (kinds; none
// given, any). A reviewer's lens wrote a finding's `decision` and `cause`
// as an item of their own (#490, #492) and, asked again only for valid
// YAML, wrote them so again.
func whereKeysGo(m map[string]any, kinds []string) string {
	var keys []string
	for k := range m {
		if _, kind := contracts[k]; !kind {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return ": write each as an item of its own"
	}
	slices.Sort(keys)
	are, them := "is no kind, but a key", "it"
	if len(keys) > 1 {
		are, them = "are no kind, but keys", "them"
	}
	said := strings.Join(keys[:len(keys)-1], ", ")
	if said != "" {
		said += " and "
	}
	said += keys[len(keys)-1]
	if len(kinds) == 0 {
		kinds = slices.Collect(maps.Keys(contracts))
	}
	var holders []string
	for _, kind := range kinds {
		shape, ok := contracts[kind]
		if !ok || engineOnly[kind] {
			continue
		}
		top := shapeKeys(shape)
		if !slices.ContainsFunc(keys, func(k string) bool { return !top[k] }) {
			holders = append(holders, kind)
		}
	}
	if len(holders) == 1 {
		return fmt.Sprintf(": %s %s of a `%s`, written under `- %s:`, indented, beside its other keys", said, are, holders[0], holders[0])
	}
	return fmt.Sprintf(": %s %s of a proposal, written under its kind, indented, as the answer's shape shows %s", said, are, them)
}

// shapeKeys are the keys a kind's shape names at its top: those of its
// map, and those its comment adds (a finding's `decision`); not those of a
// map inside it (a cause's `path`, which goes under the cause), nor words
// in a quoted text.
func shapeKeys(shape string) map[string]bool {
	keys := map[string]bool{}
	depth, quoted, from := 0, false, -1
	for i := 0; i < len(shape); i++ {
		c := shape[i]
		switch {
		case quoted:
			quoted = c != '"'
			continue
		case c == '"':
			quoted = true
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			depth--
		case c == ':' && from >= 0 && depth <= 1:
			keys[shape[from:i]] = true
		}
		word := c == '-' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		switch {
		case !word:
			from = -1
		case from < 0:
			from = i
		}
	}
	return keys
}

// lastLine is a command's last line of output, as a finding quotes it:
// its secrets masked (mask.Mask, #1215).
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(mask.Mask(s)), "\n")
	return lines[len(lines)-1]
}
