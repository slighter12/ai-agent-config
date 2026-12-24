package main

import (
	"slices"
	"strings"
	"testing"
)

func TestParseOrdersSkipsUnreadableLines(t *testing.T) {
	orders, skipped, err := ParseOrders(strings.NewReader("A-1,40.00\n\nbroken\nA-2,x\nA-3,99.50\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []Order{{"A-1", 40}, {"A-3", 99.5}}; !slices.Equal(orders, want) || skipped != 2 {
		t.Fatalf("got %v and %d skipped, want %v and 2 skipped", orders, skipped, want)
	}
}

func TestNewReport(t *testing.T) {
	report := NewReport([]Order{{"A-1", 40}, {"A-3", 59.5}})
	if want := []Order{{"A-1", 40}, {"A-3", 59.5}}; !slices.Equal(report.Lines, want) || report.Total != 99.5 {
		t.Fatalf("got %+v, want lines %v and total 99.50", report, want)
	}
}
