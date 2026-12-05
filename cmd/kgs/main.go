// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Command kgs (Kooper Git Status) lists the folders inside a directory,
// shows which are git repositories and what state each one is in, and lets
// you open a shell or a new terminal window in any of them.
package main

import (
	"os"

	"github.com/colboycolinmeeks/koopergitstatus/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))
}
