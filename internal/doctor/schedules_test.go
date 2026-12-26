package doctor

import (
	"testing"
	"time"
)

func TestValidateShifts(t *testing.T) {
	open := map[int32]interval{1: {"09:00", "18:00"}}
	morning := shiftInput{Day: 1, Slot: 30, interval: interval{"09:00", "12:00"}}
	afternoon := shiftInput{Day: 1, Slot: 15, interval: interval{"12:00", "17:00"}}
	if err := validateShifts([]shiftInput{morning, afternoon}, open); err != nil {
		t.Fatal(err)
	}
	if validateShifts([]shiftInput{morning, morning}, open) == nil {
		t.Fatal("accepted overlapping shifts")
	}
	for _, times := range [][]interval{
		{{"08:30", "10:00"}},
		{{"10:00", "10:00"}},
		{{"10:00", "11:00"}, {"10:30", "11:30"}},
		{{"11:00", "13:00"}},
	} {
		s := morning
		for _, b := range times {
			s.Breaks = append(s.Breaks, breakInput{interval: b})
		}
		if validateShifts([]shiftInput{s}, open) == nil {
			t.Errorf("accepted invalid breaks %v", times)
		}
	}
}

func TestAppointmentBoundaries(t *testing.T) {
	shifts := []shiftInput{{Day: 7, Slot: 30, interval: interval{"09:00", "17:00"}, Breaks: []breakInput{{interval: interval{"12:00", "13:00"}}}}}
	at := func(hour int) time.Time { return time.Date(2027, 1, 3, hour, 0, 0, 0, time.FixedZone("ICT", 7*3600)) }
	for _, tc := range []struct {
		start, end int
		ok         bool
	}{{9, 12, true}, {13, 17, true}, {11, 13, false}, {12, 13, false}, {8, 10, false}, {16, 18, false}} {
		if fits(shifts, at(tc.start), at(tc.end)) != tc.ok {
			t.Errorf("wrong result for %v", tc)
		}
	}
}
