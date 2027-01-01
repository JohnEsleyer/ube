package audit

import (
	"strings"
	"testing"

	"github.com/ube-lang/ube-native/pkg/mapir"
)

func TestRunFlagsLowSignalAndForeign(t *testing.T) {
	m := &mapir.Map{
		World: &mapir.WorldInfo{
			Name:    "Demo",
			Summary: "Demonstrates audit rules for clarity.",
			File:    "world.ube",
		},
		Contracts: []mapir.ContractInfo{
			{
				Name:      "Clock",
				IsForeign: true,
				Summary:   "Provides wall-clock timestamps from the host.",
				File:      "contracts/clock.ube",
				Fns: []mapir.ContractFnInfo{
					{Name: "now", Intent: "TODO"},
				},
			},
		},
		Units: []mapir.UnitInfo{
			{
				Name:    "Billing",
				Summary: "Short summary",
				File:    "units/billing.ube",
				Fns: []mapir.FnInfo{
					{
						Name:   "compute_total",
						Intent: "Calculates the final invoice total including tax.",
						Line:   10,
						Steps: []mapir.StepInfo{
							{ID: "apply_discount", Summary: "Apply discount.", Line: 12},
						},
					},
				},
			},
		},
	}

	r := Run(m)
	if !r.HasWarnings() {
		t.Fatalf("expected warnings, got %+v", r.Findings)
	}

	out := RenderASCII(r)
	for _, want := range []string{"A0101", "A0001", "A0002"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected finding code %s in output:\n%s", want, out)
		}
	}
}

func TestRunCleanMap(t *testing.T) {
	m := &mapir.Map{
		Units: []mapir.UnitInfo{
			{
				Name:    "Pricing",
				Summary: "Computes retail prices with tax and discounts.",
				Fns: []mapir.FnInfo{
					{
						Name:   "fee",
						Intent: "Computes the handling fee for an order amount.",
						Steps: []mapir.StepInfo{
							{ID: "calc", Summary: "Multiply the base amount by the fee rate."},
						},
					},
				},
			},
		},
	}

	r := Run(m)
	if len(r.Findings) != 0 {
		t.Fatalf("expected no findings, got %+v", r.Findings)
	}
}
