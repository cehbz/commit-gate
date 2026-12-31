// clearbarrier.go implements `commit-gate clear-barrier` (DESIGN.md,
// Stopping at a failed login): the user lifts a session's barrier. It is human-only: the
// precheck denies it to the agent, and it runs the launch guard and asks
// for confirmation before it changes anything. The session's watches stay.
package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cehbz/commit-gate/barrier"
	"github.com/cehbz/commit-gate/confirm"
)

const clearBarrierUsage = "usage: commit-gate clear-barrier <session id>"

func cmdClearBarrier(args []string) int {
	if code := checkLaunchGuard("clear-barrier"); code != 0 {
		return code
	}
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return dieApprove("%s", clearBarrierUsage)
	}
	session := args[0]
	s, err := stateStore()
	if err != nil {
		return dieApprove("%s", err)
	}
	b, barred, err := s.Get(session)
	var what string
	switch {
	case errors.Is(err, barrier.ErrNotSession):
		return dieApprove("%s", err)
	case err != nil: // a record that can't be read still bars the session, so it can be lifted
		what = fmt.Sprintf("barred by a record that can't be read: %s", err)
	case !barred:
		fmt.Printf("commit-gate: session %s has no barrier\n", session)
		return 0
	default:
		what = fmt.Sprintf("barred since %s: `%s` failed to authenticate: %s", b.At.Local().Format(time.RFC3339), b.Command, b.Failure)
	}
	fmt.Printf("commit-gate: session %s is %s\n", session, what)
	if err := confirm.Confirm(fmt.Sprintf("commit-gate — lift the barrier of session %s?\n%s", session, what)); err != nil {
		return dieApprove("%s", err)
	}
	cleared, err := s.Clear(session)
	if err != nil {
		return dieApprove("%s", err)
	}
	if !cleared {
		fmt.Printf("commit-gate: session %s has no barrier\n", session)
		return 0
	}
	fmt.Printf("commit-gate: lifted the barrier of session %s\n", session)
	return 0
}
