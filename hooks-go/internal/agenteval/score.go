package agenteval

import (
	"math"
	"slices"
)

// score compares the two versions on each measure.
func (s *Summary) score() {
	byMeasure := map[string][]CaseSummary{}
	var names []string
	for _, c := range s.Cases {
		if !slices.Contains(names, c.Measure) {
			names = append(names, c.Measure)
		}
		byMeasure[c.Measure] = append(byMeasure[c.Measure], c)
	}
	for _, name := range names {
		s.Measures = append(s.Measures, compareCases(name, byMeasure[name]))
	}
}

// compareCases fills in the difference, its interval, and the verdict.
//
// The interval is Agresti and Caffo's 95% interval for the difference of two
// proportions, averaged over the cases. It adds one pass and one failure to
// each side, so a handful of unanimous trials cannot produce a zero-width
// interval the way resampling them would. It speaks for the cases that ran,
// not for cases nobody wrote.
func compareCases(name string, cases []CaseSummary) Measure {
	const z = 1.96
	// Without a scored trial, any difference is possible.
	m := Measure{Name: name, Verdict: Inconclusive, Low: -1, High: 1}
	var raw, adjusted, variance, scored float64
	for _, c := range cases {
		basePassed, baseTotal := c.Base.scored()
		candidatePassed, candidateTotal := c.Candidate.scored()
		if baseTotal == 0 || candidateTotal == 0 {
			continue
		}
		scored++
		raw += candidatePassed/candidateTotal - basePassed/baseTotal
		p, q := (basePassed+1)/(baseTotal+2), (candidatePassed+1)/(candidateTotal+2)
		adjusted += q - p
		variance += p*(1-p)/(baseTotal+2) + q*(1-q)/(candidateTotal+2)
	}
	if scored == 0 {
		return m
	}
	margin := z * math.Sqrt(variance) / scored
	m.Difference = round(raw / scored)
	m.Low = round(math.Max(-1, adjusted/scored-margin))
	m.High = round(math.Min(1, adjusted/scored+margin))
	switch {
	case m.Low > 0:
		m.Verdict = Better
	case m.High < 0:
		m.Verdict = Worse
	}
	return m
}

func (t Tally) scored() (passed, total float64) {
	passed = float64(t.Outcomes[Passed])
	return passed, passed + float64(t.Outcomes[Failed])
}

func round(value float64) float64 { return math.Round(value*1000) / 1000 }
