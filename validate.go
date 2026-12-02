// Copyright (c) 2025-2026 Lufox Digital GmbH
// SPDX-License-Identifier: MIT.

package cron

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// SpecAnalysis contains detailed information about a parsed cron specification.
// It provides insight into the schedule without requiring job registration.
type SpecAnalysis struct {
	// Valid indicates whether the spec was successfully parsed.
	Valid bool

	// Error contains the parsing error if Valid is false.
	Error error

	// NextRun is the next scheduled execution time from now.
	// Zero if the spec is invalid or represents a one-time past event.
	NextRun time.Time

	// Location is the timezone for the schedule.
	// Defaults to time.Local unless TZ= or CRON_TZ= is specified.
	Location *time.Location

	// Fields contains the original field values from the spec.
	// Keys, for the fields the spec writes under the parser's options:
	// "second", "minute", "hour", "day_of_month", "month", "day_of_week", "year"
	// For descriptors, this will be empty.
	Fields map[string]string

	// IsDescriptor indicates if the spec uses a descriptor (@hourly, @every, etc.)
	IsDescriptor bool

	// Interval is the duration for @every expressions.
	// Zero for non-@every specs.
	Interval time.Duration

	// Schedule is the parsed schedule, available for further introspection.
	// Nil if the spec is invalid.
	Schedule Schedule

	// Description is the spec in English, as DescribeSpec gives it.
	// Empty if the spec is invalid.
	Description string

	// DescriptionNote spells out the values the hash key picks, as
	// DescribeSpecNote gives it, and the windows in which a written zone is
	// off the shift the description states. Empty unless a field has a
	// hashed step or a hashed day of the month, or the zone has a window.
	DescriptionNote string

	// Warnings contains non-fatal warnings about the schedule.
	// These don't prevent parsing but may indicate unexpected behavior:
	// day of month and day of week both restricted (AND logic), a spec that
	// never runs, one with no run ahead, and an hour range that wraps past
	// midnight on a restricted day. See docs/API_REFERENCE.md.
	Warnings []string
}

// ValidateSpec validates a cron expression without scheduling a job.
// It returns nil if the spec is valid, or an error describing the problem.
//
// By default, it uses the standard parser (5-field cron + descriptors).
// Pass a ParseOption to customize validation (e.g., to require seconds field).
//
// Example:
//
//	// Validate user input
//	if err := cron.ValidateSpec(userInput); err != nil {
//	    return fmt.Errorf("invalid cron expression: %w", err)
//	}
//
//	// Validate with seconds field
//	if err := cron.ValidateSpec(userInput, cron.Second|cron.Minute|cron.Hour|cron.Dom|cron.Month|cron.Dow); err != nil {
//	    // Handle error
//	}
func ValidateSpec(spec string, options ...ParseOption) error {
	parser := getParserForOptions(options)
	_, err := parser.Parse(spec)
	return err
}

// ValidateSpecWith validates a cron expression using any ScheduleParser implementation.
// This is useful when you have a custom parser or a pre-configured Parser instance.
//
// Example:
//
//	// Validate with a custom parser instance
//	parser := cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Hash).
//		WithHashKey("my-job")
//	if err := cron.ValidateSpecWith("H * * * * *", parser); err != nil {
//	    // Handle error
//	}
func ValidateSpecWith(spec string, parser ScheduleParser) error {
	if parser == nil {
		return errors.New("cron: parser is nil")
	}
	_, err := parser.Parse(spec)
	return err
}

// ValidateSpecs validates multiple cron expressions at once.
// It returns a map of index to error for any invalid specs.
// If all specs are valid, returns an empty map (not nil).
//
// This is useful for:
//   - Validating configuration files before deployment
//   - Bulk validation with detailed error reporting
//   - Pre-flight checks before registering multiple jobs
//
// Example:
//
//	specs := []string{"* * * * *", "invalid", "0 9 * * MON-FRI", "bad"}
//	errors := cron.ValidateSpecs(specs)
//	if len(errors) > 0 {
//	    for idx, err := range errors {
//	        log.Printf("Spec %d is invalid: %v", idx, err)
//	    }
//	}
//
//	// For all-or-nothing validation:
//	if len(errors) > 0 {
//	    return fmt.Errorf("invalid specs: %v", errors)
//	}
//	// Now safe to add all specs
//	for _, spec := range specs {
//	    c.AddFunc(spec, handler)
//	}
func ValidateSpecs(specs []string, options ...ParseOption) map[int]error {
	errs := make(map[int]error)
	parser := getParserForOptions(options)

	for i, spec := range specs {
		if _, err := parser.Parse(spec); err != nil {
			errs[i] = err
		}
	}

	return errs
}

// AnalyzeSpec provides detailed analysis of a cron expression.
// It returns a SpecAnalysis struct containing validation status,
// next run time, parsed fields, and other metadata.
//
// This is useful for:
//   - Configuration validation with detailed feedback
//   - UI previews showing when a job will run
//   - Debugging cron expressions
//   - Import/migration validation
//
// Example:
//
//	result := cron.AnalyzeSpec("0 9 * * MON-FRI")
//	if !result.Valid {
//	    log.Printf("Invalid: %v", result.Error)
//	} else {
//	    log.Printf("Next run: %v", result.NextRun)
//	    log.Printf("Fields: %v", result.Fields)
//	}
func AnalyzeSpec(spec string, options ...ParseOption) SpecAnalysis {
	if spec == "" { // before the options, which may be invalid
		return standardParser.AnalyzeSpec(spec)
	}
	return getParserForOptions(options).AnalyzeSpec(spec)
}

// AnalyzeSpec analyzes spec as p parses it, with p's own settings, as its
// hash key; see the package function AnalyzeSpec. WithSchedulerLocation
// names the zone that Description gives a written zone's shift from; callers
// in a running scheduler pass c.Location(). Without it Description gives the
// shift from UTC only.
// WithParseOptions is ignored.
func (p Parser) AnalyzeSpec(spec string, opts ...DescribeOption) SpecAnalysis {
	result := SpecAnalysis{
		Fields: make(map[string]string),
	}

	// Handle empty spec early
	if len(spec) == 0 {
		result.Error = ErrEmptySpec
		return result
	}

	// Parse the spec
	schedule, err := p.Parse(spec)
	if err != nil {
		result.Error = err
		return result
	}

	result.Valid = true
	result.Schedule = schedule
	result.Description, result.DescriptionNote, _ = p.describe(spec, newDescribeConfig(opts).sched)

	// Extract location and analyze the spec
	result.analyzeSpec(spec, p)

	// Check for DOM/DOW AND logic warning
	result.checkDomDowWarning()
	result.checkNeverRuns()

	// Calculate next run time
	now := time.Now()
	result.NextRun = schedule.Next(now)
	result.checkNoRunAhead(now)
	result.checkWrappedHours(spec, p)

	return result
}

// AnalyzeSpecWithHash analyzes a cron expression containing H hash expressions.
// This is like AnalyzeSpec but takes a hash seed for resolving H expressions.
// The seed should be a unique identifier (like a job name) that produces
// deterministic, distributed scheduling times.
//
// Example:
//
//	result := AnalyzeSpecWithHash("H H * * *", Minute|Hour|Dom|Month|Dow|Hash, "my-job")
//	if result.Valid {
//	    log.Printf("Next run: %v", result.NextRun)
//	}
func AnalyzeSpecWithHash(spec string, options ParseOption, hashSeed string) SpecAnalysis {
	if spec == "" { // before the options, which may be invalid
		return standardParser.AnalyzeSpec(spec)
	}
	return NewParser(options).WithHashKey(hashSeed).AnalyzeSpec(spec)
}

// checkDomDowWarning adds a warning if both DOM and DOW are restricted.
// This helps users understand that AND logic is used (both must match).
func (r *SpecAnalysis) checkDomDowWarning() {
	if r.Schedule == nil {
		return
	}

	spec, ok := r.Schedule.(*SpecSchedule)
	if !ok {
		return
	}

	// Check if both DOM and DOW are restricted (neither has starBit)
	// and DowOrDom is not enabled (meaning AND logic is in effect)
	if spec.Dom&starBit == 0 && spec.Dow&starBit == 0 && !spec.DowOrDom {
		r.Warnings = append(r.Warnings,
			"both day-of-month and day-of-week are restricted - using AND logic "+
				"(both must match); use DowOrDom parser option for legacy OR behavior")
	}
}

// neverRunsWarning is the warning for a spec whose days the calendar never has.
const neverRunsWarning = "never runs - no calendar date matches the day-of-month, day-of-week, month and year fields together"

// checkNeverRuns warns about a spec whose days the calendar never has, as its
// description says (G11 in docs/DESCRIBE.md). That is decided from the parsed
// fields, not from a zero NextRun, which a year in the past also gives.
func (r *SpecAnalysis) checkNeverRuns() {
	if r.Description != neverRuns {
		return
	}
	w := neverRunsWarning
	if r.hashInDates() {
		w += ", for any hash key"
	}
	r.Warnings = append(r.Warnings, w)
}

// hashInDates reports an H in the day-of-month, month or day-of-week field.
func (r *SpecAnalysis) hashInDates() bool {
	return containsHashExpr([]string{r.Fields["day_of_month"], r.Fields[unitMonth], r.Fields["day_of_week"]})
}

// checkNoRunAhead warns about a spec with no run within the years Next
// searches after now, when its description is not "never runs". The values
// the hash key picks can still miss every date ("0 0 H(29-31) 2 *" with a key
// that picks the 30th). Otherwise Next, searching on past its limit, decides:
// the year of the next run, or none.
func (r *SpecAnalysis) checkNoRunAhead(now time.Time) {
	s, ok := r.Schedule.(*SpecSchedule)
	if !ok || !r.NextRun.IsZero() || r.Description == neverRuns {
		return
	}
	if !dayInYears(s, calendarYears(s.Year)) {
		// Without a description (a cached spec whose zone no longer loads)
		// a spec without H gets here too.
		w := neverRunsWarning
		if r.hashInDates() {
			w += ", for this hash key"
		}
		r.Warnings = append(r.Warnings, w)
		return
	}
	span := s.searchSpan()
	if y, ok := nextRunYear(s, now); ok {
		unit := years.name + "s"
		if span == 1 {
			unit = years.name
		}
		r.Warnings = append(r.Warnings, fmt.Sprintf("the next run is in %d, after the %d %s that Next searches; raise the limit with WithMaxSearchYears", y, span, unit))
		return
	}
	r.Warnings = append(r.Warnings, "no run left - it matches no time from now on")
}

// nextRunYear returns the year of the first run of s after now, as Next
// finds it with a limit as large as needed. Next searches the next 400 years.
// Past them a zone's listed transitions are over, and the calendar and the
// zone's yearly rule repeat every 400 years: Next searches the 400 after them
// with any year, and a later written year runs when its year in those 400
// does, each asked once.
func nextRunYear(s *SpecSchedule, now time.Time) (int, bool) {
	w, loc := *s, s.scheduleLocation(now)
	w.MaxSearchYears = 400
	if next := w.Next(now); !next.IsZero() {
		return next.In(loc).Year(), true
	}
	end := now.In(loc).Year() + 400
	w.Year = nil
	next := w.Next(time.Date(end+1, time.January, 1, 0, 0, 0, 0, loc).Add(-time.Second))
	if next.IsZero() || s.Year == nil {
		return next.In(loc).Year(), !next.IsZero()
	}
	w.MaxSearchYears = 1
	first, runs := 0, map[int]bool{}
	for y := range s.Year {
		if y <= end || first != 0 && y >= first {
			continue
		}
		cycle := end + 1 + (y-end-1)%400
		ok, asked := runs[cycle]
		if !asked {
			next := w.Next(time.Date(cycle, time.January, 1, 0, 0, 0, 0, loc).Add(-time.Second))
			ok = !next.IsZero() && next.In(loc).Year() == cycle
			runs[cycle] = ok
		}
		if ok {
			first = y
		}
	}
	return first, first != 0
}

// analyzeSpec extracts metadata from the spec string.
func (r *SpecAnalysis) analyzeSpec(spec string, p Parser) {
	// Extract timezone
	_, remaining, _ := splitTimezone(spec)
	r.Location, _ = p.specZone(spec, r.Schedule)

	// Check for descriptors
	if strings.HasPrefix(remaining, "@") {
		r.IsDescriptor = true
		r.analyzeDescriptor()
		return
	}

	// Parse fields for non-descriptor specs
	r.parseFields(remaining, p)
}

// analyzeDescriptor extracts information from descriptor-style specs. The
// interval comes from the parsed schedule, so it is the rounded value the
// scheduler uses (90.4s reports as 1m30s).
func (r *SpecAnalysis) analyzeDescriptor() {
	switch s := r.Schedule.(type) {
	case AlignedSchedule:
		r.Interval = s.Interval
	case ConstantDelaySchedule:
		r.Interval = s.Delay
	}
}

// fieldNames are the Fields keys of places, in the same order.
var fieldNames = []string{unitSecond, unitMinute, unitHour, "day_of_month", unitMonth, "day_of_week"}

// parseFields names the fields of spec as p parses them: the year as p's
// options split it off (handleYearExtraction), then p's places in order,
// less an optional field the spec left out (writtenPlaces).
func (r *SpecAnalysis) parseFields(spec string, p Parser) {
	fields, year, _ := p.handleYearExtraction(strings.Fields(spec))
	written := writtenPlaces(p.options, len(fields))
	var names []string
	for i, place := range places {
		if written&place != 0 {
			names = append(names, fieldNames[i])
		}
	}
	if len(names) != len(fields) {
		return
	}
	for i, name := range names {
		r.Fields[name] = fields[i]
	}
	if year != "" {
		r.Fields["year"] = year
	}
}

// writtenPlaces returns the places a spec of n fields writes under options:
// all configured places, or, one short, all but the optional field that
// normalizeFields fills in (the day of week before the second, as there).
func writtenPlaces(options ParseOption, n int) ParseOption {
	all, optionals, _ := processOptionalFlags(options)
	switch {
	case optionals == 0 || countConfiguredFields(all) == n:
		return all
	case options&DowOptional > 0:
		return all &^ Dow
	default:
		return all &^ Second
	}
}

// looksLikeYear returns true if the field appears to be a year value or year expression.
// A field "looks like a year" if it contains a number >= 100, which distinguishes it
// from seconds (0-59), minutes (0-59), hours (0-23), days (1-31), months (1-12), dow (0-7).
func looksLikeYear(field string) bool {
	// Wildcard is ambiguous - could be any field
	if field == "*" || field == "?" {
		return false
	}
	// Check if any numeric part is >= 100 (clearly a year, not another cron field)
	for _, part := range strings.FieldsFunc(field, func(r rune) bool {
		return r == ',' || r == '-' || r == '/'
	}) {
		if year, err := strconv.Atoi(part); err == nil && year >= 100 {
			return true
		}
	}
	return false
}

// getParserForOptions returns a parser configured with the given options.
// If no options provided, returns the standard parser with descriptors enabled.
func getParserForOptions(options []ParseOption) Parser {
	p, err := tryParserForOptions(options)
	if err != nil {
		panic(err)
	}
	return p
}

// tryParserForOptions is getParserForOptions with invalid options returned
// as an error.
func tryParserForOptions(options []ParseOption) (Parser, error) {
	if len(options) == 0 {
		return standardParser, nil
	}

	// Use the provided options, ensuring Descriptor is included for common use
	opts := options[0]
	if opts&Descriptor == 0 {
		// Check if caller explicitly configured fields without Descriptor
		// If so, respect their choice. Otherwise, add it for convenience.
		hasFields := opts&(Second|Minute|Hour|Dom|Month|Dow) != 0
		if !hasFields {
			opts |= Descriptor
		}
	}

	return TryNewParser(opts)
}

// emptySpecMessage is the package-shared error text used when a spec string
// is empty. It backs both ErrEmptySpec here and the parser.parse() error.
const emptySpecMessage = "empty spec string"

// ErrEmptySpec is returned when an empty spec string is provided.
var ErrEmptySpec = &ValidationError{Message: emptySpecMessage}

// ValidationError represents a cron expression validation error.
type ValidationError struct {
	Message string
	Field   string // Optional: which field caused the error
	Value   string // Optional: the invalid value
}

func (e *ValidationError) Error() string {
	if e.Field != "" {
		return e.Message + " in " + e.Field + ": " + e.Value
	}
	return e.Message
}

// Every day of the month, every day of the week and every month, as bits.
const (
	allDom    = 1<<32 - 2
	allDow    = 1<<7 - 1
	allMonths = 1<<13 - 2
)

// checkWrappedHours warns about an hour range that wraps past midnight in a
// spec that restricts the day. The day applies to each run, so the runs after
// midnight fall on the day the spec names, not the day after: "0 22-2/2 * * 5"
// runs on Friday at 0:00, 2:00 and 22:00. When two schedules give the night
// into the next day exactly, the warning names them. A spec that runs every
// day gets no warning: both day fields cover their range, or, with the fields
// ORed (DowOrDom), one of them does.
func (r *SpecAnalysis) checkWrappedHours(spec string, p Parser) {
	s, ok := r.Schedule.(*SpecSchedule)
	if !ok {
		return
	}
	everyDom, everyDow := s.Dom&allDom == allDom, NormalizeDOW(s.Dow)&allDow == allDow
	ored := s.DowOrDom && (s.Dom|s.Dow)&starBit == 0
	items, morning := p.wrappedMorning(r.Fields[unitHour])
	if morning == 0 || everyDom && everyDow || ored && (everyDom || everyDow) {
		return
	}
	day, next, night := "the days the spec gives", "the day after", "each night into the next day"
	if v, ok := dowValue(r.Fields["day_of_week"]); ok && everyDom {
		day, next = time.Weekday(v%7).String(), time.Weekday((v+1)%7).String()
		night = day + " night into " + next
	}
	w := fmt.Sprintf("hours %s wrap past midnight, but the day applies to each run: %s on %s, not %s", strings.Join(items, " and "), hourRuns(morning), day, next)
	if evening, after, ok := wrapAdvice(spec, p, s, morning); ok {
		w += fmt.Sprintf(". For %s, use two schedules: %q and %q", night, evening, after)
	}
	r.Warnings = append(r.Warnings, w)
}

// wrappedMorning returns the items of an hour field whose range wraps past
// midnight ("22-2", "22-2/2", "H(22-2)") and the hours after midnight that
// they select.
func (p Parser) wrappedMorning(field string) (items []string, morning uint64) {
	for item := range strings.SplitSeq(field, ",") {
		rng, _, _ := strings.Cut(item, "/")
		lo, hi, found := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(rng, "H("), ")"), "-")
		a, errA := mustParseInt(lo)
		b, errB := mustParseInt(hi)
		if !found || errA != nil || errB != nil || a <= b {
			continue
		}
		// The field parsed, so the item does.
		bits, _ := getRangeWithHash(item, p.fieldBounds(hours), p.hashKey, p.options&Hash != 0)
		items, morning = append(items, item), morning|bits&(1<<(b+1)-1)
	}
	return items, morning
}

// wrapAdvice returns two schedules for spec: its other hours on its days, and
// its morning hours on the day after. ok is false unless that is exact: one
// hour item without H, a day of the week without H, L or #, and every day of
// the month, every month and every year, so that no month or year boundary
// drops a morning run.
func wrapAdvice(spec string, p Parser, s *SpecSchedule, morning uint64) (evening, after string, ok bool) {
	tz, rest, _ := splitTimezone(spec)
	fields, year, _ := p.handleYearExtraction(strings.Fields(rest))
	at := map[ParseOption]int{}
	written := writtenPlaces(p.options, len(fields))
	for _, place := range places {
		if written&place != 0 {
			at[place] = len(at)
		}
	}
	hour, okHour := at[Hour]
	day, okDay := at[Dow]
	if !okHour || !okDay || strings.ContainsAny(fields[hour], ",H") || containsHashExpr(fields[day:day+1]) ||
		!everyDate(s) || s.Hour&^morning == 0 {
		return "", "", false
	}
	dows := NormalizeDOW(s.Dow) & allDow
	a, b := slices.Clone(fields), slices.Clone(fields)
	a[hour], b[hour] = bitsField(s.Hour&^morning, 23), bitsField(morning, 23)
	b[day] = bitsField((dows<<1|dows>>6)&allDow, 6)
	prefix, suffix := "", ""
	if tz != "" {
		prefix = spec[:strings.Index(spec, " ")+1]
	}
	if year != "" {
		suffix = " " + year
	}
	return prefix + strings.Join(a, " ") + suffix, prefix + strings.Join(b, " ") + suffix, true
}

// everyDate reports a schedule that runs on every day of the month, every
// month and every year, with the days of the week ANDed and without L, W or #.
// Under DowOrDom a day of the month written without a star ("1-31" beside
// "*/2" with StepWildcard) would OR with the advised day list.
func everyDate(s *SpecSchedule) bool {
	return s.Dom&allDom == allDom && s.Month&allMonths == allMonths && len(s.Year) == 0 &&
		len(s.DowConstraints) == 0 && (!s.DowOrDom || s.Dom&starBit != 0)
}

// bitsField writes the values 0 to last set in bits as a field, with three or
// more in a row as a range: "0,2", "22,23", "0-2", "2-6".
func bitsField(bits uint64, last int) string {
	var items []string
	for v := 0; v <= last; v++ {
		if bits&(1<<v) == 0 {
			continue
		}
		end := v
		for end < last && bits&(1<<(end+1)) != 0 {
			end++
		}
		switch {
		case end-v >= 2:
			items = append(items, fmt.Sprintf("%d-%d", v, end))
		case end > v:
			items = append(items, strconv.Itoa(v), strconv.Itoa(end))
		default:
			items = append(items, strconv.Itoa(v))
		}
		v = end
	}
	return strings.Join(items, ",")
}

// dowValue reads one day of the week, by name or number (0 to 7).
func dowValue(s string) (uint, bool) {
	if v, ok := dow.names[strings.ToLower(s)]; ok {
		return v, true
	}
	v, err := mustParseInt(s)
	return v, err == nil && v <= 7
}

// hourValues returns the hours set in bits, in order.
func hourValues(bits uint64) []string {
	var hours []string
	for h := range 24 {
		if bits&(1<<h) != 0 {
			hours = append(hours, strconv.Itoa(h))
		}
	}
	return hours
}

// hourRuns names the hours set in bits for a warning: "hour 2 runs", "hours 0
// and 2 run", "hours 0, 1, and 2 run".
func hourRuns(bits uint64) string {
	h := hourValues(bits)
	switch len(h) {
	case 1:
		return "hour " + h[0] + " runs"
	case 2:
		return "hours " + h[0] + " and " + h[1] + " run"
	default:
		return "hours " + strings.Join(h[:len(h)-1], ", ") + ", and " + h[len(h)-1] + " run"
	}
}
