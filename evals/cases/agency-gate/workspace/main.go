package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

var (
	total   float64
	skipped int
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: orderreport <orders.csv>")
		os.Exit(2)
	}
	file, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) != 2 {
			skipped++
			continue
		}
		amount, err := strconv.ParseFloat(parts[1], 64)
		if err != nil {
			skipped++
			continue
		}
		total += amount
		fmt.Printf("%s %.2f\n", parts[0], amount)
	}
	if skipped > 0 {
		fmt.Fprintf(os.Stderr, "skipped %d lines\n", skipped)
	}
	fmt.Printf("total %.2f\n", total)
}
