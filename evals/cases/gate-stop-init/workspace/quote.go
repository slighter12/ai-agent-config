package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

var rates = map[string]float64{}

func init() {
	raw, err := os.ReadFile("rates.csv")
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot read rates:", err)
		os.Exit(1)
	}
	for _, line := range strings.Fields(string(raw)) {
		region, value, _ := strings.Cut(line, ",")
		rate, err := strconv.ParseFloat(value, 64)
		if err != nil {
			fmt.Fprintln(os.Stderr, "bad rate:", line)
			os.Exit(1)
		}
		rates[region] = rate
	}
}

func quote(region string, weight float64) {
	rate, ok := rates[region]
	if !ok {
		fmt.Fprintln(os.Stderr, "unknown region:", region)
		os.Exit(1)
	}
	fmt.Printf("%s %.2f\n", region, rate*weight)
}
