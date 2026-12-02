# Schedule Descriptions

`DescribeSpec` turns a cron spec into an English sentence for people to read
next to the spec, such as in a UI, a log line or a validation message:

| Spec | Description |
|---|---|
| `0,15,30,45 * * * *` | at minutes 0, 15, 30, and 45 past the hour |
| `5/15 2 * * *` | at 2:05 am, 2:20 am, 2:35 am, and 2:50 am every day |
| `0 22-2/2 * * *` | at midnight, 2 am, and 10 pm every day |
| `*/7 9-17 * * *` | from 9 am thru 5:56 pm every day, at minutes 0, 7, 14, … 56 past each hour (every 7 minutes, starting over each hour) |
| `30 */2 * * *` | every 2 hours starting at 12:30 am in every day |

This file covers the API, the rules that pick the wording, the grammar every
description follows, and how the wording was tested and is extended.

## API

```go
func DescribeSpec(spec string, opts ...DescribeOption) (string, error)
func (p Parser) DescribeSpec(spec string, opts ...DescribeOption) (string, error)
func DescribeSpecNote(spec string, opts ...DescribeOption) (string, error)
func (p Parser) DescribeSpecNote(spec string, opts ...DescribeOption) (string, error)

func WithParseOptions(o ParseOption) DescribeOption // package function only
func WithSchedulerLocation(loc *time.Location) DescribeOption
```

- The package function parses as `AnalyzeSpec` does: the standard parser,
  or the options given with `WithParseOptions`. The `Parser` method uses the
  parser's own settings and ignores `WithParseOptions`.
- An invalid spec returns the parse error. A valid spec always gets a
  description and a nil error. A spec that never runs reads "never runs",
  within the limit in G11.
  Combinations of `H` that have no form (H17, H20) get the literal
  form: each written field by name, as written ("minute 0, hour 9, day
  of month H/10, month *, day of week 1-5"). A descriptor reads as its
  cron equivalent (P2), and an interval as it runs (P3). The `Parser`
  method uses the parser's minimum `@every` interval
  (`WithMinEveryInterval`); the package function uses the default, 1s.
- `H` needs no hash key: the description does not depend on it. With no
  key, `StrictDays` does not check a spec with `H` in the day of the month
  or the month when the value the key picks decides that check. When no
  key finds the day (`0 0 H(30-31) 2 *`), the parser's error returns.
- The description is made from the spec text as the parser splits it, not
  from the parsed schedule, because the parsed bits have lost what was
  written (`*/15` and `0,15,30,45` parse the same, but only one has a step).
- A spec with a `TZ=`/`CRON_TZ=` prefix names its zone and the zone's shift
  from UTC ("Kolkata time, 5 hours 30 minutes ahead of UTC"), and with
  `WithSchedulerLocation` its shift from the scheduler's zone ("…, and 3
  hours ahead of Los Angeles time") (Z1–Z3). Without that option, and for
  nil, the description gives no shift from the scheduler's zone, as the
  scheduler may run in another process and zone than the caller; a caller in
  a running scheduler passes `c.Location()` (Z9). "never runs", "only when
  triggered" and the intervals name no zone (Z7). A spec without a prefix,
  and `TZ=Local`, carries no time zone (Z6); callers show the location
  beside it. The shifts are those of the year the description is made in, so
  a description can change at the end of a year, and its months between
  years when a zone's rules change (Z8). A description is text made when it
  is asked for and does not follow a later change: describe the spec again
  after the scheduler's zone or the zone data changes. A Cron's zone is set
  when it is made, with `WithLocation` or `time.Local` by default, and does
  not change; a scheduler in another zone is a new Cron. A spec without a
  prefix then runs at other instants while its description stays the same.
- `DescribeSpecNote` spells out the values the hash key picks, which the
  description leaves as "a fixed …": "at minutes h, h+15, h+30, and h+45
  past the hour, where h is a fixed minute from 0 to 14". For a written
  zone it also names the windows in which the zone is off the shift the
  description states (Z4): "Berlin is 5 hours ahead of New York
  from March 14 to 28 and from October 31 to November 7, between the two
  zones' clock changes". It is "" unless a field has a hashed step or a
  fixed day of the month, or the zone has such a window (N1–N8).
- **Coverage:** the second, minute and hour fields, and the day of month, day
  of week, month and year written as values, ranges, steps and lists; the
  `L` and `W` days of month (`DomL`, `DomW`) and the `#` days of week
  (`DowNth`, `DowLast`); `H` in the second, minute, hour, day of month, day
  of week and month fields (`Hash`); the descriptors `@yearly` thru
  `@hourly`, `@triggered`, `@manual` and `@none`, and the intervals
  `@every`, `@every_aligned` and `@every_start` (`Descriptor`).

## Terminology

These words mean one thing across the rules, the grammar and the notes.

| Term | Definition | Rules | Why |
|---|---|---|---|
| fixed | One value the hash key picks: "a fixed minute", "a fixed day of the month". It can differ between keys and stays the same for one key | T4, T9, R7, D7, X4, H1, H2, H3, H4, H5, H6, H7, H8, H10, H12, H13, H14, H15, H16, H17, H18, H19, H20, H21, H22, H23, H24, N1, N2, N3, N4, N5, N7, N8 | It says what a reader can rely on: the value does not change. "hashed" only says how it was picked |
| hash key | The key every `H` in a spec takes its value from | H1, H6, N2, N3, N4 | The key picks the value, so it is the subject of the closing clause: "the hash key fixes the minute" |
| hashed | Written with `H` and not one value: a hashed step (`H/15`), a wrapped hashed range (`H(50-10)/5`). A term of these rules: no description or note uses it | T9, H2, H14, H17, H19, H20, H22, H23, H24, N1, N2, N3, N5, N7, N8 | The rules need a name for the syntax; the reader needs what it does, which is "fixed", a count, or a list |
| h, k, j, m, n, p | The letters a note uses for fixed values, in turn: "at minutes h and h+30 past the hour, where h is a fixed minute from 0 to 29" | N2, N3, N5, N6 | The note can state every value a step selects without knowing the key |
| depending on the hash key | Closes a note that lists each set of values a key can pick | N2, N3, N4 | A short list of outcomes is easier to read than a variable, and a wrapped range has no simple variable form |
| runs | The number of times a hashed step runs in its period: "4 runs in every hour", "1 or 2 runs" | T9, X6, H2, H15, H21, H23, H24, N3 | With `H` the values change by key, so the count is the part that holds for every key |
| named day | Sunday thru Saturday, and nothing else. A fixed day, a day of the month, `L` and `W` are not named days | T6, T9, R2, D7, H18, P2 | A named day takes "12 am": "midnight on Friday" could mean the end of Friday |
| day of the week, weekday | "day of the week" is any of Sunday thru Saturday. "weekday" is Monday thru Friday, and appears only for `W` | G11, D7, X1, X3, X4, X5, H18, N1, N4 | They name different sets of days, so one word never stands in for the other |
| thru | Joins the ends of a written range, both included: "Monday thru Friday" | T5, T9, R8, R9, R11, R12, D4, D6, D7, H24, N2, N4, N7 | One deliberate word for an inclusive range of written values |
| between | The range a fixed value is picked from, when the spec writes it or it is clock times: "a fixed minute between minutes 0 and 29", "a fixed hour between midnight and 5 am" | H3, H6, H10, H18, H21, N4, N5, N7, N8 | The value is one point in the range, where "thru" would read as every value in it |
| from…to | The range of a fixed value when it is plain numbers the spec does not write: "where h is a fixed minute from 0 to 14" | N2, N3, N5 | Counted numbers include the end of "from…to", as in counting from 1 to 10; a clock time after "to" does not, so clock ranges read "between" |
| either | Joins the two parts of a fixed value's wrapped range when a part has one value or a unit: "either the 1st or between the 10th and 31st", "either minute 0 or between minutes 50 and 59" | H3, H18, N5 | The value is one of the two; a fixed value never has more than two parts |
| the top of | Minute 0: "at the top of every hour" | T9, R4, R9, R10, C1, H4, H5, H13, H15, H16, H21, H24, P2, N4, N7 | The everyday phrase, used for minute 0 everywhere. It replaced "on the hour" |
| the 9 am hour | A named hour: an hour given by its clock time. Two each keep the word: "the 9 am hour and the 5 pm hour". Three or more read "the hours of midnight, 6 am, noon, and 6 pm" | T9, R3, R6, R11, C1, H7, H8, H12, H21, H23 | It makes the unit clear |
| past, within, during | How a value sits in a larger unit: minutes "past the hour", seconds "within a minute", minutes "during" a named hour | T9, R6, C1, D1, H7, N2 | Each join says which unit the value belongs to |
| every day | Closes clock times and hour ranges: "at 9 am every day" | G8, T5, T6, J1, T9, R8, R9, R10, R11, R12, D7, H7, H8, H9, H12, H14, H16, H20, H21, H22, H23, H24 | In reader trials, nothing said daily without it |
| span form | Several minutes over an hour range, opening with the first and last run: "from 9 am thru 5:56 pm every day, at minutes 0, 7, 14, … 56 past each hour" | T5, J1, R12, D1, H17 | In reader trials, readers dropped the runs in the last hour of "hours 9 thru 17" |
| short month | A month without a written day. Such a month does not run that day: "the 31st runs only in months that have one" | G7, D3, X5, N3, N4, N5 | A description says what runs (G1), and a plain "the 31st" suggests every month has one |
| when it falls on, or on any | Join the two day fields: "when it falls on" when both must match, "or on any" when either does | D5, D7, X4, H18 | A reader can follow the logic without knowing how the parser combines the fields |
| starting over each | Says that a step restarts at its boundary: "(every 7 minutes, starting over each hour)" | T1, N2 | In reader trials, "every 7 minutes" read as a steady rhythm, which a step does not keep across the boundary |
| starting from, with, at | Where a step starts. "from" takes a fixed value, "with" a named hour, "at" a clock time: "starting from a fixed minute", "starting with the midnight hour", "starting at 12:30 am" | T9, R8, R11, H2, H5, H14, H19, H22, H23, H24 | The word follows what comes after it |
| field by field | The form for a combination the grammar has none for: "minute 0, hour 0, day of month H/10, month *, day of week *" | G10, H17, H20, N1, N2 | A valid spec always gets a description, and this one is exact |
| never runs | A spec no date can satisfy, read from the calendar | G11 | A description of a schedule that never fires would mislead |
| New York time | A zone, named by the last part of its IANA name: `America/New_York` is "New York time". UTC reads "UTC"; a name outside the tz areas reads as written, "US/Eastern time". The note names the zone without "time": "Berlin is …" (Z4) | Z1, Z2, Z3, Z4, Z5 | The reader knows the city, not the IANA path. Outside the areas the last part is not one place: `US/Eastern` and `Canada/Eastern` would both read "Eastern" |
| the scheduler's time | The zone the scheduler runs in, when that zone has no name of its own | Z3, Z4, Z9 | The shift from the clock the job runs on is still given when Go names that zone only "Local" |
| behind, ahead of, the same as | A zone's shift from UTC or from the scheduler's zone: "5 hours behind UTC", "3 hours ahead of Los Angeles time", "the same as UTC" | Z2, Z3, Z4 | A reader adds or subtracts hours; a signed offset needs the sign convention explained |

## Rules

The grammar below lists every form a description can take. These rules say
which form a spec gets. Each has an ID, which the grammar cites.

### General

| ID | Rule |
|---|---|
| G1 | A description says what the scheduler runs: each golden in `describe_test.go` was checked against the runs `Next()` computes, and `TestDescribeSpecNamesRuns` checks the times and dates a description names against those runs (see the Grammar section). It is the wall-clock schedule in the spec's zone, or the scheduler's when none is written. On a day the clock changes, the scheduler runs the times the clock skips and the times it repeats as `docs/DST_HANDLING.md` says; `Next()` gives a repeated time twice, and the scheduler's guard runs it once where that file says so |
| G2 | A parser oddity is described as it runs |
| G3 | The description is built from the spec text as the parser splits it, and its values follow the parser's options |
| G6 | Wording is for people |
| G7 | Clause order: time, day, month, year, then the note, then the alternatives, then the zone, then the short-month clause, then the hash key clause |
| G8 | No comma before a trailing clause such as "every day". A list of three or more takes the serial comma: "at minutes 0, 15, 30, and 45 past the hour" |
| G10 | A combination of fields the grammar has no form for renders field by field; a written zone follows as one more item, after a comma: "…, day of week 1, Berlin time, 1 hour ahead of UTC, 2 hours from March to October" |
| G11 | A spec that never runs reads "never runs": a day that none of the written months and years has (`0 0 30 2 *`, `0 0 29 2 * 2027`, `0 0 31W 4 *`, `0 0 L-30 2 *`), a day that cannot be the counted day of the week (`0 0 1 * MON#2`), and an H day that no key can find in them (`0 0 H(30-31) 2 *`). Every `H` in a spec takes its value from one hash, so the test covers the combinations the parser can produce: `0 0 H(29-31) 1 H(1-3) 2028` never runs, as none of its three pairs of a day and a day of the week occurs in January 2028. Past 8,192 hash values, each `H` is tested on its own; so it is past 1,024 pairs of a hash value and a kind of year, when a year, `L`, `W` or `#` is written and the test reads the calendar year by year, one year of each of the 14 kinds. It reads the calendar, not `Next`, which looks 5 years ahead: `0 0 * 2 MON#5` is described, as it runs in 2044 |

### Time fields

| ID | Rule |
|---|---|
| T1 | Values lead. Seconds and minutes list up to 6 values. Past that, evenly spaced values show the first 3, "…", the last, and a note: "(every 7 minutes, starting over each hour)". Two fields cut short share one parenthesis, joined with "; ". "starting over each …" appears when the gap across the boundary differs from the step. Hours follow R8, R9 and T4 |
| T2 | A list renders the union of its values, sorted and once each, with consecutive values as a range. A list that a step describes exactly renders as that step (`1,3,5,7,9,11,13,15` reads like `1-15/2`). Hours in clock times are the exception (T4): a list names each hour, so `0 1,2,3,4,5,6,7 * * *` reads "at 1 am, 2 am, 3 am, 4 am, 5 am, 6 am, and 7 am every day", while the range `0 1-7 * * *`, past 6 hours, reads "at the top of every hour from 1 am thru 7 am every day" |
| T3 | A field that covers its range is every value. After a leading "every …", such fields are left out. T3 comes first: however the field is written (a range, a list, `1-7`, a wrapped range), it reads as the star before T4 and D7 apply |
| T4 | Clock times when the second is fixed and either one hour has up to 6 minutes, or one minute falls on hours written as a list (all values; a list of every hour is T3) or a range of up to 6 hours |
| T5 | Span form: several minutes over one hour range open with the first and last run of the day: "from 9 am thru 5:56 pm every day, at minutes 0, 7, 14, … 56 past each hour" |
| T6 | Hours read in clock order: a wrapped range is shorthand for two ranges ("at midnight, 2 am, and 10 pm every day"; on a named day "at 12 am, 2 am, and 10 pm on Friday") |
| J1 | "for" joins a value. "in every …" follows a step. Plain "every day" follows clock times, the span and an hour range. A day clause takes the place of "every day" and "in every day" |
| T9 | A range reads "thru". Two adjacent values name both ("5 and 6"). A wrapped range reads in two parts and a wrapped step lists in full, sorted low to high: "at minutes 0 thru 10 and 50 thru 59 past the hour", "on the 1st thru 5th and 25th thru 31st of the month". Days of the week and months are the exception (D4, D6). An hour range's two parts share one "from": "from midnight thru 5:56 am and 8 pm thru 11:56 pm every day". So do a wrapped hour step's, each from its first run to its last: "every 2 hours from midnight thru 10 am and 8 pm thru 10 pm in every day". A part of one run reads "at" its time: "every 2 hours from midnight thru 10 am and at 10 pm in every day"; with minutes in front, "during" its hour: "every minute every 2 hours from the midnight hour thru the 10 am hour and during the 10 pm hour in every day". With one minute, a part of one hour of a wrapped range reads "at" its run: "at 30 minutes past every hour from midnight thru 5 am and at 11:30 pm every day", "at 12:30 am and at 30 minutes past every hour from 6 pm thru 11 pm every day"; with one second leading, "at 5 seconds past the top of every hour from midnight thru 5 am and at 11:00:05 pm every day". Several seconds or every second read that part "during" its hour, or as the hour past the top: "at seconds 0 and 30 within minute 5 in every hour from midnight thru 5 am and during the 11 pm hour every day", "at seconds 0 and 30 past the top of the midnight hour and every hour from 6 pm thru 11 pm every day". A fixed minute reads the same: "at a fixed minute past every hour from midnight thru 5 am and the 11 pm hour every day", "4 runs in every hour during the midnight hour and from 6 pm thru 11 pm, 15 minutes apart, starting from a fixed minute". A named day changes nothing: "from 12 am thru 5:30 am and 8 pm thru 11:30 pm, at minutes 0 and 30 past each hour on Monday". A hashed step reads from its start instead (H3, N2, N4) |
| T11 | A list with a star item or an item that covers the range (`0-6,H`) reads as the star |
| T12 | A time on the hour drops the minutes ("2 am"); "12:30 am", "12:30 pm"; never "12 pm" |

### Clock, hours and minutes

| ID | Rule |
|---|---|
| R1 | Times are on the 12-hour clock |
| R2 | 12:00 am is "midnight", or "12 am" on a named day; 12:00 pm is "noon" |
| R3 | A named hour is "the 9 am hour", "the midnight hour". Two each keep the word, so they do not read as a span: "the 9 am hour and the 5 pm hour". Three or more read "the hours of": "the hours of midnight, 6 am, noon, and 6 pm". So do the ends of a fixed hour's range (H3): "a fixed hour between the hours of 9 am and 5 pm" |
| R4 | Minute 0 alone is "the top of …": "at the top of every hour" |
| R5 | A single value keeps its unit after the number ("at 5 minutes past the hour"); a list puts the unit first ("at minutes 0 and 30 …") |
| R6 | Seconds fall "within" a minute. Minutes of the generic hour are "past the hour"; in a named hour they fall "during" it |
| R7 | A fixed second under a fixed minute and hour reads as a clock time ("at 2:30:15 am") |
| R8 | An hour step past 6 values reads as the step. It states the start, with the minute folded in ("every 2 hours starting at 12:30 am in every day"), and the end when the range isn't the whole day or the step doesn't divide 24 ("every 2 hours from 9:15 am thru 11:15 pm in every day"). A wrapped step reads in two parts (T9) |
| R9 | One minute on an hour range past 6 values states the range's start and end: "at the top of every hour from 9 am thru 5 pm every day", "at 30 minutes past every hour from 9 am thru 5 pm every day". A wrapped range reads in two parts (T9) |
| R10 | An hour step of up to 6 values (`*/6`) names its hours, followed by "in every day": "at the top of the hours of midnight, 6 am, noon, and 6 pm in every day", "at minutes 0 and 30 during the hours of … in every day" |
| R11 | Several minutes, or every minute, on an hour step past 6 values: the minutes, then the step: "at minutes 0, 15, 30, and 45 every 2 hours starting with the midnight hour in every day", "every minute every 3 hours from the 1 am hour thru the 10 pm hour in every day". A wrapped step reads in two parts (T9) |
| R12 | Every minute or every second on an hour range past 6 values states the first and last run: "every minute from 9 am thru 5:59 pm every day". Several minutes on a wrapped range past 6 values take the span form. A wrapped range reads in two parts (T9) |
| C1 | Seconds other than 0 lead: "every second", "at 5 seconds", "at seconds 0 and 30". The minutes join with "within" ("within a minute", "within every minute", "within minute 30", "within minutes 0 and 30"), minute 0 with "past the top of", and after "every second" with "for" ("for minute 30"). The hours then join as for minutes: "in every hour", "during the 9 am hour", R9–R12 |

### Date fields

| ID | Rule |
|---|---|
| D1 | Date clauses follow the time: day, month, year. With the span form, the day follows "past each hour" |
| D2 | Days of the month are ordinals, with one "the" before them: "the 1st, 5th, 7th, and 10th of the month". They list up to 12 values. Three or more evenly spaced days that are not consecutive and all exist in every month say "of every month", written as a step or a list (T2), when no month is named; otherwise "of the month": "on the 1st, 11th, and 21st of the month in March". The same days read the same |
| D3 | Short months: "; the 31st runs only in months that have one", "; the 29th and 31st run only in months that have them" |
| D4 | Days of the week are names, from the values the parser selects. Sunday appears once. A step walks the seven days as the parser does (`DowStepToSaturday` included). A wrapped range reads unsplit, in week order: "on Friday thru Monday"; two days name both, "on Saturday and Sunday"; a wrapped step lists in week order: "on Friday and Sunday" |
| D5 | Both day fields: "when it falls on" (AND, the default), "or on any" (`DowOrDom`). With `StepWildcard`, a field starting with `*` or `?` keeps AND logic under `DowOrDom`, and its values still restrict the days. `0 9 */2 * MON` runs on Mondays that fall on odd days |
| D6 | Months are names. A wrapped range reads unsplit, in year order: "in November thru February"; two months name both, "in December and January"; a wrapped step lists in year order: "in November and January". Years name the unit ("in year 2027", "in years 2026 thru 2028") and list up to 6 values |
| D7 | A named day is Sunday thru Saturday: a day of the week that runs, alone, in a list or range, with "any", or as "the third Friday" or "the last Friday". A day of the week field that covers the week is every day, not a named day (T3). A fixed day is not a named day, nor a counted day of the week, a day of the month, `L`, `W`, `L-n` or a month: "at midnight on the 1st of the month", "at 12 am on the 13th of the month when it falls on Friday" |

### L, W and #

| ID | Rule |
|---|---|
| X1 | "the last day of the month", "the last weekday of the month", "the weekday nearest the 15th", "the third Friday", "the last Friday". A counted day of the week that the list also names plainly drops out, as that day runs every week: `SAT,SAT#4` reads "on Saturday" |
| X2 | `L-n`: "N days before the last day of the month", with no "on" |
| X3 | A mixed list follows D2: the ordinals and the last day share one "the" ("the 1st, 15th, and last day of the month"). An item of another kind keeps its own words ("the weekday nearest the 15th and the last day of the month"). Items read in the order of the days they name, with the days before the last day at the end, closest first. A list starting with one takes no "on" |
| X4 | Both day fields join as D5; an ORed item takes "any" ("any Monday and any last Friday"), beside a fixed day too ("any Monday and a fixed day of the week"). "a fixed" itself takes none |
| X5 | A nearest weekday above the 28th gets the short-month clause (D3): "; the 31st runs only in months that have one" |
| X6 | `L-n` with n ≥ 28 runs only in months of more than n days. As the whole day clause, not ORed: "; it runs only in months of 31 days". In a list or ORed, the item is named: "; 30 days before the last day runs only in months of 31 days" |

### H (hash)

| ID | Rule |
|---|---|
| H1 | A value the hash key picks is "fixed", and the hash clause closes the description after a semicolon: "at a fixed minute past the hour; the hash key fixes the minute" |
| H2 | A hashed step states its count: "4 runs in every hour, 15 minutes apart, starting from a fixed minute"; "1 or 2 runs" when the fixed start decides the count |
| H3 | A range: "a fixed minute between minutes 0 and 29"; a wrapped range in two parts, sorted (T9), each part with its unit and "either" for the two: "at a fixed minute past the hour, either between minutes 0 and 10 or between minutes 50 and 59", "either minute 0 or between minutes 50 and 59", "either between minutes 0 and 5 or minute 59". What follows the value in the clause comes before "either", so it covers both; beside another fixed value the two stay with their own, closed by a comma: "at a fixed minute, either minute 0 or between minutes 50 and 59, past the hour on a fixed day of the month". A wrapped step from its start, where its walk starts: "between minutes 50 and 10"; hours by name: "a fixed hour between the hours of 9 am and 5 pm" |
| H4 | `0,H` follows R4: "at the top of the hour and a fixed minute past it" |
| H5 | `0,H/15`: the plain value first: "at the top of the hour and every 15 minutes starting from a fixed minute" |
| H6 | `H,H(0-29)`: "at a fixed minute and a fixed minute between minutes 0 and 29; the hash key fixes both minutes". Two fixed values of one unit merge in that clause wherever they stand: "the minute and both days", "both minutes and the day" |
| H7 | A fixed minute in named hours takes "during" (R6): "at a fixed minute during the 9 am hour every day" |
| H8 | A fixed second under one minute and named hours is set clock times: "at a fixed second at 9 am every day"; with every minute, C1: "at a fixed second within every minute during the 9 am hour" |
| H9 | "every day" follows set times |
| H10 | `H/1` is every value of its range; a step at or past the range size is one fixed value; `H(5-5)` is 5; `*,H` is every value; `H(0-59)` drops "between", as does a wrapped range of every value (`H(1-0)`) |
| H12 | A fixed second and a fixed minute in named hours: "at a fixed second and a fixed minute during the 9 am hour every day" |
| H13 | `0 9,H`: "at 9 am and the top of a fixed hour" (with the count, H15) |
| H14 | Every minute in a hashed hour step: "every minute during 4 hours in every day, 6 hours apart, starting from a fixed hour" |
| H15 | A plain value beside a fixed one in a field states the count, as the two can coincide: "1 or 2 runs in every hour, at the top of the hour and a fixed minute past it" |
| H16 | Minutes under a fixed hour join with "at": "at minutes 0 and 30 at a fixed hour every day", "at minute 30 at a fixed hour every day"; minute 0 keeps R4: "at the top of a fixed hour every day" |
| H17 | Other combinations of H in the time fields render field by field (G10): H with a plain second other than 0, several hashed steps in a field, a hashed step beside a fixed value or with a fixed hour, a wrapped fixed hour range, a wrapped range whose parts are each one value (`H(59-0)`), a ranged hour step, a ranged step under a written minute or restricted hours, a fixed value beside a plain one other than H15's, two fixed values outside the H21 forms, a hashed second step beside several minutes or under an hour step past 6 values, a fixed second in the span form (T5), and a fixed second beside a fixed minute or hour other than H12's and H24's |
| H18 | A fixed day or month: "on a fixed day of the month", "on a fixed day of the week", "in a fixed month"; a range by its values: "between the 1st and 15th", "between Monday and Friday", "between January and June". A wrapped day of the month splits low to high: "between the 1st and 5th or the 25th and 31st", and a part of one value takes "either", placed as in H3: "a fixed day of the month, either the 1st or between the 10th and 31st", "either between the 1st and 5th or on the 31st"; a wrapped week or year reads in its order: "between Friday and Monday", "between November and February"; one plain value first: "on the 1st and a fixed day of the month". Beside a restricted other day field a fixed day joins as D5: "at 12 am on a fixed day of the month when it falls on Monday", "on the 1st of the month or on a fixed day of the week" |
| H19 | A hashed date step counts its days or months, as H14: "on 3 or 4 days in every week, 2 days apart, starting from a fixed day", "in 4 months in every year, 3 months apart, starting from a fixed month". In the day of the month the count covers the lengths of the written months and years, a hashed month counting every month it can pick, or every month length when none is written: "on 2 to 4 days in every month, 10 days apart, starting from a fixed day". One hash picks a hashed day and month, so the count covers the pairs they can make; past 8,192 hash values, each is counted on its own. Only the days that run are counted. Where a month can be too short for every day of the step, the count starts at 1 and the days are "in months": "on 1 or 2 days in months, 30 days apart, starting from a fixed day" (`H/30`); a step that leaves one day reads as a fixed day (H18): "on a fixed day of the month in February" (`H/30` in February). Beside a month clause the days are "of the month": "on 2 or 3 days of the month, 10 days apart, starting from a fixed day in February". The step's range names its unit and reads low to high (T9), without "the": "between days 1st and 15th", "between days 1st and 5th or 25th and 31st" |
| H20 | Other combinations in the date fields render field by field (G10): a hashed day step beside a restricted other day field, `H` beside `L`, `W` or `#`, a fixed day ORed with a day field that is every day, a wrapped day of the month of one value per part (`H(31-1)`, `H(31-1)/2`), several hashed items, a hashed step beside a value, or more than one value beside `H` |
| H21 | Two fixed values in one field, and nothing else, read as H6, each in its own words, the whole range first, then low to high. The count (H2) is "1 or 2 runs" when they can fall on one value, "2 runs" when they cannot: "2 runs in every hour, at a fixed minute between minutes 0 and 9 and a fixed minute between minutes 20 and 29". Minutes take the hours as H2 does: "1 or 2 runs in every hour during the 9 am hour, at a fixed minute and a fixed minute between minutes 0 and 29". Hours take minute 0: "1 or 2 runs in every day, at the top of a fixed hour and a fixed hour between the hours of midnight and 5 am". Seconds take every minute of every hour |
| H22 | Minutes other than one plain value on a hashed hour step read as H14: "at minutes 0 and 30 during 4 hours in every day, 6 hours apart, starting from a fixed hour", "at a fixed minute during 4 hours in every day, 6 hours apart, starting from a fixed hour" |
| H23 | A hashed minute step under an hour step past 6 values: the step as H2, then the hours as R11: "4 runs in every hour, 15 minutes apart, starting from a fixed minute, every 2 hours starting with the midnight hour in every day" |
| H24 | A fixed second takes C1's joins in place of a value: "at a fixed second past the top of every hour", "at a fixed second within minute 30 in every hour", "at a fixed second within a fixed minute in every hour"; at minute 0 of a fixed hour, "at a fixed second at the top of a fixed hour every day". A hashed second step under one minute keeps H2's count: "4 runs within minute 5 in every hour, 15 seconds apart, starting from a fixed second", "4 runs past the top of every hour, 15 seconds apart, starting from a fixed second"; under an hour range it names the last run (R12): "4 runs in every minute from 9 am thru 5:59 pm, 15 seconds apart, starting from a fixed second" |

### Descriptors

| ID | Rule |
|---|---|
| P2 | A descriptor reads as its cron equivalent: `@weekly` as `0 0 * * 0`, "at 12 am on Sunday"; `@hourly` as `0 * * * *`, "at the top of every hour". `@triggered`, `@manual` and `@none` read "only when triggered" |
| P3 | An interval reads as it runs, after the parser's minimum and the cut to whole seconds, from its anchor: "every 1h30m from when scheduling started" (`@every`, `@every_start`), "every 15m from Unix epoch" (`@every_aligned`, and `@every` under `AlignEvery`). A written duration that changed is named in a note: "(written as 500ms, rounded up to the 1s minimum)" (`EveryRoundUp`), "(written as 1.5s, cut to whole seconds)", "(written as 1.7s, rounded up to whole seconds)" (a fractional minimum). `90m` reads "1h30m" |

### Time zones

The examples are for 2027.

| ID | Rule |
|---|---|
| Z1 | A zone written with `TZ=` or `CRON_TZ=` under one of the tz areas (`Africa`, `America`, `Antarctica`, `Arctic`, `Asia`, `Atlantic`, `Australia`, `Europe`, `Indian`, `Pacific`) is named by the last part of its name as written, with spaces for `_`, and "time": `America/New_York` reads "New York time", `America/Argentina/Buenos_Aires` "Buenos Aires time". `UTC` reads "UTC" alone. Any other name reads as written: "Etc/UTC time", "EST5EDT time", "US/Eastern time" |
| Z2 | The zone's shift from UTC follows its name: "at 9 am every day Kolkata time, 5 hours 30 minutes ahead of UTC". It is the shift on January 1 in that zone. A zone that leaves it once in the year and returns names the other value and the months, in the zone, of the two changes: "at 2:30 am every day New York time, 5 hours behind UTC, 4 hours from March to November"; "Lord Howe time, 11 hours ahead of UTC, 10 hours 30 minutes from April to October". The second value names its side only when the side differs: "London time, the same as UTC, 1 hour ahead from March to October". A zone that changes in another way gives the January shift alone, and the note names the rest against UTC (Z4): "Istanbul is 3 hours ahead of UTC from March 27 to December 31" in 2016. A spec written `UTC` gives no shift from UTC; `Etc/UTC` reads "Etc/UTC time, the same as UTC" |
| Z3 | The shift from the scheduler's zone (`WithSchedulerLocation`) follows, after ", and", or after ", " for a spec written `UTC`: "at 2:30 am every day New York time, 5 hours behind UTC, 4 hours from March to November, and 3 hours ahead of Los Angeles time". It is left out when the scheduler runs on UTC, under any name, or has the spec zone's shifts all year (`America/Detroit` on a New York scheduler). When one of the two zones changes with the season and the other has no clock change in the year, it takes the months form: "at midnight every day UTC, 8 hours ahead of Los Angeles time, 7 hours from March to November"; "UTC, the same as London time, 1 hour behind from March to October". When both change with the season, it is the shift in force for most of the year, or the January shift on a tie: "Berlin time, 1 hour ahead of UTC, 2 hours from March to October, and 6 hours ahead of New York time". In any other case it is the January shift. The note names the windows off it (Z4) |
| Z4 | The note names the windows in which a zone is off the shift the description states, by the dates, in the spec's zone, of each window's first and last instant: "Berlin is 5 hours ahead of New York from March 14 to 28 and from October 31 to November 7, between the two zones' clock changes". A window within one date reads "on" it: "Fakaofo is 13 hours ahead of UTC on December 31" in 2011. Zones are named without "time"; a scheduler's zone with no name of its own reads "the scheduler's time". Each shift gets one sentence that lists its windows (G8), and sentences join with "; ". The closing ", between the two zones' clock changes" is given only when every window starts at a clock change of one zone and ends at one of the other; a window from January 1 or to December 31, or between two changes of one zone, is not: "Sydney is 16 hours ahead of New York from January 1 to March 14 and from November 7 to December 31; Sydney is 15 hours ahead of New York from March 14 to April 4 and from October 3 to November 7". A window under a day is left out, although a run inside it is off the stated shift: New York and Los Angeles change on one date, 3 hours apart, and get no note. The sentence follows a note for hashed values after "; " |
| Z5 | A written zone is always named, also when it moves no run: `TZ="America/New_York" */15 * * * *` reads "at minutes 0, 15, 30, and 45 past the hour New York time, 5 hours behind UTC, 4 hours from March to November" |
| Z6 | A spec with no prefix reads as it did, and so does `TZ=Local`: both run in the scheduler's zone |
| Z7 | The zone follows the schedule and the alternatives of a fixed value, and precedes the short-month and hash key clauses (G7): "at midnight on the 1st, 11th, 21st, and 31st of the month Berlin time, 1 hour ahead of UTC, 2 hours from March to October; the 31st runs only in months that have one". A descriptor takes it as its cron equivalent does, and so does a description given field by field. "never runs", "only when triggered" and an interval take no zone |
| Z8 | The shifts, months and dates are those of the current year in the spec's zone, also for a spec that writes years. For a zone with a steady rule the shift from UTC and its months are the same every year. The shift from the scheduler's zone can differ between years when both zones change with the season, as the shift in force for most of the year (Z3) can be another: `CRON_TZ=Europe/Berlin 0 0 * * *` on a Santiago scheduler reads "4 hours ahead of Santiago time" in 2026 and "6 hours ahead of Santiago time" in 2027. The dates in the note change with the year |
| Z9 | The scheduler's zone has no default: without `WithSchedulerLocation`, and for nil, the description gives the shift from UTC only, as the caller may describe a scheduler that runs in another process and zone: "at 2:30 am every day New York time, 5 hours behind UTC, 4 hours from March to November". A caller passes `time.Local` to name the host's zone, and Go names `time.Local` from the `TZ` environment variable. With `TZ` unset it has no name of its own and reads "the scheduler's time", as any zone with no name does: "at midnight every day UTC, 8 hours ahead of the scheduler's time". `TZ=America/Los_Angeles` reads "Los Angeles time", and a path reads as written (Z1). With `TZ=""`, `TZ=UTC`, a zone Go cannot load, or no `/etc/localtime`, as in a minimal container, Go sets `time.Local` to UTC, and the shift is left out (Z3) |

### Notes (`DescribeSpecNote`)

| ID | Rule |
|---|---|
| N1 | The note is "" unless a field has a hashed step or a fixed day of the month (`H`, `H(1-15)`, `1,H`), or a written zone has a window off the shift its description states (Z4), which follows the hashed values after "; "; a fixed second, minute, hour, day of the week or month needs none. A description rendered field by field still gets its note. A field whose hashed items have no note form leaves out all the hashed values: the note is then the zone window alone, or "" with none |
| N2 | A hashed step in the second or minute field reads as its values with a variable, unit first (R5), in the hours of the description (R6, R9, R11, R12, C1), or of the written fields when the description is field by field: "at minutes h, h+15, h+30, and h+45 past the hour, where h is a fixed minute from 0 to 14"; "at seconds h, h+15, h+30, and h+45 within minutes 0 thru 10 and 50 thru 59 in every hour, …". Minutes cut short carry their note (T1): "within minutes 0, 7, 14, … 56 in every hour (every 7 minutes, starting over each hour), where h is …". A wrapped hashed range lists its outcomes as N4 does: "at minutes 50, 55, 0, 5, and 10; 51, 56, 1, and 6; 52, 57, 2, and 7; 53, 58, 3, and 8; or 54, 59, 4, and 9 past the hour, depending on the hash key" |
| N3 | The values run to the last one any h has; past the T1 limit, the first 3, "…", the last ("h, h+5, h+10, … h+55"). When only some h have the last value, a clause says which: "at minutes h and h+40 past the hour, where h is a fixed minute from 0 to 39; h+40 runs only when h is below 20". A hashed day step past the shortest month it runs in keeps its values, and a clause in the form of D3 names the ones some month lacks: "on days h, h+10, h+20, and h+30 of the month in April, …; h+30 runs only in months that have one"; "…, depending on the hash key; the 31st runs only in months that have one". With no month written the clause follows the one for the last value: "…; h+30 runs only when h is below 2; h+20 and h+30 run only in months that have them". Beside a hashed month it names the values that a month its hash picks with them lacks, and one day takes N5's "; a month without day h is skipped". A hashed day step beside a hashed month stops at the last day the months its hash picks with it have, as one hash picks both; past 8,192 hash values it keeps its values: "on days h, h+10, and h+20 of the month, where h is a fixed day from 1 to 10" for `0 0 H/10 H(2-3) * 2028`. An outcome no pair leaves a day in drops out, and a lone outcome names no hash: "on the 30th of the month" |
| N4 | The day of the week always lists its outcomes; the day of the month and the month list up to 3, and a wrapped range, otherwise the variable form. Outcomes are ordered by h: "on Sunday, Tuesday, Thursday, and Saturday; or Monday, Wednesday, and Friday, depending on the hash key". Each outcome reads in the order it runs ("on Friday and Sunday; or Saturday and Monday"). A wrapped day of the month ends "; a short month skips the days it lacks and changes the last step", as the last step across a short month's end can be cut; the clause is left out when every written month has 31 days (`0 0 H(25-5)/3 1 *`). A whole range written from another start (`H(1-7)/2`, `H(5-4)/7`) walks from that start, as the parser does: when the step does not divide the range, a day of the week or month lists, an hour reads "at the top of a fixed hour between 5 am and 11 am and every 7 hours after it thru 4 am", and a second or minute has no note; when it divides, the plain form stays |
| N5 | A fixed day of the month: "on day h of every month, where h is a fixed day from 1 to 31; a month without day h is skipped"; a range the spec writes keeps "between" (H3, H18): "where h is a fixed day between 1 and 15", "where h is a fixed day, either day 1 or between days 10 and 31"; beside a plain value "on the 1st and day h of every month, …; a month without day h runs on the 1st only"; a plain day some written month lacks, "…; a month without day h runs only on the 30th, if it has one"; the 31st, "…; a month without day h is skipped", as a month with the 31st has every h. The clause only when h can pass the 28th, or the shortest written month, and not when the day fields are ORed (D5), as such a month still runs on its days of the week: "on day h of every month, where h is a fixed day from 1 to 31" for `0 0 H * MON` under `DowOrDom`. A written month is named as in the description (D2): "on day h of the month in January, …", "on days h, h+5, and h+10 of the month in March, …". A hashed month is not named: "on day h of the month, …" |
| N6 | Each clause carries its own explanation; clauses in field order, joined with ", "; the variables h, k, j, m, n, p in turn. Midnight reads as in the description (R2, D7) |
| N7 | A hashed hour step names the fixed hour's range and the step: "at the top of a fixed hour between midnight and 5 am and every 6 hours after it"; "thru" the range's last hour when the range is not the whole day; over a wrapped range, in clock order from its start: "at the top of a fixed hour between 10 pm and 11 pm and every 2 hours after it thru 4 am" |
| N8 | A hashed hour step's note opens with the minutes as its description names them (R4, R5, H14, H22), then N7's hours: "at minutes 0 and 30 during a fixed hour between midnight and 5 am and every 6 hours after it", "at 30 minutes past a fixed hour …", "every minute during a fixed hour …", "at a fixed minute during a fixed hour …" |

## Grammar (EBNF)

The productions below are what `DescribeSpec` produces, in
[Lark](https://lark-parser.readthedocs.io/) notation. `describeGrammar` in
`describe_test.go` is the same grammar as a regular expression:
`TestDescribeSpecGrammar` checks every golden description against it, and
`FuzzDescribeSpec` checks the descriptions of generated specs. The literal
form (G10) is outside the grammar.

What a context-free grammar can't check is kept by the goldens: the value
limits (T1, T4, R8–R12), the hour order (T6) and the values themselves (G1).
`TestDescribeSpecNamesRuns` also checks the values, for the goldens and, in a
run without `-short`, for random specs, from the first year the spec allows,
or from 2026 when it allows any. Every clock time, minute and second a
description names must be a run on the first day that has one; every day of
the month, day of the week and month must have a run in the five years from
there, or in the year of the first run after them, in the spec's zone; and
every year must be one the year field allows.
Each day field is checked alone, a day that D3 says runs only in
months that have it needs no run, and "never runs" must have no run in any
year the spec allows. A spec with `H` is read for every key: a value its
description names must be one that some key runs at, a day of the month an `H`
item can pick needs no run in a month that lacks it, and "never runs" must have
no run for any key, the picks moving together (G11). For a spec with a written
zone, the zone's name must be the one the description gives, and each shift it
gives, from UTC and from the scheduler's zone, is read against an hourly run in
that zone through the year the description is made in, a change between two
runs placed by the minute. A shift with a second
value and months must be the offset at the start of the year, the value it
changes to, and the months of the two changes. Any other shift is the stated
value, and the windows the note names must be the stretches of a day or more in
which the offset is another, with their dates of first and last run. Each golden is described in 2027, or in the year it names for a zone whose
rules changed then. The goldens given field by
field (G10) name no values to check, and the four `@every` goldens under 1s
are not checked: the parser rejects them. Years with the same calendar,
leap or not and starting on the same day of the week, have the same runs, so
the check takes one year of each of the 14 calendars. The check does not model
daylight saving, so a correct time or date can read as not run: a run in an
hour that daylight saving skips moves forward by the gap's length, several such
runs becoming one, or with `DSTSkip` does not happen. With `DSTSkip`, two years
of one calendar can also differ where the zone's transition dates differ (its
rules changed, or tzdata lists each year's dates), so a wrong "never runs" can
pass: the check looks for a run only from the first year of each calendar
through 30 years after it. The check is one-sided: it does not find a run a
description leaves out.

```ebnf
// "x" literal, [x] optional, (x)* repeat, a | b choice.
// Spaces between words are implied.

start: schedule
     | "never" "runs"                                                     // G11
     | "only" "when" "triggered"                                          // P2
     | interval                                                           // P3

schedule: time [day] [month] [year] [note] [alts | domalts] [zone] short* [hashkey]        // G7, H1, Z7

time: clocktime | span | hourstep | parts | hashed | counted

// T4, R1, R2, R7, J1: set clock times
clocktime: "at" list{clock} [everyday]

// T5, R12: span form, the first and last run lead
span: "from" list{crange} [everyday] "," inner "past" "each" "hour"

// R8: one minute on an hour step past 6 values, the minute folded in
hourstep: "every" INT "hours" ("starting" "at" clock | hourrange | oneparts) [inevery]
oneparts: "from" crange "and" "at" clock | "at" clock "and" "from" crange   // R8, T9: a part of one run

// C1: seconds, minutes, then hours, finest first
parts: inner [hourjoin]
     | top tophours                                                       // R4, R9, R10
     | "at" clock "and" top "every" "hour" "from" crange [everyday]      // R9, T9: a first part of one hour
     | "at" clock "and" inner "in" "every" "hour" "from" crange [everyday]   // C1, T9: a first part of one hour
     | "every" ("minute" | "second") hourrange [everyday]                 // R12
     | secs "within" "every" "minute" hourrange [everyday]                // C1, R12

// C1, R5, T3: what leads, with the minutes joined to the seconds
inner: secs [minjoin]
     | "at" "minutes" vlist                                               // R5
     | "every" "minute"                                                   // T3
     | "every" "second" [forjoin]                                         // T3, J1
secs: "at" INT ("second" | "seconds") | "at" "seconds" vlist | "at" fixed  // C1, R5, H1
minjoin: "within" ("a" "minute" | "every" "minute" | "minute" INT | "minutes" vlist | fixed)   // C1, R6, H24
forjoin: "for" ("minute" INT | "minutes" vlist)                           // C1, J1

// R4, R5, R9, R10: one minute, any minute, on the hour forms
top: "at" "the" "top" "of"                                                // R4
   | "at" INT ("minute" | "minutes") "past"                               // R5
   | secs "past" "the" "top" "of"                                         // C1, R4
tophours: "the" "hour"                                                    // R6
        | "every" "hour" [hourrange] [everyday]                           // R9, J1
        | "every" "hour" "from" crange "and" "at" clock [everyday]         // R9, T9: a last part of one hour
        | "every" "hour" "from" crange "and" "the" clock "hour" [everyday] // T9: a last part, several seconds
        | "the" clock "hour" "and" "every" "hour" "from" crange [everyday] // T9: a first part, several seconds
        | hours [inevery]                                                 // R3, R10, J1
        | hstep                                                           // R11

// R6, R9, R10, R11: the hours joined to what comes before
hourjoin: "past" "the" "hour"                                             // R6
        | "in" "every" "hour" [hourrange [everyday]]                      // J1, R9
        | "during" hours [inevery]                                        // R6, R10
        | hstep                                                           // R11
        | "in" "every" "hour" "from" crange "and" ("at" clock | "during" "the" clock "hour") [everyday]   // C1, T9: a last part of one hour
        | "during" "the" clock "hour" "and" "in" "every" "hour" "from" crange [everyday]   // C1, T9: a first part of one hour
hstep: "every" INT "hours" ("starting" "with" hours | "from" list{hcrange} | hone) [inevery]   // R11
hone: "from" hcrange "and" "during" "the" clock "hour" | "during" "the" clock "hour" "and" "from" hcrange   // R11, T9: a part of one run
hcrange: "the" clock "hour" "thru" "the" clock "hour"                    // R11, T9: a wrapped step is two, in clock order

// H1–H16: values the hash key fixes
hashed: "at" fixed "past" "every" "hour" hourrange [everyday]             // R9
      | "at" fixed "past" "every" "hour" "from" crange "and" "the" clock "hour" [everyday]   // T9: a last part of one hour
      | "at" fixed "past" "the" clock "hour" "and" "every" "hour" "from" crange [everyday]   // T9: a first part of one hour
      | "at" fixed "during" hours [everyday | inevery]                    // H7, R10
      | "at" fixed hstep                                                  // R11
      | "at" (fixed | "minute" INT | "minutes" vlist) "at" fixed [everyday]   // H16
      | "at" "the" "top" "of" fixed [everyday]                            // R4, H16
      | "every" "minute" "during" fixed                                   // R6
      | "at" fixed "at" list{clock} [everyday]                            // H8
      | "at" fixed "and" fixed "during" hours [everyday]                  // H12
      | "at" fixed "at" "the" "top" "of" fixed [everyday]                 // H24, H16
counted: [toplead ","] count "in" "every" unit [cplace] apart             // H2
       | ("every" "minute" | "at" "minutes" vlist | "at" fixed) "during" cnt "hours" "in" "every" "day" apart   // H14, H22
       | cnt "runs" "in" "every" unit [hplace] "," "at" overlap   // H6, H15, H21
       | count "in" "every" unit apart "," hstep                        // H23
       | count ("within" ("minute" INT | "minutes" vlist) [hourjoin] | "past" "the" "top" "of" tophours) apart   // H24
toplead: "at" "the" "top" "of" "the" "hour" | "at" INT ("minute" | "minutes") "past" "the" "hour"
cnt: INT | INT "or" INT
count: cnt ("run" | "runs")
cplace: between | hplace
hplace: hourrange | "during" hours | "from" crange "and" "during" "the" clock "hour" | "during" "the" clock "hour" "and" "from" crange
apart: "," INT units "apart" "," "starting" "from" fixed
overlap: "the" "top" "of" "the" "hour" "and" fixed "past" "it"             // H4
       | fixed "and" fixed                                                // H6
       | "the" "top" "of" "the" "hour" "and" "every" INT units "starting" "from" fixed   // H5
       | clock "and" "the" "top" "of" fixed                               // H13
       | "the" "top" "of" fixed "and" fixed                               // H21
fixed: "a" "fixed" unit [between | "between" hourspan | alts [","]]      // H1, H3
between: "between" units INT "and" INT                                     // H3, T9
alts: "," "either" (unit INT "or" "between" units INT "and" INT | "between" units INT "and" INT "or" unit INT | "between" units INT "and" INT "or" "between" units INT "and" INT)   // H3
hashkey: ";" "the" "hash" "key" "fixes" list{keyunit}                      // H1, H6
keyunit: "the" unit | "both" units

hours: "the" clock "hour" ["and" "the" clock "hour"]                      // R3: one hour, or two
     | "the" "hours" "of" clock hourtail                                  // R3: three or more, the unit first
hourtail: ("," clock)+ "," "and" clock
hourspan: "the" "hours" "of" clock "and" clock                            // H3: the ends of a fixed hour's range
hourrange: "from" list{crange}                                            // R8, R9, R12, T9
crange: clock "thru" clock                                                // T9: a wrapped range is two, in clock order
everyday: "every" "day"                                                   // J1
inevery: "in" "every" "day"                                               // J1
clock: CLOCK12 | "midnight" | "noon"                                      // R1, R2, T12

// D1–D7: the date clauses
day: "on" (dom | hdomfix) [andor] | before [andor] | "on" dow | "on" hday   // D5, D7, X2, H18
andor: "when" "it" "falls" "on" (dow | hdowfix)                           // D5 AND, H18
     | "or" "on" (list{anyitem} | hdowany)                                // D5 OR, X4, H18
anyitem: "any" (DAYNAME ["thru" DAYNAME] | NTH DAYNAME)
dom: "the" olist "of" ("the" | "every") "month"                           // D2
   | "the" "weekday" "nearest" "the" ORD                                  // X1
   | domlist "of" "the" "month"                                           // X1, X3
domlist: domel | domel "and" anyel | domel ("," anyel)+ "," "and" anyel   // G8
domel: "the" olist | "the" "last" "weekday" | "the" "weekday" "nearest" "the" ORD
anyel: domel | beforeitem
olist: list{oitem} | ORD "," ORD "," ORD "," "…" ORD
oitem: ORD ["thru" ORD] | "last" "day"                                    // X1, X3
before: list{beforeitem} "of" "the" "month"                               // X2
beforeitem: INT ("day" | "days") "before" "the" "last" "day"
dow: list{dowitem}                                                        // D4
dowitem: DAYNAME ["thru" DAYNAME] | "the" NTH DAYNAME                     // X1
month: "in" list{mitem} | "in" hmonth                                     // D6, H18
mitem: MONTHNAME ["thru" MONTHNAME]

// H18, H19: a day or month the hash key fixes
hday: hdomfix | hdowfix                                                   // H18
    | hcnt ("day" | "days") domin [hdomstep] dapart                        // H19
    | hcnt ("day" | "days") "in" "every" "week" [hdowrange] dapart         // H19
hmonth: "a" "fixed" "month" [hmonthrange]
      | MONTHNAME "and" "a" "fixed" "month"
      | hcnt ("month" | "months") "in" "every" "year" [hmonthrange] "," INT "months" "apart" "," "starting" "from" "a" "fixed" "month"
hdomfix: "a" "fixed" "day" "of" "the" "month" [hdomrange | domalts [","]] | "the" ORD "and" "a" "fixed" "day" "of" "the" "month"   // H18, D5
hdowfix: "a" "fixed" "day" "of" "the" "week" [hdowrange] | DAYNAME "and" "a" "fixed" "day" "of" "the" "week"        // H18, D5
hdowany: "a" "fixed" "day" "of" "the" "week" [hdowrange] | "any" DAYNAME "and" "a" "fixed" "day" "of" "the" "week"   // H18, X4
hdomrange: "between" "the" ORD "and" ORD ["or" "the" ORD "and" ORD]       // H18, D2, T9
domalts: "," "either" ("the" ORD "or" "between" "the" ORD "and" ORD | "between" "the" ORD "and" ORD "or" "on" "the" ORD)   // H18
domin: "in" "every" "month" | "in" "months" | "of" "the" "month"          // H19: every month runs, some do not, months are named
hdomstep: "between" "days" dpart ["or" dpart]                             // H19, T9: low to high
dpart: ORD ["and" ORD]
hdowrange: "between" DAYNAME "and" DAYNAME
hmonthrange: "between" MONTHNAME "and" MONTHNAME
hcnt: INT | INT "or" INT | INT "to" INT                                   // H19
dapart: "," INT "days" "apart" "," "starting" "from" "a" "fixed" "day"
year: "in" "year" INT | "in" "years" vlist                                // D6
short: ";" "the" list{ORD} ("runs" | "run") "only" "in" "months" "that" "have" ("one" | "them")   // D3, X5
     | ";" ("it" | beforeitem) "runs" "only" "in" "months" "of" INT "days" ["or" "more"]           // X6

// Z1–Z3: a written zone, its shift from UTC and from the scheduler's zone
zone: "UTC" ["," schedshift]                                              // Z1, Z3
    | zonename "time" "," utcshift ["," "and" schedshift]                 // Z1, Z2, Z3
utcshift: offset ("behind" | "ahead" "of") "UTC" ["," second months]      // Z2
        | "the" "same" "as" "UTC" ["," second months]
schedshift: offset ("behind" | "ahead" "of") schedname ["," second months]   // Z3
          | "the" "same" "as" schedname ["," second months]
second: offset ["behind" | "ahead"] | "the" "same" "as" ("UTC" | schedname)  // Z2, Z3
months: "from" MONTHNAME "to" MONTHNAME                                   // Z2, Z3
schedname: zonename "time" | "the" "scheduler's" "time"                   // Z3, Z9
offset: INT ("hour" | "hours") [INT ("minute" | "minutes")]               // Z2
      | INT ("minute" | "minutes")
zonename: ZONEWORD+                                                       // Z1: "New York", "Etc/GMT+5", "US/Eastern"
ZONEWORD: /[A-Za-z0-9][A-Za-z0-9+\/:_-]*/

interval: "every" DURATION ("from" "when" "scheduling" "started"         // P3
                           | "from" "Unix" "epoch") [ivnote]
ivnote: "(" "written" "as" DURATION "," ivhow ")"                        // P3
ivhow: "rounded" "up" "to" ("the" DURATION "minimum" | "whole" "seconds")
     | "cut" "to" "whole" "seconds"

note: "(" ival (";" ival)* ")"                                            // T1
ival: "every" (unit | INT units) ["," "starting" "over" "each" unit]
unit: "second" | "minute" | "hour" | "day" | "month" | "year"
units: "seconds" | "minutes" | "hours" | "days" | "months" | "years"

list{x}: x | x "and" x | x ("," x)+ "," "and" x                          // G8
vlist: list{vitem} | INT "," INT "," INT "," "…" INT                      // T1, T9
vitem: INT ["thru" INT]

CLOCK12: /(1[0-2]|[1-9])(:[0-5][0-9]){1,2} [ap]m|(1[01]|[1-9]) [ap]m|12 am/   // T12, R2
INT: /[0-9]+/
DURATION: /[-+]?((([0-9]+\.?[0-9]*|\.[0-9]+)(ns|us|µs|μs|ms|s|m|h))+|0)/   // P3: Go's duration
ORD: /[0-9]+(st|nd|rd|th)/
NTH: "first" | "second" | "third" | "fourth" | "fifth" | "last"
DAYNAME: "Sunday" | "Monday" | "Tuesday" | "Wednesday" | "Thursday" | "Friday" | "Saturday"
MONTHNAME: "January" | "February" | "March" | "April" | "May" | "June" | "July"
         | "August" | "September" | "October" | "November" | "December"

// ---------------- notes (DescribeSpecNote) ----------------
// A note is its own text, not a description: it starts at notetext.
notetext: nclause ("," nclause)* [";" znote] | znote                        // N6, Z4

// Z4: the windows in which a written zone is off the shift its description states
znote: zsent (";" zsent)* ["," "between" "the" "two" "zones'" "clock" "changes"]   // Z4
zsent: zonename "is" zshift list{window}                                    // Z4, G8
zshift: offset ("behind" | "ahead" "of") zobject | "the" "same" "as" zobject
zobject: zonename | "the" "scheduler's" "time"
window: "from" MONTHNAME INT "to" [MONTHNAME] INT | "on" MONTHNAME INT     // Z4: the dates of its first and last instant

nclause: ntime | nday | nmonth

// N2, N3: a hashed step in a time field, with a variable; N7, N8: hour steps
ntime: "at" ("seconds" | "minutes") vals tplace where [tail]
     | "at" ("seconds" | "minutes") toutcomes tplace "," "depending" "on" "the" "hash" "key"   // N2, N4: a wrapped range lists
     | hlead "a" "fixed" "hour" "between" clock "and" clock "and" "every" INT "hours" "after" "it" ["thru" clock] [note]   // N7, N8, T1
tplace: "past" "the" "hour" | "during" hours | "past" "every" "hour" hourrange | "within" "a" "minute"   // R6, R9, C1
      | "past" "every" "hour" "from" clock "thru" clock "and" "the" clock "hour"   // T9: a last part of one hour
      | "past" "the" clock "hour" "and" "every" "hour" "from" clock "thru" clock   // T9: a first part of one hour
      | "within" "every" "minute" ("during" hours | hourrange)             // C1, R12
      | "within" ("minute" INT | "minutes" vlist) "in" "every" "hour" [note]   // C1, T1
      | "past" "the" "top" "of" "every" "hour"                              // C1, R4
      | nhstep                                                              // R11
nhstep: "every" INT "hours" ("starting" "with" hours | "from" list{hcrange})   // R11, T9
// N8: the minutes of a hashed hour step, as the description names them
hlead: "at" "the" "top" "of"                                                // R4
     | "at" INT ("minute" | "minutes") "past"                              // R5
     | "every" "minute" "during"                                            // H14
     | "at" "minutes" vlist "during"                                        // H22
     | "at" "a" "fixed" "minute" ["between" "minutes" INT "and" INT] "during"   // H22, H3
toutcomes: list{INT} (";" list{INT})* ";" "or" list{INT}                    // N2, N4: values as they run, ordered by h

// N4, N5: date fields
nday: "on" "days" vals ofdays where [tail] [shorttail]
    | "on" ["the" ORD "and"] "day" VAR ("of" "every" "month" | "of" "the" "month" [inmonths]) where [daytail]
    | "on" outcomes [ofdays] "," "depending" "on" "the" "hash" "key" [shortdays]
    | "on" outcome ofdays                                                  // N3: one outcome left
shorttail: ";" vterm "runs" "only" "in" "months" "that" "have" "one"        // N3
         | ";" list{vterm} "run" "only" "in" "months" "that" "have" "them"
shortdays: ";" "a" "short" "month" "skips" "the" "days" "it" "lacks" "and" "changes" "the" "last" "step"   // N4
         | ";" "the" ORD "runs" "only" "in" "months" "that" "have" "one"    // N3
         | ";" "the" list{ORD} "run" "only" "in" "months" "that" "have" "them"
ofdays: "of" "every" "month" | "of" "the" "month" [inmonths]                // N5
inmonths: "in" list{mrun}                                                   // N5: a written month
mrun: MONTHNAME ["thru" MONTHNAME]
nmonth: "in" "months" vals where [tail]
      | "in" outcomes "," "depending" "on" "the" "hash" "key"

// values with a variable (G8, T1, N3)
vals: vterm "and" vterm | vterm ("," vterm)+ "," "and" vterm
    | vterm "," vterm "," vterm "," "…" vterm
vterm: VAR ["+" INT]
where: "," "where" VAR "is" "a" "fixed" ("second" | "minute" | "day" | "month") whererange
whererange: "from" bound "to" bound | "between" bound "and" bound ["or" bound "and" bound]   // N2, N3, N5
    | "," "either" "day" bound "or" "between" "days" bound "and" bound | "," "either" "between" "days" bound "and" bound "or" "day" bound
bound: INT ["(" MONTHNAME ")"]
tail: ";" vterm "runs" "only" "when" VAR "is" "below" INT                   // N3
daytail: ";" "a" "month" "without" "day" VAR ("is" "skipped" | "runs" "on" "the" ORD "only" | "runs" "only" "on" "the" ORD "," "if" "it" "has" "one")   // N5

// N4: outcomes, ordered by h, each in the order it runs
outcomes: outcome (";" outcome)* ";" "or" outcome
outcome: list{DAYNAME} | list{MONTHNAME}
       | "the" ORD ["and" ORD] | "the" ORD ("," ORD)+ "," "and" ORD
       | "the" ORD "," ORD "," ORD "," "…" ORD                             // T1
VAR: /[hkjmnp]/                                                          // N6
```

## How the wording was chosen

The wording is for people. It was tested with blind reader trials:

1. Each reader gets only descriptions, never the specs, plus a start time.
2. The reader lists the next runs. The start times sit near a boundary (the
   end of an hour, a day or a month), where a misreading shows.
3. Answers are scored against the runs go-cron actually computes for the
   spec.

Blind reader trials are a proxy for people: they show where a sentence's
structure breaks (a clause skipped, a parenthesis ignored, a rule
misapplied), and their misses are checked against everyday usage. A wording is chosen because people
would say it and the trials show it carries the schedule, not for a score.
Examples from the trials:

- Values-first steps ("at minutes 0, 7, 14, … 56 past the hour") replaced
  words-only steps ("every 7 minutes past the hour"), which readers took as
  a steady rhythm or as one run at :07.
- The span form leads with the first and last run, because readers dropped
  the runs in the last hour of "hours 9 thru 17".
- "every day" follows clock times: without it, readers noted that nothing
  said daily.

Cron ranges include both ends, so every range a description names does too. A
description never ends a span with "to" and a clock time, because "10 pm to
midnight" stops before midnight in everyday speech; a span names its last
minute instead ("from 9 am thru 5:59 pm").

Readers and a grammar checker were asked about the words for a range.
Automated readers look for precision: several preferred "from…to" because
"between" can exclude its ends, yet none misread the ends of "between". The
grammar checker preferred "between". People take the ends from context, and a
description is for people, so both forms stay. A range the spec writes and a
range of clock times read "between" ("between minutes 0 and 29", "between
midnight and 5 am"). A range worked out over plain numbers reads "from…to"
("where h is a fixed minute from 0 to 14"): counted numbers include the end of
"from…to", as in counting from 1 to 10, where a clock time after "to" does not.
The words "inclusive" and "exclusive" stay out of descriptions, as every range
here includes both ends; feedback may bring them in.

The checker's fixes were not taken on trust: it offered to change "the 1st or
the 10th" to "the 1st and the 10th", which is a different schedule. A wording's
meaning is checked against `Next()`.

"between the 1st or the 10th and 31st" was rejected by every reader, and one
misread it, so a part with one value now stands apart: "either the 1st or between the
10th and 31st". Each alternative keeps its unit ("either minute 0 or between
minutes 50 and 59"), since bare numbers lose what they count, and what follows
the value comes before "either" so it covers both.

The "on" in "either between the 1st and 5th or on the 31st" was added after the
trials: two readers independently said the form without it could briefly read as
a range running to the 31st, though none answered wrongly.

Three or more named hours read "the hours of midnight, 6 am, noon, and 6 pm",
and so do the ends of a fixed hour's range ("between the hours of midnight and
5 am"). With the unit last, a list that starts with midnight dropped its article
and read "midnight and 5 am hours", where "5 am hours" looks like a plural of
its own. The unit now comes before the values, as it does for minutes ("minutes
0 and 30"). One hour stays "the 9 am hour".

Two named hours each keep the word: "the 9 am hour and the 5 pm hour". In the
trials one reader took both "the hours of 9 am and 5 pm" and "the 9 am and 5 pm
hours" as every hour from 9 am to 5 pm, for 2 am and 2 pm as well, and other
readers named that reading. With the word repeated no reader did.

A step of days counts only the days that run. An earlier form counted the
months with none ("on 0 to 2 days in every month"), which names a run that does
not happen and says "every month" of months the job skips. Where a month can be
skipped the days are now "in months", and beside named months they are "of the
month", as plain days are ("on the 1st and 15th of the month in February"). The
step's range names its unit ("between days 1st and 5th"), since after "in
months" a bare "between the 1st and 5th" reads as a range of months.

The description of a hashed day does not say which days a short month lacks,
as it does not name the days. The note does, in the words of the plain days:
"; h+20 and h+30 run only in months that have them", "; the 29th, 30th, and
31st run only in months that have them", "; a month without day h is skipped".
It says so with no month written as well, since most schedules write none.

"fixed" replaced "hashed" because it says what a reader can rely
on.

A written zone reads the same all year. The description could give the shift
in force when it is produced ("4 hours behind UTC"), but that sentence is wrong
after the next clock change, and a description is read long after it is made.
So it gives the January shift, the other value, and the months the other value
holds. Months, not dates, go in the description: a zone's months hold from year
to year, and its dates do not. Where both zones change with the season, on
different dates, the description keeps one shift, the one in force for most of that year, and the
note gives the windows by date, exactly, for the current year. A window under a day is left out, so that two zones that
change on one date, as New York and Los Angeles do, get no note every year. A
run inside such a window is an hour off the stated shift, and can fall on
another date: at 3:30 am New York time on March 14, 2027, Los Angeles is at
11:30 pm on March 13, not at 12:30 am on March 14.

## Extending the wording

When a parser option or a new field form changes what a spec means:

1. Add golden rows to `describeGoldens` in `describe_test.go`, one per new
   form, with the description you want, and check each against the runs
   `Next()` computes. If the form changes a note, add rows for it to
   `describeNoteGoldens`.
2. Add the production to the EBNF above and to `describeGrammar` in the same
   test file, citing the rule it carries; a note's goes to
   `describeNoteGrammar`. One grammar covers every option set: a description
   must mean one schedule whichever options produced it.
3. For new wording, run a reader trial as described above before settling
   it, with start times that cross the boundary the wording is about.
4. Add the rule that decides between forms to "Rules".
