// Package jst provides Japan Standard Time helpers for the daily batches.
// JST has no daylight saving time, so a fixed zone avoids depending on tzdata.
package jst

import "time"

// Location is UTC+9.
var Location = time.FixedZone("JST", 9*60*60)

// At returns hour:minute JST on the JST calendar day of t.
func At(t time.Time, hour, minute int) time.Time {
	j := t.In(Location)
	return time.Date(j.Year(), j.Month(), j.Day(), hour, minute, 0, 0, Location)
}

// NextDaily returns the first hour:minute JST strictly after now.
func NextDaily(now time.Time, hour, minute int) time.Time {
	next := At(now, hour, minute)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// StartOfDay returns 00:00 JST of the JST day containing t.
func StartOfDay(t time.Time) time.Time { return At(t, 0, 0) }
