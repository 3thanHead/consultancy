package lead

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Stage is how far a lead is towards becoming a client.
type Stage string

// The stages, in order. The database allows the same ones.
const (
	StageNew       Stage = "new"       // just added, nobody has spoken to them
	StageContacted Stage = "contacted" // we're talking to them
	StageQualified Stage = "qualified" // a fit: ready for the sales closer
	StageDiscovery Stage = "discovery" // working out what they need
	StageProposal  Stage = "proposal"  // they have our proposal
	StageAgreement Stage = "agreement" // proposal accepted, agreements out to sign
	StageWon       Stage = "won"       // signed: a client
	StageDeclined  Stage = "declined"  // they said no
	StageClosed    Stage = "closed"    // we stopped: not a fit, or they went quiet
)

// moves lists the stages each stage can move to. An open lead can end at any
// point, go forward, or go back one to correct a mistake. Every path to the
// sales stages goes through qualified. An ended lead can come back, but a won
// one is a client and stays won.
var moves = map[Stage][]Stage{
	StageNew:       {StageContacted, StageQualified, StageDeclined, StageClosed},
	StageContacted: {StageQualified, StageDeclined, StageClosed},
	StageQualified: {StageContacted, StageDiscovery, StageProposal, StageDeclined, StageClosed},
	StageDiscovery: {StageQualified, StageProposal, StageDeclined, StageClosed},
	StageProposal:  {StageDiscovery, StageAgreement, StageDeclined, StageClosed},
	StageAgreement: {StageProposal, StageWon, StageDeclined, StageClosed},
	StageWon:       {},
	StageDeclined:  {StageContacted},
	StageClosed:    {StageContacted},
}

// Move is a request to move a lead to another stage.
type Move struct {
	To     Stage
	Reason string // why; required for StageDeclined and StageClosed
	Actor  string // who asked
}

// StageChange is one move a lead made.
type StageChange struct {
	From      Stage     `json:"from"`
	To        Stage     `json:"to"`
	Reason    string    `json:"reason"`
	Actor     string    `json:"actor"`
	ChangedAt time.Time `json:"changed_at"`
}

// ErrStage means a lead can't move to a stage from the one it's at.
var ErrStage = errors.New("the lead can't move to that stage")

const maxReason = 1000

// Clean returns m with its reason trimmed, or ErrInvalid.
func (m Move) Clean() (Move, error) {
	if _, ok := moves[m.To]; !ok {
		return Move{}, fmt.Errorf("%w: stage isn't one a lead can have", ErrInvalid)
	}
	m.Reason = strings.TrimSpace(m.Reason)
	switch {
	case m.Reason == "" && (m.To == StageDeclined || m.To == StageClosed):
		return Move{}, fmt.Errorf("%w: a reason is required to move a lead to %s", ErrInvalid, m.To)
	case utf8.RuneCountInString(m.Reason) > maxReason:
		return Move{}, fmt.Errorf("%w: reason is longer than %d characters", ErrInvalid, maxReason)
	case strings.ContainsRune(m.Reason, 0):
		return Move{}, fmt.Errorf("%w: reason has a character that isn't allowed", ErrInvalid)
	}
	return m, nil
}

// CheckMove returns ErrStage unless a lead can move from one stage to another.
func CheckMove(from, to Stage) error {
	if slices.Contains(moves[from], to) {
		return nil
	}
	if len(moves[from]) == 0 {
		return fmt.Errorf("%w: it's %s, which is final", ErrStage, from)
	}
	return fmt.Errorf("%w: from %s it can move to %v", ErrStage, from, moves[from])
}
