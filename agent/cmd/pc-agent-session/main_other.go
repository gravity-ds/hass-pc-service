//go:build !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "pc-agent-session is only used on Windows")
	os.Exit(1)
}
