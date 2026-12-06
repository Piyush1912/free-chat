// Package busy learns when each place is busy. Once an hour it counts the
// people in every city and country room and adds the count to a running
// average for that place and UTC hour of the day, kept in SQLite so it
// survives restarts. A place's busiest hours are shown only once every
// hour of its day has a week of samples: a guess from a few days would
// tell people to come back at a time that is not really busy.
package busy

const (
	// hoursPerDay is the number of UTC hours a place's day is split into.
	hoursPerDay = 24
	// WindowHours is how long a busiest window is: long enough to plan an
	// evening around, short enough to say something.
	WindowHours = 4
	// minSamples is how many samples every hour of a place needs before
	// its window is shown: one a day for a week, so each weekday counts.
	minSamples = 7
)

// Window is a place's busiest hours, as UTC hours of the day: from From up
// to, not including, To. To is less than From when it wraps past midnight.
type Window struct {
	From, To int
}

// Day is one place's samples: for each UTC hour, how many samples were
// taken and how many people they counted in all. People[h] / Samples[h]
// is the running average for hour h.
type Day struct {
	Samples [hoursPerDay]int64
	People  [hoursPerDay]int64
}

// isReady reports whether every hour of d has enough samples to trust.
func (d Day) isReady() bool {
	for _, n := range d.Samples {
		if n < minSamples {
			return false
		}
	}
	return true
}

// averages is the mean count for each hour of d. The caller checks
// isReady first, so no hour divides by zero.
func (d Day) averages() [hoursPerDay]float64 {
	var avg [hoursPerDay]float64
	for h := range avg {
		avg[h] = float64(d.People[h]) / float64(d.Samples[h])
	}
	return avg
}

// Busiest is the WindowHours-long window with the highest average,
// wrapping past midnight; on a tie the earliest start wins. ok is false
// when the place was always empty, which has no busiest time.
func Busiest(avg [hoursPerDay]float64) (w Window, ok bool) {
	best, bestFrom := 0.0, 0
	for from := range hoursPerDay {
		var sum float64
		for i := range WindowHours {
			sum += avg[(from+i)%hoursPerDay]
		}
		if sum > best {
			best, bestFrom = sum, from
		}
	}
	return Window{From: bestFrom, To: (bestFrom + WindowHours) % hoursPerDay}, best > 0
}

// Windows is the busiest window of every place whose samples are ready.
// Places not ready, or never with anyone in them, are left out, so a
// window is never made up.
func Windows(days map[string]Day) map[string]Window {
	out := make(map[string]Window, len(days))
	for place, d := range days {
		if !d.isReady() {
			continue
		}
		if w, ok := Busiest(d.averages()); ok {
			out[place] = w
		}
	}
	return out
}
