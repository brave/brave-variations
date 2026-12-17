// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
)

const (
	DefaultKeysetPath = "./keyset.json"
	DefaultOutputPath = "-"
)

// Main executes a command's run function with os.Args[1:], exiting cleanly on
// flag.ErrHelp and printing other errors to stderr with exit code 1.
func Main(run func([]string) error) {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func EnsureNoExtraArgs(fs *flag.FlagSet) error {
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	return nil
}

func WriteOutputLine(outputPath, value string) error {
	if outputPath == DefaultOutputPath {
		_, err := fmt.Println(value)
		return err
	}
	return os.WriteFile(outputPath, []byte(value+"\n"), 0644)
}
