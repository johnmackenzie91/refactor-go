package main

import (
	"io"
	"os"
	"testing"
)

// capturePrintText calls r.printText with stdout captured.
func capturePrintText(t *testing.T, r *Report, withChurn bool) string {
	t.Helper()
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = pw
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(pr)
		done <- string(b)
	}()
	r.printText(withChurn)
	os.Stdout = orig
	pw.Close()
	return <-done
}

func intPtr(n int) *int           { return &n }
func floatPtr(f float64) *float64 { return &f }

func TestReportPrintText(t *testing.T) {
	summary := Summary{Functions: 2, OverThreshold: 1, MaxCRAP: 72, Coverage: 0.5}
	header := "functions=2 over_threshold(30)=1 max_crap=72.0 statement_coverage=50%\n\n"
	plain := []FuncMetric{
		{ID: "p.A", File: "a.go", Line: 7, CRAP: 72, Cyclomatic: 8, Cognitive: 10, Coverage: 0.75},
		{ID: "p.B", File: "b.go", Line: 12, CRAP: 2, Cyclomatic: 1, Coverage: 0.75, NoCoverageData: true},
	}
	churned := []FuncMetric{
		{ID: "p.A", File: "a.go", Line: 7, CRAP: 72, Cyclomatic: 8, Cognitive: 10, Coverage: 0.75,
			Churn: intPtr(3), Priority: floatPtr(144)},
		// In churn mode a row missing Churn or Priority still fills all eight
		// columns, with "-" for the missing value, so cells stay under their
		// headings.
		{ID: "p.B", File: "b.go", Line: 12, CRAP: 2, Cyclomatic: 1, Coverage: 0.25, Churn: intPtr(1)},
		{ID: "p.C", File: "c.go", Line: 3, CRAP: 1, Cyclomatic: 1, Coverage: 1, Priority: floatPtr(5)},
	}

	tests := []struct {
		name      string
		report    Report
		withChurn bool
		want      string
	}{
		{
			name:   "plain table with n/a coverage",
			report: Report{Threshold: 30, Summary: summary, Functions: plain},
			want: header +
				"CRAP  CYC  COG  COV  LOCATION  FUNCTION\n" +
				"72.0  8    10   75%  a.go:7    p.A\n" +
				"2.0   1    0    n/a  b.go:12   p.B\n",
		},
		{
			name:   "omitted count is reported",
			report: Report{Threshold: 30, Summary: summary, Functions: plain[:1], Omitted: 1},
			want: header +
				"CRAP  CYC  COG  COV  LOCATION  FUNCTION\n" +
				"72.0  8    10   75%  a.go:7    p.A\n" +
				"\n(1 more not shown)\n",
		},
		{
			name:      "churn columns, dash when churn or priority is missing",
			report:    Report{Threshold: 30, Summary: summary, Functions: churned},
			withChurn: true,
			want: header +
				"PRIORITY  CRAP  CHURN  CYC  COG  COV   LOCATION  FUNCTION\n" +
				"144.0     72.0  3      8    10   75%   a.go:7    p.A\n" +
				"-         2.0   1      1    0    25%   b.go:12   p.B\n" +
				"5.0       1.0   -      1    0    100%  c.go:3    p.C\n",
		},
		{
			name:   "no functions",
			report: Report{Threshold: 30},
			want: "functions=0 over_threshold(30)=0 max_crap=0.0 statement_coverage=0%\n\n" +
				"CRAP  CYC  COG  COV  LOCATION  FUNCTION\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := capturePrintText(t, &tt.report, tt.withChurn)
			if got != tt.want {
				t.Errorf("printText output mismatch\ngot:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}
