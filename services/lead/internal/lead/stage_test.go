package lead_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/services/lead/internal/lead"
)

var allStages = []lead.Stage{lead.StageNew, lead.StageContacted, lead.StageQualified, lead.StageDiscovery,
	lead.StageProposal, lead.StageAgreement, lead.StageWon, lead.StageDeclined, lead.StageClosed}

// Whatever path a lead takes, it can't reach the sales stages without having
// been qualified.
func TestSalesStagesNeedQualified(t *testing.T) {
	reached := map[lead.Stage]bool{lead.StageNew: true}
	for changed := true; changed; {
		changed = false
		for from := range reached {
			for _, to := range allStages {
				if to != lead.StageQualified && !reached[to] && lead.CheckMove(from, to) == nil {
					reached[to], changed = true, true
				}
			}
		}
	}
	for _, s := range []lead.Stage{lead.StageDiscovery, lead.StageProposal, lead.StageAgreement, lead.StageWon} {
		if reached[s] {
			t.Errorf("%s can be reached without qualified", s)
		}
	}
}

func TestEndingAndReopening(t *testing.T) {
	for _, from := range allStages[:6] {
		for _, to := range []lead.Stage{lead.StageDeclined, lead.StageClosed} {
			if err := lead.CheckMove(from, to); err != nil {
				t.Errorf("%s to %s: %v", from, to, err)
			}
			if err := lead.CheckMove(to, lead.StageContacted); err != nil {
				t.Errorf("reopening from %s: %v", to, err)
			}
		}
	}
	for _, to := range allStages {
		if err := lead.CheckMove(lead.StageWon, to); !errors.Is(err, lead.ErrStage) {
			t.Errorf("won to %s = %v, want ErrStage", to, err)
		}
	}
}

func TestMoveClean(t *testing.T) {
	if m, err := (lead.Move{To: lead.StageDeclined, Reason: " Too expensive "}).Clean(); err != nil || m.Reason != "Too expensive" {
		t.Errorf("Clean = %+v, %v", m, err)
	}
	if _, err := (lead.Move{To: lead.StageContacted}).Clean(); err != nil {
		t.Errorf("contacted without a reason: %v", err)
	}
	for _, m := range []lead.Move{
		{To: "lunch"}, {},
		{To: lead.StageDeclined}, {To: lead.StageClosed, Reason: "  "},
		{To: lead.StageContacted, Reason: strings.Repeat("a", 1001)},
		{To: lead.StageContacted, Reason: "a\x00"},
	} {
		if _, err := m.Clean(); !errors.Is(err, lead.ErrInvalid) {
			t.Errorf("Clean(%.40v) = %v, want ErrInvalid", m, err)
		}
	}
}
