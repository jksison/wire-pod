package holidays

import "time"

// usRules are United States FEDERAL holidays only (per project decision).
// All are rule-computable, so no data file entries are required. Weekend
// observance follows the federal rule (Saturday -> Friday before, Sunday ->
// Monday after). State holidays are out of scope; add them via data/us.json
// if ever needed.
var usRules = []computedHoliday{
	{
		name: "New Year's Day", typ: TypeRegular,
		date: func(y int) time.Time { return time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Martin Luther King Jr. Day", typ: TypeRegular,
		date: func(y int) time.Time { return nthWeekday(y, time.January, time.Monday, 3) },
	},
	{
		name: "Washington's Birthday", typ: TypeRegular,
		date: func(y int) time.Time { return nthWeekday(y, time.February, time.Monday, 3) },
	},
	{
		name: "Memorial Day", typ: TypeRegular,
		date: func(y int) time.Time { return lastWeekday(y, time.May, time.Monday) },
	},
	// Juneteenth became a federal holiday in 2021.
	{
		name: "Juneteenth", typ: TypeRegular,
		date: func(y int) time.Time {
			if y < 2021 {
				return time.Time{}
			}
			return time.Date(y, time.June, 19, 0, 0, 0, 0, time.UTC)
		},
	},
	{
		name: "Independence Day", typ: TypeRegular,
		date: func(y int) time.Time { return time.Date(y, time.July, 4, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Labor Day", typ: TypeRegular,
		date: func(y int) time.Time { return nthWeekday(y, time.September, time.Monday, 1) },
	},
	// Federal name is Columbus Day; several states observe it as
	// Indigenous Peoples' Day.
	{
		name: "Columbus Day", typ: TypeRegular,
		date: func(y int) time.Time { return nthWeekday(y, time.October, time.Monday, 2) },
	},
	{
		name: "Veterans Day", typ: TypeRegular,
		date: func(y int) time.Time { return time.Date(y, time.November, 11, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Thanksgiving Day", typ: TypeRegular,
		date: func(y int) time.Time { return nthWeekday(y, time.November, time.Thursday, 4) },
	},
	{
		name: "Christmas Day", typ: TypeRegular,
		date: func(y int) time.Time { return time.Date(y, time.December, 25, 0, 0, 0, 0, time.UTC) },
	},
}
