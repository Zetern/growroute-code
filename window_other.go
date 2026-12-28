//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func claimSingleInstance() bool { return true }

func openWindow(string, string) error {
	return errors.New("the window only exists on Windows; use -serve :PORT here")
}

func openBrowser(url string) error { return exec.Command("xdg-open", url).Start() }

func showError(text string) { fmt.Fprintln(os.Stderr, text) }
