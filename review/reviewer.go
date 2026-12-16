package review

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// schema holds the reviewer's answer to its form.
const schema = `{"type":"object","properties":{"verdict":{"enum":["clean","findings"]},"findings":{"type":"array","items":{"type":"object","properties":{"file":{"type":"string"},"line":{"type":"integer"},"rule":{"type":"string"},"what":{"type":"string"},"fix":{"type":"string"}},"required":["file","line","rule","what","fix"]}}},"required":["verdict","findings"]}`

// Reviewer runs the claude command found on PATH.
type Reviewer struct {
	Dir   string        // the empty directory it runs in, made when missing
	Limit time.Duration // how long a run may take
}

// Review judges diff by s. A run that can't be made or gives no answer is a
// failed Result with its reason.
func (r Reviewer) Review(s Sources, diff string) Result {
	res := Result{Sources: s.Identity(), At: time.Now()}
	findings, err := r.run(s.prompt() + "\n## Change\n\n" + diff)
	switch {
	case err != nil:
		res.State, res.Reason = Failed, err.Error()
	case len(findings) > 0:
		res.State, res.Findings = Found, findings
	default:
		res.State = Clean
	}
	return res
}

// run gives claude the prompt on standard input, with none of the user's
// settings but their login (--safe-mode) and no tools, and returns the
// findings it answers with.
func (r Reviewer) run(prompt string) ([]Finding, error) {
	if err := os.MkdirAll(r.Dir, 0o755); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.Limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", "-p", "--model", "sonnet", "--safe-mode", "--tools", "",
		"--no-session-persistence", "--output-format", "json", "--json-schema", schema)
	cmd.Dir, cmd.Stdin = r.Dir, strings.NewReader(prompt)
	cmd.WaitDelay = time.Second // a child claude leaves behind holds its output open
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("no answer from claude in %s", r.Limit)
	}
	var answer struct {
		IsError bool     `json:"is_error"`
		Result  string   `json:"result"`
		Errors  []string `json:"errors"` // in place of Result when the run itself failed
		Verdict *struct {
			Verdict  string    `json:"verdict"`
			Findings []Finding `json:"findings"`
		} `json:"structured_output"`
	}
	decoded := json.Unmarshal(out.Bytes(), &answer)
	switch {
	case decoded == nil && answer.IsError:
		reason := strings.Join(append(answer.Errors, answer.Result), " ")
		if strings.TrimSpace(reason) == "" {
			reason = out.String()
		}
		return nil, errors.New("claude: " + strings.TrimSpace(reason))
	case err != nil:
		return nil, fmt.Errorf("claude: %w: %s", err, strings.TrimSpace(errb.String()+out.String()))
	case decoded != nil || answer.Verdict == nil || answer.Verdict.Findings == nil:
		return nil, fmt.Errorf("claude gave no structured answer: %s", strings.TrimSpace(out.String()))
	}
	v := answer.Verdict
	switch {
	case v.Verdict == "clean" && len(v.Findings) == 0:
		return nil, nil
	case v.Verdict == "findings" && len(v.Findings) > 0:
		return v.Findings, nil
	}
	return nil, fmt.Errorf("claude's verdict %q doesn't fit its %d findings", v.Verdict, len(v.Findings))
}
