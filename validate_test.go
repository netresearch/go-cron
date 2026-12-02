// Copyright (c) 2025-2026 Lufox Digital GmbH
// SPDX-License-Identifier: MIT

package cron

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestValidateSpec tests the ValidateSpec function for basic validation.
func TestValidateSpec(t *testing.T) {
	tests := []struct {
		name    string
		spec    string
		options []ParseOption
		wantErr bool
		errMsg  string
	}{
		// Valid standard expressions
		{
			name:    "valid standard 5-field",
			spec:    "0 * * * *",
			wantErr: false,
		},
		{
			name:    "valid with ranges",
			spec:    "0 9-17 * * MON-FRI",
			wantErr: false,
		},
		{
			name:    "valid with step",
			spec:    "*/15 * * * *",
			wantErr: false,
		},
		{
			name:    "valid descriptor",
			spec:    "@hourly",
			wantErr: false,
		},
		{
			name:    "valid every descriptor",
			spec:    "@every 1h30m",
			wantErr: false,
		},
		{
			name:    "valid with timezone",
			spec:    "TZ=America/New_York 0 9 * * *",
			wantErr: false,
		},

		// Invalid expressions
		{
			name:    "empty spec",
			spec:    "",
			wantErr: true,
			errMsg:  "empty",
		},
		{
			name:    "too few fields",
			spec:    "* * *",
			wantErr: true,
			errMsg:  "expected",
		},
		{
			name:    "too many fields",
			spec:    "* * * * * * *",
			wantErr: true,
			errMsg:  "expected",
		},
		{
			name:    "invalid minute value",
			spec:    "60 * * * *",
			wantErr: true,
			errMsg:  "above maximum",
		},
		{
			name:    "invalid hour value",
			spec:    "0 25 * * *",
			wantErr: true,
			errMsg:  "above maximum",
		},
		{
			name:    "invalid day of month",
			spec:    "0 0 32 * *",
			wantErr: true,
			errMsg:  "above maximum",
		},
		{
			name:    "invalid month",
			spec:    "0 0 1 13 *",
			wantErr: true,
			errMsg:  "above maximum",
		},
		{
			name:    "invalid day of week",
			spec:    "0 0 * * 8",
			wantErr: true,
			errMsg:  "above maximum",
		},
		{
			name:    "invalid step larger than range",
			spec:    "0-2/5 * * * *",
			wantErr: true,
			errMsg:  "step (5) must be less than range size (3)",
		},
		{
			name:    "invalid timezone",
			spec:    "TZ=Invalid/Zone 0 * * * *",
			wantErr: true,
			errMsg:  "time zone",
		},
		{
			name:    "invalid descriptor",
			spec:    "@invalid",
			wantErr: true,
			errMsg:  "unrecognized descriptor",
		},
		{
			name:    "invalid every duration",
			spec:    "@every invalid",
			wantErr: true,
			errMsg:  "parse duration",
		},
		{
			name:    "negative value",
			spec:    "-1 * * * *",
			wantErr: true,
			errMsg:  "failed to parse",
		},

		// With seconds option
		{
			name:    "valid 6-field with seconds",
			spec:    "30 0 * * * *",
			options: []ParseOption{Second | Minute | Hour | Dom | Month | Dow},
			wantErr: false,
		},
		{
			name:    "invalid seconds value",
			spec:    "60 0 * * * *",
			options: []ParseOption{Second | Minute | Hour | Dom | Month | Dow},
			wantErr: true,
			errMsg:  "above maximum",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var err error
			if len(tt.options) > 0 {
				err = ValidateSpec(tt.spec, tt.options[0])
			} else {
				err = ValidateSpec(tt.spec)
			}

			if tt.wantErr {
				if err == nil {
					t.Errorf("ValidateSpec(%q) expected error containing %q, got nil", tt.spec, tt.errMsg)
				} else if tt.errMsg != "" && !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("ValidateSpec(%q) error = %v, want error containing %q", tt.spec, err, tt.errMsg)
				}
			} else {
				if err != nil {
					t.Errorf("ValidateSpec(%q) unexpected error: %v", tt.spec, err)
				}
			}
		})
	}
}

// TestValidateSpecWithParser tests validation with custom parser configurations.
func TestValidateSpecWithParser(t *testing.T) {
	tests := []struct {
		name    string
		spec    string
		options ParseOption
		wantErr bool
	}{
		{
			name:    "seconds parser accepts 6 fields",
			spec:    "0 0 * * * *",
			options: Second | Minute | Hour | Dom | Month | Dow,
			wantErr: false,
		},
		{
			name:    "standard parser rejects 6 fields",
			spec:    "0 0 * * * *",
			options: Minute | Hour | Dom | Month | Dow,
			wantErr: true,
		},
		{
			name:    "descriptor disabled rejects @hourly",
			spec:    "@hourly",
			options: Minute | Hour | Dom | Month | Dow,
			wantErr: true,
		},
		{
			name:    "descriptor enabled accepts @hourly",
			spec:    "@hourly",
			options: Minute | Hour | Dom | Month | Dow | Descriptor,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateSpec(tt.spec, tt.options)
			if tt.wantErr && err == nil {
				t.Errorf("ValidateSpec(%q) expected error, got nil", tt.spec)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("ValidateSpec(%q) unexpected error: %v", tt.spec, err)
			}
		})
	}
}

// TestAnalyzeSpec tests the AnalyzeSpec function for detailed analysis.
func TestAnalyzeSpec(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name           string
		spec           string
		options        []ParseOption
		wantValid      bool
		wantErrMsg     string
		checkNextRun   bool
		nextRunAfter   time.Time
		nextRunBefore  time.Time
		checkFields    bool
		expectedFields map[string]string
	}{
		{
			name:         "valid hourly",
			spec:         "0 * * * *",
			wantValid:    true,
			checkNextRun: true,
			nextRunAfter: now,
			// Next run should be within the next hour
			nextRunBefore: now.Add(61 * time.Minute),
		},
		{
			name:         "valid daily at 9am",
			spec:         "0 9 * * *",
			wantValid:    true,
			checkNextRun: true,
			nextRunAfter: now,
			// Next 9am could be up to 24 hours away
			nextRunBefore: now.Add(25 * time.Hour),
		},
		{
			name:       "invalid empty",
			spec:       "",
			wantValid:  false,
			wantErrMsg: "empty",
		},
		{
			name:       "invalid syntax",
			spec:       "invalid cron",
			wantValid:  false,
			wantErrMsg: "expected",
		},
		{
			name:       "invalid range",
			spec:       "0 25 * * *",
			wantValid:  false,
			wantErrMsg: "above maximum",
		},
		{
			name:        "check fields for standard expression",
			spec:        "30 9 15 6 1",
			wantValid:   true,
			checkFields: true,
			expectedFields: map[string]string{
				"minute":       "30",
				"hour":         "9",
				"day_of_month": "15",
				"month":        "6",
				"day_of_week":  "1",
			},
		},
		{
			name:        "check fields with wildcards",
			spec:        "*/15 * * * *",
			wantValid:   true,
			checkFields: true,
			expectedFields: map[string]string{
				"minute":       "*/15",
				"hour":         "*",
				"day_of_month": "*",
				"month":        "*",
				"day_of_week":  "*",
			},
		},
		{
			name:      "descriptor @hourly",
			spec:      "@hourly",
			wantValid: true,
		},
		{
			name:      "descriptor @every",
			spec:      "@every 5m",
			wantValid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result SpecAnalysis
			if len(tt.options) > 0 {
				result = AnalyzeSpec(tt.spec, tt.options[0])
			} else {
				result = AnalyzeSpec(tt.spec)
			}

			if result.Valid != tt.wantValid {
				t.Errorf("AnalyzeSpec(%q).Valid = %v, want %v", tt.spec, result.Valid, tt.wantValid)
			}

			if !tt.wantValid {
				if result.Error == nil {
					t.Errorf("AnalyzeSpec(%q) expected error, got nil", tt.spec)
				} else if tt.wantErrMsg != "" && !strings.Contains(result.Error.Error(), tt.wantErrMsg) {
					t.Errorf("AnalyzeSpec(%q).Error = %v, want containing %q", tt.spec, result.Error, tt.wantErrMsg)
				}
			}

			if tt.checkNextRun && tt.wantValid {
				if result.NextRun.IsZero() {
					t.Errorf("AnalyzeSpec(%q).NextRun is zero, expected a time", tt.spec)
				} else {
					if result.NextRun.Before(tt.nextRunAfter) {
						t.Errorf("AnalyzeSpec(%q).NextRun = %v, want after %v", tt.spec, result.NextRun, tt.nextRunAfter)
					}
					if result.NextRun.After(tt.nextRunBefore) {
						t.Errorf("AnalyzeSpec(%q).NextRun = %v, want before %v", tt.spec, result.NextRun, tt.nextRunBefore)
					}
				}
			}

			if tt.checkFields && tt.wantValid {
				for field, expectedVal := range tt.expectedFields {
					if actual, ok := result.Fields[field]; !ok {
						t.Errorf("AnalyzeSpec(%q).Fields missing key %q", tt.spec, field)
					} else if actual != expectedVal {
						t.Errorf("AnalyzeSpec(%q).Fields[%q] = %q, want %q", tt.spec, field, actual, expectedVal)
					}
				}
			}
		})
	}
}

// TestAnalyzeSpecDescription checks that AnalyzeSpec carries the
// description and its note, as DescribeSpec and DescribeSpecNote give them.
func TestAnalyzeSpecDescription(t *testing.T) {
	hash := Minute | Hour | Dom | Month | Dow | Hash
	for _, tt := range []struct {
		name       string
		result     SpecAnalysis
		desc, note string
	}{
		{"plain", AnalyzeSpec("0 9 * * 1-5"), "at 9 am on Monday thru Friday", ""},
		{"descriptor", AnalyzeSpec("@weekly"), "at 12 am on Sunday", ""},
		{
			"hashed", AnalyzeSpecWithHash("H/15 * * * *", hash, "job"), "4 runs in every hour, 15 minutes apart, starting from a fixed minute; the hash key fixes the minute",
			"at minutes h, h+15, h+30, and h+45 past the hour, where h is a fixed minute from 0 to 14",
		},
		{
			"with hash", AnalyzeSpecWithHash("0 9 * * H/2", hash, "job"), "at 9 am on 3 or 4 days in every week, 2 days apart, starting from a fixed day; the hash key fixes the day",
			"on Sunday, Tuesday, Thursday, and Saturday; or Monday, Wednesday, and Friday, depending on the hash key",
		},
		{"invalid", AnalyzeSpec("61 * * * *"), "", ""},
	} {
		if tt.result.Description != tt.desc || tt.result.DescriptionNote != tt.note {
			t.Errorf("%s: got %q, %q; want %q, %q", tt.name, tt.result.Description, tt.result.DescriptionNote, tt.desc, tt.note)
		}
	}
}

// TestAnalyzeSpecTimezone tests timezone handling in analysis.
func TestAnalyzeSpecTimezone(t *testing.T) {
	result := AnalyzeSpec("TZ=America/New_York 0 9 * * *")
	if !result.Valid {
		t.Fatalf("AnalyzeSpec with timezone failed: %v", result.Error)
	}

	if result.Location == nil {
		t.Error("AnalyzeSpec should populate Location for timezone specs")
	} else if result.Location.String() != "America/New_York" {
		t.Errorf("AnalyzeSpec location = %q, want %q", result.Location.String(), "America/New_York")
	}
}

// TestAnalyzeSpecDescriptor tests descriptor analysis.
func TestAnalyzeSpecDescriptor(t *testing.T) {
	tests := []struct {
		name           string
		spec           string
		wantDescriptor bool
		wantInterval   time.Duration
	}{
		{
			name:           "@hourly",
			spec:           "@hourly",
			wantDescriptor: true,
		},
		{
			name:           "@daily",
			spec:           "@daily",
			wantDescriptor: true,
		},
		{
			name:           "@every 30m",
			spec:           "@every 30m",
			wantDescriptor: true,
			wantInterval:   30 * time.Minute,
		},
		{
			name:           "@every 2h15m",
			spec:           "@every 2h15m",
			wantDescriptor: true,
			wantInterval:   2*time.Hour + 15*time.Minute,
		},
		{
			name:           "standard expression",
			spec:           "0 * * * *",
			wantDescriptor: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := AnalyzeSpec(tt.spec)
			if !result.Valid {
				t.Fatalf("AnalyzeSpec(%q) failed: %v", tt.spec, result.Error)
			}

			if result.IsDescriptor != tt.wantDescriptor {
				t.Errorf("AnalyzeSpec(%q).IsDescriptor = %v, want %v", tt.spec, result.IsDescriptor, tt.wantDescriptor)
			}

			if tt.wantInterval > 0 && result.Interval != tt.wantInterval {
				t.Errorf("AnalyzeSpec(%q).Interval = %v, want %v", tt.spec, result.Interval, tt.wantInterval)
			}
		})
	}
}

// TestValidateSpecPerformance ensures validation is fast.
func TestValidateSpecPerformance(t *testing.T) {
	specs := []string{
		"* * * * *",
		"0 9-17 * * MON-FRI",
		"*/15 * * * *",
		"@hourly",
		"@every 5m",
		"TZ=UTC 0 0 * * *",
	}

	start := time.Now()
	iterations := 1000

	for range iterations {
		for _, spec := range specs {
			_ = ValidateSpec(spec)
		}
	}

	elapsed := time.Since(start)
	avgPerValidation := elapsed / time.Duration(iterations*len(specs))

	// Validation should be very fast (under 100µs per call)
	if avgPerValidation > 100*time.Microsecond {
		t.Errorf("Validation too slow: %v per call, want < 100µs", avgPerValidation)
	}
}

// TestValidateSpecEdgeCases tests edge cases and boundary conditions.
func TestValidateSpecEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		spec    string
		wantErr bool
	}{
		// Boundary values
		{"minute 0", "0 * * * *", false},
		{"minute 59", "59 * * * *", false},
		{"hour 0", "0 0 * * *", false},
		{"hour 23", "0 23 * * *", false},
		{"dom 1", "0 0 1 * *", false},
		{"dom 31", "0 0 31 * *", false},
		{"month 1", "0 0 1 1 *", false},
		{"month 12", "0 0 1 12 *", false},
		{"dow 0 (Sunday)", "0 0 * * 0", false},
		{"dow 6 (Saturday)", "0 0 * * 6", false},
		{"dow 7 (Sunday alt)", "0 0 * * 7", false},

		// Named values
		{"month JAN", "0 0 1 JAN *", false},
		{"month DEC", "0 0 1 DEC *", false},
		{"dow SUN", "0 0 * * SUN", false},
		{"dow SAT", "0 0 * * SAT", false},
		{"dow MON-FRI range", "0 9 * * MON-FRI", false},

		// Question mark (any)
		{"question mark dom", "0 0 ? * *", false},
		{"question mark dow", "0 0 * * ?", false},

		// Complex expressions
		{"multiple ranges", "0 9-12,14-18 * * *", false},
		{"multiple steps", "0,15,30,45 * * * *", false},
		{"step with range", "0-30/10 * * * *", false},

		// Whitespace handling
		{"extra spaces", "0   *   *   *   *", false}, // strings.Fields handles multiple spaces
		{"tabs", "0\t*\t*\t*\t*", false},             // Tabs are valid separators

		// Long spec (should be rejected)
		{"spec too long", string(make([]byte, MaxSpecLength+1)), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateSpec(tt.spec)
			if tt.wantErr && err == nil {
				t.Errorf("ValidateSpec(%q) expected error, got nil", tt.spec)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("ValidateSpec(%q) unexpected error: %v", tt.spec, err)
			}
		})
	}
}

// TestValidateSpecConcurrent tests thread safety of validation.
func TestValidateSpecConcurrent(t *testing.T) {
	specs := []string{
		"* * * * *",
		"0 9 * * *",
		"@hourly",
		"@every 5m",
		"TZ=UTC 0 0 * * *",
	}

	done := make(chan bool)
	for range 10 {
		go func() {
			for range 100 {
				for _, spec := range specs {
					_ = ValidateSpec(spec)
					_ = AnalyzeSpec(spec)
				}
			}
			done <- true
		}()
	}

	for range 10 {
		<-done
	}
}

// TestValidateSpecs tests bulk validation of cron expressions.
func TestValidateSpecs(t *testing.T) {
	tests := []struct {
		name           string
		specs          []string
		options        []ParseOption
		wantErrIndices []int
	}{
		{
			name:           "all valid",
			specs:          []string{"* * * * *", "@hourly", "0 9 * * MON-FRI"},
			wantErrIndices: nil,
		},
		{
			name:           "all invalid",
			specs:          []string{"invalid", "bad", "wrong"},
			wantErrIndices: []int{0, 1, 2},
		},
		{
			name:           "mixed valid and invalid",
			specs:          []string{"* * * * *", "invalid", "0 9 * * MON-FRI", "bad"},
			wantErrIndices: []int{1, 3},
		},
		{
			name:           "empty slice",
			specs:          []string{},
			wantErrIndices: nil,
		},
		{
			name:           "single valid",
			specs:          []string{"@every 1h"},
			wantErrIndices: nil,
		},
		{
			name:           "single invalid",
			specs:          []string{"not-a-cron"},
			wantErrIndices: []int{0},
		},
		{
			name:           "empty spec in list",
			specs:          []string{"* * * * *", "", "0 0 * * *"},
			wantErrIndices: []int{1},
		},
		{
			name:           "invalid values",
			specs:          []string{"60 * * * *", "0 25 * * *", "0 0 32 * *"},
			wantErrIndices: []int{0, 1, 2},
		},
		{
			name:           "with seconds option - valid",
			specs:          []string{"0 * * * * *", "30 0 9 * * *"},
			options:        []ParseOption{Second | Minute | Hour | Dom | Month | Dow},
			wantErrIndices: nil,
		},
		{
			name:           "with seconds option - mixed",
			specs:          []string{"0 * * * * *", "* * * * *", "invalid"},
			options:        []ParseOption{Second | Minute | Hour | Dom | Month | Dow},
			wantErrIndices: []int{1, 2}, // 5-field fails when seconds required
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := ValidateSpecs(tt.specs, tt.options...)

			// Check we got errors at expected indices
			if len(tt.wantErrIndices) == 0 {
				if len(errors) != 0 {
					t.Errorf("expected no errors, got %d: %v", len(errors), errors)
				}
				return
			}

			if len(errors) != len(tt.wantErrIndices) {
				t.Errorf("expected %d errors, got %d: %v", len(tt.wantErrIndices), len(errors), errors)
				return
			}

			for _, idx := range tt.wantErrIndices {
				if _, ok := errors[idx]; !ok {
					t.Errorf("expected error at index %d, but not found", idx)
				}
			}

			// Verify no unexpected errors
			for idx := range errors {
				found := slices.Contains(tt.wantErrIndices, idx)
				if !found {
					t.Errorf("unexpected error at index %d: %v", idx, errors[idx])
				}
			}
		})
	}
}

// TestValidateSpecsReturnsEmptyMapNotNil verifies the function returns empty map, not nil.
func TestValidateSpecsReturnsEmptyMapNotNil(t *testing.T) {
	errors := ValidateSpecs([]string{"* * * * *", "@hourly"})
	if errors == nil {
		t.Error("expected empty map, got nil")
	}
	if len(errors) != 0 {
		t.Errorf("expected empty map, got %d errors", len(errors))
	}
}

// TestValidateSpecsErrorMessages verifies error messages are meaningful.
func TestValidateSpecsErrorMessages(t *testing.T) {
	specs := []string{
		"60 * * * *", // invalid minute
		"",           // empty
		"not-a-cron", // invalid format
	}

	errors := ValidateSpecs(specs)

	if len(errors) != 3 {
		t.Fatalf("expected 3 errors, got %d", len(errors))
	}

	// Check error at index 0 mentions the value issue
	if err, ok := errors[0]; ok {
		if !strings.Contains(err.Error(), "above maximum") {
			t.Errorf("expected 'above maximum' in error, got: %v", err)
		}
	}

	// Check error at index 1 mentions empty
	if err, ok := errors[1]; ok {
		if !strings.Contains(err.Error(), "empty") {
			t.Errorf("expected 'empty' in error, got: %v", err)
		}
	}
}

// TestValidateSpecsConcurrent tests concurrent use of ValidateSpecs.
func TestValidateSpecsConcurrent(t *testing.T) {
	specs := []string{"* * * * *", "invalid", "@hourly", "bad", "0 9 * * MON-FRI"}
	done := make(chan bool)

	for range 10 {
		go func() {
			for range 100 {
				errors := ValidateSpecs(specs)
				// Should always have exactly 2 errors (indices 1 and 3)
				if len(errors) != 2 {
					t.Errorf("expected 2 errors, got %d", len(errors))
				}
			}
			done <- true
		}()
	}

	for range 10 {
		<-done
	}
}

// TestAnalyzeSpecDomDowWarning tests that AnalyzeSpec adds a warning when both
// day-of-month and day-of-week are restricted (AND logic in effect).
func TestAnalyzeSpecDomDowWarning(t *testing.T) {
	tests := []struct {
		name        string
		spec        string
		options     []ParseOption
		wantWarning bool
	}{
		{
			name:        "both DOM and DOW restricted - should warn",
			spec:        "0 9 15 * FRI",
			wantWarning: true,
		},
		{
			name:        "Friday the 13th - should warn",
			spec:        "0 0 13 * FRI",
			wantWarning: true,
		},
		{
			name:        "last Friday of month pattern - should warn",
			spec:        "0 0 25-31 * FRI",
			wantWarning: true,
		},
		{
			name:        "first Monday of month pattern - should warn",
			spec:        "0 9 1-7 * MON",
			wantWarning: true,
		},
		{
			name:        "only DOM restricted (DOW is *) - no warning",
			spec:        "0 9 15 * *",
			wantWarning: false,
		},
		{
			name:        "only DOW restricted (DOM is *) - no warning",
			spec:        "0 9 * * FRI",
			wantWarning: false,
		},
		{
			name:        "both DOM and DOW are * - no warning",
			spec:        "0 9 * * *",
			wantWarning: false,
		},
		{
			name:        "DOM is ? (any) and DOW restricted - no warning",
			spec:        "0 9 ? * FRI",
			wantWarning: false,
		},
		{
			name:        "DOM restricted and DOW is ? (any) - no warning",
			spec:        "0 9 15 * ?",
			wantWarning: false,
		},
		{
			name:        "descriptor - no warning",
			spec:        "@daily",
			wantWarning: false,
		},
		{
			name:        "every interval - no warning",
			spec:        "@every 1h",
			wantWarning: false,
		},
		{
			name:        "with DowOrDom option - no warning even with both restricted",
			spec:        "0 9 15 * FRI",
			options:     []ParseOption{Minute | Hour | Dom | Month | Dow | DowOrDom | Descriptor},
			wantWarning: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result SpecAnalysis
			if len(tt.options) > 0 {
				result = AnalyzeSpec(tt.spec, tt.options[0])
			} else {
				result = AnalyzeSpec(tt.spec)
			}

			if !result.Valid {
				t.Fatalf("AnalyzeSpec(%q) unexpectedly invalid: %v", tt.spec, result.Error)
			}

			hasWarning := len(result.Warnings) > 0
			if hasWarning != tt.wantWarning {
				t.Errorf("AnalyzeSpec(%q) warnings = %v, wantWarning = %v",
					tt.spec, result.Warnings, tt.wantWarning)
			}

			if tt.wantWarning && hasWarning {
				// Verify warning message content
				found := false
				for _, w := range result.Warnings {
					if strings.Contains(w, "AND logic") && strings.Contains(w, "day-of-month") {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected warning about AND logic for DOM/DOW, got: %v", result.Warnings)
				}
			}
		})
	}
}

// TestAnalyzeSpec_ParseFields tests parseFields() for various field counts.
func TestAnalyzeSpec_ParseFields(t *testing.T) {
	testCases := []struct {
		name           string
		p              Parser
		spec           string
		expectedFields map[string]string
		unexpectedKeys []string
	}{
		{
			name: "6-field with year",
			p:    NewParser(Minute | Hour | Dom | Month | Dow | Year),
			spec: "0 9 15 6 1 2026",
			expectedFields: map[string]string{
				"minute":       "0",
				"hour":         "9",
				"day_of_month": "15",
				"month":        "6",
				"day_of_week":  "1",
				"year":         "2026",
			},
			unexpectedKeys: []string{"second"},
		},
		{
			name: "6-field with seconds",
			p:    NewParser(Second | Minute | Hour | Dom | Month | Dow),
			spec: "30 0 9 15 6 1",
			expectedFields: map[string]string{
				"second":       "30",
				"minute":       "0",
				"hour":         "9",
				"day_of_month": "15",
				"month":        "6",
				"day_of_week":  "1",
			},
			unexpectedKeys: []string{"year"},
		},
		{
			name: "7-field with seconds and year",
			p:    NewParser(Second | Minute | Hour | Dom | Month | Dow | Year),
			spec: "30 0 9 15 6 1 2026",
			expectedFields: map[string]string{
				"second":       "30",
				"minute":       "0",
				"hour":         "9",
				"day_of_month": "15",
				"month":        "6",
				"day_of_week":  "1",
				"year":         "2026",
			},
		},
		{
			name: "6-field with a wildcard year",
			p:    NewParser(Minute | Hour | Dom | Month | Dow | Year),
			spec: "0 9 * * 1 *",
			expectedFields: map[string]string{
				"minute":       "0",
				"hour":         "9",
				"day_of_month": "*",
				"month":        "*",
				"day_of_week":  "1",
				"year":         "*",
			},
			unexpectedKeys: []string{"second"},
		},
		{
			name: "5-field with an optional year left out",
			p:    NewParser(Minute | Hour | Dom | Month | Dow | YearOptional),
			spec: "0 9 * * 1",
			expectedFields: map[string]string{
				"minute":      "0",
				"day_of_week": "1",
			},
			unexpectedKeys: []string{"second", "year"},
		},
		{
			name: "6-field with optional seconds and a wildcard year read as seconds",
			p:    NewParser(SecondOptional | Minute | Hour | Dom | Month | Dow | Year),
			spec: "0 9 * * 1 *",
			expectedFields: map[string]string{
				"second":      "0",
				"minute":      "9",
				"day_of_week": "*",
			},
			unexpectedKeys: []string{"year"},
		},
		{
			name: "5-field with seconds and an optional day of week left out",
			p:    NewParser(Second | Minute | Hour | Dom | Month | DowOptional),
			spec: "30 0 9 15 6",
			expectedFields: map[string]string{
				"second":       "30",
				"minute":       "0",
				"hour":         "9",
				"day_of_month": "15",
				"month":        "6",
			},
			unexpectedKeys: []string{"day_of_week", "year"},
		},
		{
			name: "5-field with optional seconds left out",
			p:    NewParser(SecondOptional | Minute | Hour | Dom | Month | Dow),
			spec: "0 9 15 6 1",
			expectedFields: map[string]string{
				"minute":       "0",
				"hour":         "9",
				"day_of_month": "15",
				"month":        "6",
				"day_of_week":  "1",
			},
			unexpectedKeys: []string{"second", "year"},
		},
		{
			name: "3-field day, month and optional day of week",
			p:    NewParser(Dom | Month | DowOptional),
			spec: "15 6 1",
			expectedFields: map[string]string{
				"day_of_month": "15",
				"month":        "6",
				"day_of_week":  "1",
			},
			unexpectedKeys: []string{"second", "minute", "hour"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			checkParseFields(t, tc.p, tc.spec, tc.expectedFields, tc.unexpectedKeys)
		})
	}
}

// TestAnalyzeSpec_ParseFieldsWrongCount checks that parseFields names no
// field when spec's field count does not fit the parser. AnalyzeSpec calls
// it only for a spec that parses, so this test calls it directly.
func TestAnalyzeSpec_ParseFieldsWrongCount(t *testing.T) {
	r := &SpecAnalysis{Fields: make(map[string]string)}
	r.parseFields("0 9 *", standardParser)
	if len(r.Fields) != 0 {
		t.Errorf("parseFields(%q) = %v, want no fields", "0 9 *", r.Fields)
	}
}

// checkParseFields checks the Fields that parseFields gives spec, as p
// parses it: each expected value, and none of the unexpected keys.
func checkParseFields(t *testing.T, p Parser, spec string, expected map[string]string, unexpected []string) {
	t.Helper()
	if _, err := p.Parse(spec); err != nil {
		t.Fatalf("Parse(%q): %v", spec, err)
	}
	r := &SpecAnalysis{Fields: make(map[string]string)}
	r.parseFields(spec, p)

	for key, expectedVal := range expected {
		if actualVal, ok := r.Fields[key]; !ok || actualVal != expectedVal {
			t.Errorf("expected field %s=%q, got %q", key, expectedVal, actualVal)
		}
	}

	for _, key := range unexpected {
		if _, ok := r.Fields[key]; ok {
			t.Errorf("unexpected field %q found", key)
		}
	}
}

// TestAnalyzeSpecWithHash_ErrorPaths tests error paths for AnalyzeSpecWithHash.
func TestAnalyzeSpecWithHash_ErrorPaths(t *testing.T) {
	testCases := []struct {
		name      string
		spec      string
		expectErr string
	}{
		{"empty spec", "", "empty"},
		{"invalid spec", "invalid cron", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := AnalyzeSpecWithHash(tc.spec, Minute|Hour|Dom|Month|Dow|Hash, "seed")
			if result.Valid {
				t.Error("expected spec to be invalid")
			}
			if result.Error == nil {
				t.Error("expected error for invalid spec")
			}
			if tc.expectErr != "" && !strings.Contains(result.Error.Error(), tc.expectErr) {
				t.Errorf("expected error containing %q, got: %v", tc.expectErr, result.Error)
			}
		})
	}
}

// TestValidationError_Error tests ValidationError.Error() formatting.
func TestValidationError_Error(t *testing.T) {
	testCases := []struct {
		name     string
		err      *ValidationError
		expected string
	}{
		{
			"with field",
			&ValidationError{Message: "value out of range", Field: "minute", Value: "99"},
			"value out of range in minute: 99",
		},
		{
			"without field",
			&ValidationError{Message: "empty spec string"},
			"empty spec string",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err.Error() != tc.expected {
				t.Errorf("ValidationError.Error() = %q, want %q", tc.err.Error(), tc.expected)
			}
		})
	}
}

// TestLooksLikeYear tests the looksLikeYear function for edge cases.
func TestLooksLikeYear(t *testing.T) {
	tests := []struct {
		field string
		want  bool
	}{
		{"2026", true},
		{"2020-2030", true},
		{"2026,2027", true},
		{"2000/5", true},
		{"*", false},
		{"?", false},
		{"5", false},
		{"0-59", false},
		{"MON", false},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			got := looksLikeYear(tt.field)
			if got != tt.want {
				t.Errorf("looksLikeYear(%q) = %v, want %v", tt.field, got, tt.want)
			}
		})
	}
}

// TestAnalyzeSpecWithHashDomDowWarning tests that AnalyzeSpecWithHash also adds warnings.
func TestAnalyzeSpecWithHashDomDowWarning(t *testing.T) {
	// Test with hash that results in both DOM and DOW restricted
	result := AnalyzeSpecWithHash("H H 15 * FRI", Minute|Hour|Dom|Month|Dow|Hash, "test-job")
	if !result.Valid {
		t.Fatalf("AnalyzeSpecWithHash failed: %v", result.Error)
	}

	if len(result.Warnings) == 0 {
		t.Error("expected warning for DOM+DOW restricted, got none")
	}

	// Test with hash that leaves DOW as wildcard
	result = AnalyzeSpecWithHash("H H 15 * *", Minute|Hour|Dom|Month|Dow|Hash, "test-job")
	if !result.Valid {
		t.Fatalf("AnalyzeSpecWithHash failed: %v", result.Error)
	}

	if len(result.Warnings) > 0 {
		t.Errorf("expected no warning when DOW is *, got: %v", result.Warnings)
	}
}

// TestValidateSpecWith tests validation using a custom ScheduleParser.
func TestValidateSpecWith(t *testing.T) {
	tests := []struct {
		name    string
		spec    string
		parser  ScheduleParser
		wantErr bool
	}{
		{
			name:    "valid with standard parser",
			spec:    "* * * * *",
			parser:  NewParser(Minute | Hour | Dom | Month | Dow | Descriptor),
			wantErr: false,
		},
		{
			name:    "valid with seconds parser",
			spec:    "0 * * * * *",
			parser:  NewParser(Second | Minute | Hour | Dom | Month | Dow),
			wantErr: false,
		},
		{
			name:    "invalid 5-field with seconds parser",
			spec:    "* * * * *",
			parser:  NewParser(Second | Minute | Hour | Dom | Month | Dow),
			wantErr: true,
		},
		{
			name:    "valid descriptor with descriptor-enabled parser",
			spec:    "@hourly",
			parser:  NewParser(Minute | Hour | Dom | Month | Dow | Descriptor),
			wantErr: false,
		},
		{
			name:    "invalid descriptor with descriptor-disabled parser",
			spec:    "@hourly",
			parser:  NewParser(Minute | Hour | Dom | Month | Dow),
			wantErr: true,
		},
		{
			name:    "valid hash expression with hash parser",
			spec:    "H * * * *",
			parser:  NewParser(Minute | Hour | Dom | Month | Dow | Hash).WithHashKey("test"),
			wantErr: false,
		},
		{
			name:    "invalid with standard parser",
			spec:    "invalid",
			parser:  NewParser(Minute | Hour | Dom | Month | Dow | Descriptor),
			wantErr: true,
		},
		{
			name:    "empty spec",
			spec:    "",
			parser:  NewParser(Minute | Hour | Dom | Month | Dow | Descriptor),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateSpecWith(tt.spec, tt.parser)
			if tt.wantErr && err == nil {
				t.Errorf("ValidateSpecWith(%q) expected error, got nil", tt.spec)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("ValidateSpecWith(%q) unexpected error: %v", tt.spec, err)
			}
		})
	}
}

// TestCronValidateSpec tests the Cron.ValidateSpec method.
func TestCronValidateSpec(t *testing.T) {
	tests := []struct {
		name    string
		options []Option
		spec    string
		wantErr bool
	}{
		{
			name:    "default parser accepts 5-field",
			spec:    "* * * * *",
			wantErr: false,
		},
		{
			name:    "default parser accepts descriptor",
			spec:    "@hourly",
			wantErr: false,
		},
		{
			name:    "default parser rejects 6-field",
			spec:    "0 * * * * *",
			wantErr: true,
		},
		{
			name:    "default parser rejects invalid",
			spec:    "invalid",
			wantErr: true,
		},
		{
			name:    "seconds parser accepts 6-field",
			options: []Option{WithSeconds()},
			spec:    "0 * * * * *",
			wantErr: false,
		},
		{
			name:    "seconds parser rejects 5-field",
			options: []Option{WithSeconds()},
			spec:    "* * * * *",
			wantErr: true,
		},
		{
			name:    "second-optional parser accepts 5-field",
			options: []Option{WithSecondOptional()},
			spec:    "* * * * *",
			wantErr: false,
		},
		{
			name:    "second-optional parser accepts 6-field",
			options: []Option{WithSecondOptional()},
			spec:    "30 * * * * *",
			wantErr: false,
		},
		{
			name:    "empty spec is invalid",
			spec:    "",
			wantErr: true,
		},
		{
			name:    "timezone spec is valid",
			spec:    "TZ=UTC 0 9 * * *",
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := New(tt.options...)
			defer c.Stop()

			err := c.ValidateSpec(tt.spec)
			if tt.wantErr && err == nil {
				t.Errorf("Cron.ValidateSpec(%q) expected error, got nil", tt.spec)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("Cron.ValidateSpec(%q) unexpected error: %v", tt.spec, err)
			}
		})
	}
}

// TestValidateSpecWithNilParser tests that ValidateSpecWith returns an error for nil parser.
func TestValidateSpecWithNilParser(t *testing.T) {
	err := ValidateSpecWith("* * * * *", nil)
	if err == nil {
		t.Fatal("expected error for nil parser, got nil")
	}
	if !strings.Contains(err.Error(), "nil") {
		t.Errorf("expected error mentioning nil, got: %v", err)
	}
}

// TestCronValidateSpecNilReceiver tests that Cron.ValidateSpec handles nil receiver.
func TestCronValidateSpecNilReceiver(t *testing.T) {
	var c *Cron
	err := c.ValidateSpec("* * * * *")
	if err == nil {
		t.Fatal("expected error for nil Cron, got nil")
	}
	if !strings.Contains(err.Error(), "nil Cron") {
		t.Errorf("expected error mentioning nil Cron, got: %v", err)
	}
}

// TestCronValidateSpecNilParser tests that Cron.ValidateSpec handles nil parser.
func TestCronValidateSpecNilParser(t *testing.T) {
	c := &Cron{} // non-nil Cron but parser field is zero-value (nil)
	err := c.ValidateSpec("* * * * *")
	if err == nil {
		t.Fatal("expected error for nil parser, got nil")
	}
	if !strings.Contains(err.Error(), "parser is nil") {
		t.Errorf("expected error mentioning parser is nil, got: %v", err)
	}
}

// TestValidateSpecPanicsOnInvalidOptions checks that ValidateSpec and
// AnalyzeSpec panic on options no parser accepts, as NewParser does.
func TestValidateSpecPanicsOnInvalidOptions(t *testing.T) {
	bad := SecondOptional | Minute | Hour | Dom | Month | DowOptional
	for name, call := range map[string]func(){
		"ValidateSpec": func() { _ = ValidateSpec("0 0 * * *", bad) },
		"AnalyzeSpec":  func() { _ = AnalyzeSpec("0 0 * * *", bad) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic on invalid options", name)
				}
			}()
			call()
		})
	}
}

// TestAnalyzeSpecNeverRuns checks the never-runs warning: it fires exactly when
// the description is "never runs", decided from the fields.
func TestAnalyzeSpecNeverRuns(t *testing.T) {
	const never = "never runs - no calendar date matches the day-of-month, day-of-week, month and year fields together"
	const anyKey = ", for any hash key"
	p := NewParser(Minute | Hour | Dom | Month | Dow | YearOptional | Descriptor | Hash | DomL | DomW | DowNth | DowLast).WithHashKey("job")
	tests := []struct {
		spec string
		want string // "" for no warning
	}{
		{"0 0 30 2 *", never},
		{"0 0 31 4,6,9,11 *", never},
		{"0 0 31W 4 *", never},
		{"0 0 1 * MON#2", never},
		{"CRON_TZ=Europe/Berlin 0 0 30 2 *", never},
		{"0 0 29 2 * 2027", never},
		{"H 0 30 2 *", never},
		{"0 0 H(30-31) 2 *", never + anyKey},
		{"0 0 H(29-31) 1 H(1-3) 2028", never + anyKey},
		{"0 0 29 2 *", ""},
		{"0 0 29 2 * 2028", ""},
		{"0 0 H(29-31) 2 *", ""},
		{"0 0 * 2 MON#5", ""},
		{"0 0 1 1 * 2020", ""},
		{"@daily", ""},
		{"@every 1h", ""},
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			r := p.AnalyzeSpec(tt.spec)
			if !r.Valid {
				t.Fatalf("invalid: %v", r.Error)
			}
			got := slices.ContainsFunc(r.Warnings, func(w string) bool { return w == never || w == never+anyKey })
			if got != (tt.want != "") || got && !slices.Contains(r.Warnings, tt.want) || got != (r.Description == neverRuns) {
				t.Errorf("description %q, warnings %q; want %q", r.Description, r.Warnings, tt.want)
			}
		})
	}
}

// TestAnalyzeSpecNoRunAhead checks the warning for a spec with no run within
// the years that Next searches, at a fixed time.
func TestAnalyzeSpecNoRunAhead(t *testing.T) {
	const left = "no run left - it matches no time from now on"
	const keyNever = "never runs - no calendar date matches the day-of-month, day-of-week, month and year fields together, for this hash key"
	later := func(year, n int, unit string) string {
		return fmt.Sprintf("the next run is in %d, after the %d %s that Next searches; raise the limit with WithMaxSearchYears", year, n, unit)
	}
	now := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)
	p := NewParser(Minute | Hour | Dom | Month | Dow | YearOptional | Descriptor | DowNth | Hash).WithHashKey("job")
	if r := p.AnalyzeSpec("0 0 1 1 * 2020"); !slices.Contains(r.Warnings, left) {
		t.Errorf("AnalyzeSpec warnings %q, want %q", r.Warnings, left)
	}
	tests := []struct {
		spec    string
		years   int // WithMaxSearchYears, 0 for the default
		options ParseOption
		from    time.Time // the time to search from, zero for now
		want    string
	}{
		{spec: "0 0 1 1 * 2020", want: left},
		{spec: "0 0 1 1 * 2020-2026", want: left},
		{spec: "0 0 29 2 * 2024,2033", want: left}, // 2033 has no February 29
		{spec: "0 0 1 12 * 2026", want: ""},
		{spec: "0 0 1 1 * 2031", want: ""},
		{spec: "0 0 1 1 * 2020,2032", want: later(2032, 5, "years")},
		{spec: "0 0 1 1 * 2040", want: later(2040, 5, "years")},
		{spec: "0 0 1 1 * 2040", years: 20, want: ""},
		{spec: "0 0 1 1 * 2040", years: 10, want: later(2040, 10, "years")},
		{spec: "0 0 29 2 *", years: 1, want: later(2028, 1, "year")},
		{spec: "0 0 * 2 MON#5", want: later(2044, 5, "years")},
		{spec: "0 0 * 2 MON#5", years: 20, want: ""},
		{spec: "CRON_TZ=Asia/Tokyo 0 0 1 1 * 2026", want: left},
		{spec: "CRON_TZ=America/New_York 30 2 9 3 * 2031", options: DSTSkip, want: left}, // 2:30 is skipped that day
		{spec: "CRON_TZ=America/New_York 30 2 8 3 * 2037", options: DSTSkip, want: left}, // the same, past the search
		{spec: "CRON_TZ=America/New_York 30 2 8 3 * 2037,2038", options: DSTSkip, want: later(2038, 5, "years")},
		{spec: "CRON_TZ=America/New_York 30 2 8-14 3 SUN", options: DSTSkip, want: left},                                  // the change day itself
		{spec: "0 0 29 2 SUN", from: time.Date(2088, time.March, 1, 0, 0, 0, 0, time.UTC), want: later(2128, 5, "years")}, // 2100 is not a leap year
		{spec: "0 0 1 1 * 2026,3000", want: later(3000, 5, "years")},
		{spec: "0 0 29 2 * 2027,2900,2904", want: later(2904, 5, "years")}, // 2900 is not a leap year
		{spec: "CRON_TZ=America/New_York 30 2 8 3 SUN 2030-102029", options: DSTSkip, want: left},
		{spec: "0 0 H(29-31) 2 *", want: keyNever}, // the key picks a day after the 29th
		{spec: "0 0 30 2 *", want: ""},             // never runs: that warning only
		{spec: "0 0 * * *", want: ""},
		{spec: "@every 1h", want: ""},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s/%d", tt.spec, tt.years), func(t *testing.T) {
			q := p
			q.options |= tt.options
			if tt.years > 0 {
				q = q.WithMaxSearchYears(tt.years)
			}
			r := q.AnalyzeSpec(tt.spec)
			if !r.Valid {
				t.Fatalf("invalid: %v", r.Error)
			}
			at := cmp.Or(tt.from, now)
			r.Warnings = nil
			r.NextRun = r.Schedule.Next(at)
			r.checkNoRunAhead(at)
			var want []string
			if tt.want != "" {
				want = []string{tt.want}
			}
			if !slices.Equal(r.Warnings, want) {
				t.Errorf("warnings %q, want %q (next run %v)", r.Warnings, want, r.NextRun)
			}
		})
	}
}

// TestAnalyzeSpecNoRunAheadBounded checks that the search past Next's limit
// stays fast over a wide range of written years, none of which runs.
func TestAnalyzeSpecNoRunAheadBounded(t *testing.T) {
	p := NewParser(Minute | Hour | Dom | Month | Dow | YearOptional | Descriptor | DSTSkip)
	start := time.Now()
	r := p.AnalyzeSpec("CRON_TZ=America/New_York 30 2 8-14 3 SUN 2030-102029")
	if elapsed := time.Since(start); !slices.Contains(r.Warnings, "no run left - it matches no time from now on") || elapsed > time.Second {
		t.Errorf("warnings %q in %v, want no run left within a second", r.Warnings, elapsed)
	}
}

// A cached spec whose zone no longer loads has no description, so the
// no-run-ahead check finds it never runs; without H that is for any key.
func TestAnalyzeSpecCachedZoneGoneNeverRuns(t *testing.T) {
	const spec = "CRON_TZ=Gone/Zone 0 0 30 2 *"
	p := NewParser(Minute | Hour | Dom | Month | Dow | Descriptor).WithCache()
	sch, err := p.Parse("0 0 30 2 *")
	if err != nil {
		t.Fatal(err)
	}
	p.cache.Store(p.cacheKey(spec), cacheEntry{schedule: sch})
	if r := p.AnalyzeSpec(spec); !slices.Equal(r.Warnings, []string{neverRunsWarning}) {
		t.Errorf("warnings %q, want %q", r.Warnings, neverRunsWarning)
	}
}

// TestAnalyzeSpecWrappedHours checks the warning for an hour range that wraps
// past midnight on a restricted day, and that its two schedules run the
// spec's evening runs on its days and its morning runs on the day after.
func TestAnalyzeSpecWrappedHours(t *testing.T) {
	const fri = "hours %s wrap past midnight, but the day applies to each run: %s on Friday, not Saturday"
	const days = "hours %s wrap past midnight, but the day applies to each run: %s on the days the spec gives, not the day after"
	p := NewParser(SecondOptional | Minute | Hour | Dom | Month | Dow | YearOptional | Descriptor | Hash | DowNth).WithHashKey("job")
	tests := []struct {
		spec string
		want string // "" for no warning
	}{
		{"0 22-2/2 * * 5", fmt.Sprintf(fri, "22-2/2", "hours 0 and 2 run") + `. For Friday night into Saturday, use two schedules: "0 22 * * 5" and "0 0,2 * * 6"`},
		{"30 22-2 * * FRI", fmt.Sprintf(fri, "22-2", "hours 0, 1, and 2 run") + `. For Friday night into Saturday, use two schedules: "30 22,23 * * FRI" and "30 0-2 * * 6"`},
		{"0 23-0 * * 6", "hours 23-0 wrap past midnight, but the day applies to each run: hour 0 runs on Saturday, not Sunday" + `. For Saturday night into Sunday, use two schedules: "0 23 * * 6" and "0 0 * * 0"`},
		{"15 0 22-1 * * MON-FRI", fmt.Sprintf(days, "22-1", "hours 0 and 1 run") + `. For each night into the next day, use two schedules: "15 0 22,23 * * MON-FRI" and "15 0 0,1 * * 2-6"`},
		{"0 20-4/4 * * 5,SAT-SUN", fmt.Sprintf(days, "20-4/4", "hours 0 and 4 run") + `. For each night into the next day, use two schedules: "0 20 * * 5,SAT-SUN" and "0 0,4 * * 0,1,6"`},
		{"CRON_TZ=Europe/Berlin 0 22-2/2 * * 5", fmt.Sprintf(fri, "22-2/2", "hours 0 and 2 run") + `. For Friday night into Saturday, use two schedules: "CRON_TZ=Europe/Berlin 0 22 * * 5" and "CRON_TZ=Europe/Berlin 0 0,2 * * 6"`},
		{"0 22-2 13 * *", fmt.Sprintf(days, "22-2", "hours 0, 1, and 2 run")},
		{"0 22-2 13 * 5", fmt.Sprintf(days, "22-2", "hours 0, 1, and 2 run")},
		{"0 22-2 * 12 5", fmt.Sprintf(fri, "22-2", "hours 0, 1, and 2 run")},
		{"0 22-2 * * 5 2027", fmt.Sprintf(fri, "22-2", "hours 0, 1, and 2 run")},
		{"0 8,22-2 * * 5", fmt.Sprintf(fri, "22-2", "hours 0, 1, and 2 run")},
		{"0 22-2 * * FRI#2", fmt.Sprintf(days, "22-2", "hours 0, 1, and 2 run")},
		{"0 22-1,20-3 * * 5", fmt.Sprintf(fri, "22-1 and 20-3", "hours 0, 1, 2, and 3 run")},
		{"0 0,22-2/3 * * 5", fmt.Sprintf(fri, "22-2/3", "hour 1 runs")}, // hour 0 is its own item
		{"0 22-2 * * SUN-SAT/2", fmt.Sprintf(days, "22-2", "hours 0, 1, and 2 run") + `. For each night into the next day, use two schedules: "0 22,23 * * SUN-SAT/2" and "0 0-2 * * 0,1,3,5"`},
		{"0 22-2 * * +5", fmt.Sprintf(fri, "22-2", "hours 0, 1, and 2 run") + `. For Friday night into Saturday, use two schedules: "0 22,23 * * +5" and "0 0-2 * * 6"`},
		{"0 22-2 * * THU", "hours 22-2 wrap past midnight, but the day applies to each run: hours 0, 1, and 2 run on Thursday, not Friday" + `. For Thursday night into Friday, use two schedules: "0 22,23 * * THU" and "0 0-2 * * 5"`},
		{"0 +22-2 * * 5", fmt.Sprintf(fri, "+22-2", "hours 0, 1, and 2 run") + `. For Friday night into Saturday, use two schedules: "0 22,23 * * 5" and "0 0-2 * * 6"`},
		{"0 22-2 * * *", ""},
		{"0 22-2 * * 0-7", ""},
		{"0 22-2 * * 1-7", ""},
		{"0 22-2 1-31 * *", ""},
		{"0 9-17 * * 1-5", ""},
		{"0 22-23 * * 5", ""},
		{"0 20-0/3 * * 5", ""}, // 20 and 23: nothing after midnight
		{"@daily", ""},
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) { checkWrapWarning(t, p, tt.spec, tt.want) })
	}
}

// checkWrapWarning checks that spec gets the wrapped-hours warning want ("" for
// none) and that the schedules it advises run spec's runs.
func checkWrapWarning(t *testing.T, p Parser, spec, want string) {
	t.Helper()
	r := p.AnalyzeSpec(spec)
	if !r.Valid {
		t.Fatalf("invalid: %v", r.Error)
	}
	got := slices.DeleteFunc(slices.Clone(r.Warnings), func(w string) bool { return !strings.HasPrefix(w, "hours ") })
	var wants []string
	if want != "" {
		wants = []string{want}
	}
	if !slices.Equal(got, wants) {
		t.Errorf("warnings %q\nwant %q", got, wants)
	}
	if _, advice, ok := strings.Cut(want, "use two schedules: "); ok {
		checkWrapAdvice(t, p, spec, advice)
	}
}

// checkWrapAdvice checks over 8 weeks that the two schedules in advice
// ("\"a\" and \"b\"") run spec's runs, with each run after midnight moved to
// the next day in spec's zone.
func checkWrapAdvice(t *testing.T, p Parser, spec, advice string) {
	t.Helper()
	from := time.Date(2026, time.March, 2, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 56)
	runs := func(spec string, shift bool) []time.Time {
		sch, err := p.Parse(spec)
		if err != nil {
			t.Fatalf("parse %q: %v", spec, err)
		}
		loc := sch.(*SpecSchedule).Location
		if loc == time.Local {
			loc = time.UTC
		}
		var out []time.Time
		for next := sch.Next(from); next.Before(to); next = sch.Next(next) {
			run := next.In(loc)
			if shift && run.Hour() < 12 {
				run = run.AddDate(0, 0, 1)
			}
			// Both sides keep the runs a day inside the window.
			if run.After(from.AddDate(0, 0, 1)) && run.Before(to.AddDate(0, 0, -1)) {
				out = append(out, run.UTC())
			}
		}
		slices.SortFunc(out, time.Time.Compare)
		return out
	}
	a, b, _ := strings.Cut(strings.Trim(advice, `"`), `" and "`)
	got := append(runs(a, false), runs(b, false)...)
	slices.SortFunc(got, time.Time.Compare)
	if want := runs(spec, true); !slices.EqualFunc(got, want, time.Time.Equal) {
		t.Errorf("advice %s runs %v\nwant %v", advice, got, want)
	}
}

// TestAnalyzeSpecWrappedHoursDowOrDom checks the wrapped-hours warning when
// the two day fields are ORed: a day field that covers its range runs the spec
// every day, and no two schedules are advised for ORed days. A stepped star,
// which StepWildcard counts as unrestricted, ANDs the fields again but still
// selects odd days only, so it gets no advice either.
func TestAnalyzeSpecWrappedHoursDowOrDom(t *testing.T) {
	const days = "hours 22-2 wrap past midnight, but the day applies to each run: hours 0, 1, and 2 run on the days the spec gives, not the day after"
	or := NewParser(Minute | Hour | Dom | Month | Dow | DowOrDom)
	step := NewParser(Minute | Hour | Dom | Month | Dow | DowOrDom | StepWildcard)
	tests := []struct {
		p    Parser
		spec string
		want string
	}{
		{or, "0 22-2 1-31 * 5", ""},
		{or, "0 22-2 13 * 0-6", ""},
		{or, "0 22-2 1-15 * 5", days},
		{or, "0 22-2 * * 5", "hours 22-2 wrap past midnight, but the day applies to each run: hours 0, 1, and 2 run on Friday, not Saturday" + `. For Friday night into Saturday, use two schedules: "0 22,23 * * 5" and "0 0-2 * * 6"`},
		{step, "0 22-2 */2 * FRI", days},
		{step, "0 22-2 1-31 * */2", days}, // the advice would OR the days
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) { checkWrapWarning(t, tt.p, tt.spec, tt.want) })
	}
}
