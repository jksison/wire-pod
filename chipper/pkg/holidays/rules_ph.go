package holidays

import "time"

// phRules are Philippine REGULAR non-working holidays derivable from rules.
// Philippine holidays do NOT shift when they fall on a weekend (workers who
// report are paid a premium), so no observance adjustment applies.
//
// Special (non-working) and additional-special days — Ninoy Aquino Day,
// All Saints' / All Souls, Immaculate Conception, Christmas Eve, New Year's
// Eve, Black Saturday, Chinese New Year — are intentionally excluded per
// project scope; the data/ph.json schema supports declaring them
// (type: "special") should that ever change.
var phRules = []computedHoliday{
	{
		name: "New Year's Day", typ: TypeRegular,
		date: func(y int) time.Time { return time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC) },
	},
	// Holy Week (movable feasts computed from Easter):
	{
		name: "Maundy Thursday", typ: TypeRegular,
		date: func(y int) time.Time { return easter(y).AddDate(0, 0, -3) },
	},
	{
		name: "Good Friday", typ: TypeRegular,
		date: func(y int) time.Time { return easter(y).AddDate(0, 0, -2) },
	},
	{
		name: "Day of Valor", typ: TypeRegular, // R.A. 3022
		date: func(y int) time.Time { return time.Date(y, time.April, 9, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Labor Day", typ: TypeRegular, // Act No. 2711
		date: func(y int) time.Time { return time.Date(y, time.May, 1, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Araw ng Kalayaan (Independence Day)", typ: TypeRegular,
		// R.A. 4166 moved the celebration from July 4 to June 12 effective
		// 1965; per the maintained holiday list, July 4 was observed in
		// 1947-1964.
		date: func(y int) time.Time {
			if y >= 1947 && y < 1965 {
				return time.Date(y, time.July, 4, 0, 0, 0, 0, time.UTC)
			}
			return time.Date(y, time.June, 12, 0, 0, 0, 0, time.UTC)
		},
	},
	{
		name: "National Heroes Day", typ: TypeRegular,
		date: func(y int) time.Time { return lastWeekday(y, time.August, time.Monday) },
	},
	{
		name: "Bonifacio Day", typ: TypeRegular,
		date: func(y int) time.Time { return time.Date(y, time.November, 30, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Rizal Day", typ: TypeRegular,
		date: func(y int) time.Time { return time.Date(y, time.December, 30, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Christmas Day", typ: TypeRegular,
		date: func(y int) time.Time { return time.Date(y, time.December, 25, 0, 0, 0, 0, time.UTC) },
	},
}
