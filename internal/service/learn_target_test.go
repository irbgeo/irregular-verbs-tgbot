package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The asked form must never be the shown one: "lay (past of lie) → enter past"
// has the shown word itself as the answer.
func TestBuildRoundTargetNeverEqualsAnchor(t *testing.T) {
	svc, _ := newLearnSvc()
	u := learnUser(map[string]WordProgress{
		"go": {
			Status: StatusStudy,
			Mode:   2,
		},
	})
	seen := map[[2]string]bool{}
	for a := 0; a < 3; a++ {
		for b := 0; b < 3; b++ {
			svc.rng = seqRng(a, b)
			sess := &Session{
				Mode: "learn",
				Base: "go",
			}
			svc.buildRound(u, sess)
			require.NotEqual(t, sess.AnchorKind, sess.TargetKind, "rng(%d,%d)", a, b)
			seen[[2]string{sess.AnchorKind, sess.TargetKind}] = true
		}
	}
	require.Len(t, seen, 6, "every anchor/target pair must be reachable: %v", seen)
}
