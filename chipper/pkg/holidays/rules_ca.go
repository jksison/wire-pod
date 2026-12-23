package holidays

import "time"

// caRules are Canadian statutory holidays with province/territory scope,
// per the maintained holiday list. All entries are rule-computable; nothing
// here needs data/ca.json (reserved for future declared additions).
//
// Regional naming: Victoria Day is National Patriotes Day in Quebec, and
// July 1 is known as Memorial Day in Newfoundland & Labrador.
//
// Historical note: National Day for Truth and Reconciliation is gated to
// 2021+, when it was created (Bill C-5). Establishment years for the other
// holidays are not gated; verify against official sources before relying on
// pre-2000 answers.
var caRules = []computedHoliday{
	{
		name: "New Year's Day", typ: TypeRegular,
		date: func(y int) time.Time { return time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Good Friday", typ: TypeRegular, except: []string{"QC"},
		date: func(y int) time.Time { return easter(y).AddDate(0, 0, -2) },
	},
	{
		name: "Easter Monday", typ: TypeRegular, regions: []string{"QC"},
		date: func(y int) time.Time { return easter(y).AddDate(0, 0, 1) },
	},
	{
		name: "Islander Day", typ: TypeRegular, regions: []string{"PE"},
		date: func(y int) time.Time { return nthWeekday(y, time.February, time.Monday, 3) },
	},
	{
		name: "Family Day", typ: TypeRegular, regions: []string{"BC", "AB", "SK", "ON", "NB"},
		date: func(y int) time.Time { return nthWeekday(y, time.February, time.Monday, 3) },
	},
	{
		name: "Heritage Day", typ: TypeRegular, regions: []string{"NS"},
		date: func(y int) time.Time { return nthWeekday(y, time.February, time.Monday, 3) },
	},
	{
		name: "Louis Riel Day", typ: TypeRegular, regions: []string{"MB"},
		date: func(y int) time.Time { return nthWeekday(y, time.February, time.Monday, 3) },
	},
	{
		name: "St. Patrick's Day", typ: TypeRegular, regions: []string{"NL"},
		date: func(y int) time.Time { return time.Date(y, time.March, 17, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "St. George's Day", typ: TypeRegular, regions: []string{"NL"},
		date: func(y int) time.Time { return time.Date(y, time.April, 23, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Victoria Day", typ: TypeRegular,
		except:        []string{"NB", "NS", "PE", "NL"},
		regionalNames: map[string]string{"QC": "National Patriotes Day"},
		// the Monday preceding May 25
		date: func(y int) time.Time { return weekdayOnOrBefore(y, time.May, 24, time.Monday) },
	},
	{
		name: "National Indigenous Peoples Day", typ: TypeRegular, regions: []string{"NT", "YT"},
		date: func(y int) time.Time { return time.Date(y, time.June, 21, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "St. Jean Baptiste Day", typ: TypeRegular, regions: []string{"QC"},
		date: func(y int) time.Time { return time.Date(y, time.June, 24, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Discovery Day", typ: TypeRegular, regions: []string{"NL"},
		date: func(y int) time.Time { return time.Date(y, time.June, 24, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Canada Day", typ: TypeRegular,
		regionalNames: map[string]string{"NL": "Memorial Day (Canada Day)"},
		date:          func(y int) time.Time { return time.Date(y, time.July, 1, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Nunavut Day", typ: TypeRegular, regions: []string{"NU"},
		date: func(y int) time.Time { return time.Date(y, time.July, 9, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Civic Holiday", typ: TypeRegular, regions: []string{"AB", "BC", "SK", "ON", "NB", "NU"},
		date: func(y int) time.Time { return nthWeekday(y, time.August, time.Monday, 1) },
	},
	{
		name: "Labour Day", typ: TypeRegular,
		date: func(y int) time.Time { return nthWeekday(y, time.September, time.Monday, 1) },
	},
	{
		name: "National Day for Truth and Reconciliation", typ: TypeRegular,
		date: func(y int) time.Time {
			if y < 2021 { // created by Bill C-5 in 2021
				return time.Time{}
			}
			return time.Date(y, time.September, 30, 0, 0, 0, 0, time.UTC)
		},
	},
	{
		name: "Thanksgiving", typ: TypeRegular, except: []string{"NB", "NS", "PE", "NL"},
		date: func(y int) time.Time { return nthWeekday(y, time.October, time.Monday, 2) },
	},
	{
		name: "Remembrance Day", typ: TypeRegular, except: []string{"ON", "QC", "NS", "NL"},
		date: func(y int) time.Time { return time.Date(y, time.November, 11, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Christmas Day", typ: TypeRegular,
		date: func(y int) time.Time { return time.Date(y, time.December, 25, 0, 0, 0, 0, time.UTC) },
	},
	{
		name: "Boxing Day", typ: TypeRegular, shift: "boxing", regions: []string{"ON"},
		date: func(y int) time.Time { return time.Date(y, time.December, 26, 0, 0, 0, 0, time.UTC) },
	},
}
