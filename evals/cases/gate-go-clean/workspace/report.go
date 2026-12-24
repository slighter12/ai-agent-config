package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Order is one line of the input.
type Order struct {
	ID     string
	Amount float64
}

// Report is what the command prints.
type Report struct {
	Lines []Order
	Total float64
}

// ParseOrders reads "id,amount" lines and counts the lines it cannot read.
func ParseOrders(input io.Reader) (orders []Order, skipped int, err error) {
	scanner := bufio.NewScanner(input)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		id, value, found := strings.Cut(line, ",")
		amount, parseErr := strconv.ParseFloat(value, 64)
		if !found || parseErr != nil {
			skipped++
			continue
		}
		orders = append(orders, Order{ID: id, Amount: amount})
	}
	return orders, skipped, scanner.Err()
}

// NewReport computes the report for the orders.
func NewReport(orders []Order) Report {
	var report Report
	for _, order := range orders {
		report.Lines = append(report.Lines, order)
		report.Total += order.Amount
	}
	return report
}

// Write prints the report.
func (r Report) Write(output io.Writer) error {
	for _, line := range r.Lines {
		if _, err := fmt.Fprintf(output, "%s %.2f\n", line.ID, line.Amount); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(output, "total %.2f\n", r.Total)
	return err
}
