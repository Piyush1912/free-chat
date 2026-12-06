package busy

import "testing"

func TestBusiestFindsTheFourHoursWithMostPeople(t *testing.T) {
	var avg [hoursPerDay]float64
	for h := 18; h < 22; h++ {
		avg[h] = 10
	}
	avg[3] = 25 // one busy hour loses to four good ones
	if w, ok := Busiest(avg); !ok || w != (Window{From: 18, To: 22}) {
		t.Fatalf("Busiest = %+v, %v; want 18 to 22", w, ok)
	}
}

func TestBusiestWrapsPastMidnight(t *testing.T) {
	var avg [hoursPerDay]float64
	avg[22], avg[23], avg[0], avg[1] = 5, 9, 9, 5
	if w, ok := Busiest(avg); !ok || w != (Window{From: 22, To: 2}) {
		t.Fatalf("Busiest = %+v, %v; want 22 to 2", w, ok)
	}
}

func TestBusiestHasNoWindowForAnEmptyPlace(t *testing.T) {
	if _, ok := Busiest([hoursPerDay]float64{}); ok {
		t.Fatal("a place nobody was ever in has no busiest time")
	}
}

// day is a place sampled days times at every hour, with people[h] people
// each time.
func day(days int64, people func(h int) int64) Day {
	var d Day
	for h := range hoursPerDay {
		d.Samples[h] = days
		d.People[h] = days * people(h)
	}
	return d
}

func evenings(h int) int64 {
	if h >= 19 && h < 23 {
		return 30
	}
	return 2
}

func TestWindowsWaitForAWeekOfEveryHour(t *testing.T) {
	short := day(7, evenings)
	short.Samples[4] = 6 // one hour a sample short
	got := Windows(map[string]Day{
		"IN/Mumbai": day(7, evenings),
		"IN":        day(6, evenings),
		"IN/Pune":   short,
		"GB":        day(9, func(int) int64 { return 0 }),
	})
	if len(got) != 1 || got["IN/Mumbai"] != (Window{From: 19, To: 23}) {
		t.Fatalf("Windows = %v; want only Mumbai, 19 to 23", got)
	}
}

func TestAveragesAreRunningMeans(t *testing.T) {
	var d Day
	for h := range hoursPerDay {
		d.Samples[h], d.People[h] = 8, 8
	}
	d.People[12] = 20 // 2.5 a sample
	if avg := d.averages(); avg[12] != 2.5 || avg[0] != 1 {
		t.Fatalf("averages = %v", avg)
	}
}
