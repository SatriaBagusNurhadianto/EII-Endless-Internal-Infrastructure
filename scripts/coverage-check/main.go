// Command coverage-check runs `go test ./... -count=1 -coverprofile`, computes
// total coverage, and exits 1 if it is below 80%. Cross-platform, stdlib only.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func main() {
	out, err := exec.Command("go", "test", "./...", "-count=1", "-coverprofile=cover.out").CombinedOutput()
	if err != nil {
		fmt.Fprintln(os.Stderr, string(out))
		os.Exit(1)
	}
	funcs, err := exec.Command("go", "tool", "cover", "-func=cover.out").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, string(funcs))
		os.Exit(1)
	}
	lines := strings.Split(strings.TrimSpace(string(funcs)), "\n")
	if len(lines) == 0 {
		fmt.Fprintln(os.Stderr, "could not parse total coverage")
		os.Exit(1)
	}
	last := strings.Fields(lines[len(lines)-1])
	if len(last) < 3 {
		fmt.Fprintln(os.Stderr, "could not parse total coverage:", last)
		os.Exit(1)
	}
	pct, err := strconv.ParseFloat(strings.TrimSuffix(last[len(last)-1], "%"), 64)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not parse total coverage:", last)
		os.Exit(1)
	}
	fmt.Printf("total coverage: %.1f%%\n", pct)
	if pct < 80.0 {
		fmt.Fprintf(os.Stderr, "coverage %.1f%% < 80%%\n", pct)
		os.Exit(1)
	}
}
