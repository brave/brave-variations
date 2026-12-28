// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package cmd_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBinariesEndToEnd(t *testing.T) {
	binDir := t.TempDir()
	workDir := t.TempDir()

	build := exec.Command("go", "build", "-o", binDir+string(os.PathSeparator), "./keygen", "./sign", "./verify", "./pubkey")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}

	bin := func(name string) string {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		return filepath.Join(binDir, name)
	}
	runBin := func(name string, args ...string) {
		t.Helper()
		c := exec.Command(bin(name), args...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%s %v failed: %v\n%s", name, args, err, out)
		}
	}

	dataPath := filepath.Join(workDir, "payload.bin")
	if err := os.WriteFile(dataPath, []byte("e2e-payload"), 0644); err != nil {
		t.Fatal(err)
	}

	keysetPath := filepath.Join(workDir, "keyset.json")
	pubJSONPath := filepath.Join(workDir, "pub.json")
	pubCppPath := filepath.Join(workDir, "pub.cpp")
	sigPath := filepath.Join(workDir, "sig.txt")

	runBin("keygen", "--output_keyset", keysetPath, "--output_public_keyset", pubJSONPath)
	runBin("pubkey", "--keyset", keysetPath, "--format", "cpp", "--key_id", "1", "--output", pubCppPath)
	runBin("sign", "--keyset", keysetPath, "--key_id", "1", "--input", dataPath, "--output", sigPath)
	runBin("verify", "--public_keyset", pubJSONPath, "--key_id", "1", "--signature_file", sigPath, "--input", dataPath)
	runBin("verify", "--keyset", keysetPath, "--key_id", "1", "--signature_file", sigPath, "--input", dataPath)

	// --output - writes to stdout without creating a "-" file.
	stdoutCmd := exec.Command(bin("sign"), "--keyset", keysetPath, "--key_id", "1", "--input", dataPath, "--output", "-")
	stdoutCmd.Dir = workDir
	stdoutSig, err := stdoutCmd.Output()
	if err != nil {
		t.Fatalf("sign --output - failed: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(string(stdoutSig)), "1:") {
		t.Fatalf("expected 1: signature on stdout, got %q", string(stdoutSig))
	}
	if _, err := os.Stat(filepath.Join(workDir, "-")); !os.IsNotExist(err) {
		t.Fatalf("sign --output - unexpectedly created file %q", filepath.Join(workDir, "-"))
	}

	// --help exits 0 cleanly.
	runBin("sign", "--help")

	// Mismatched key_id exits non-zero.
	bad := exec.Command(bin("verify"), "--public_keyset", pubJSONPath, "--key_id", "2", "--signature_file", sigPath, "--input", dataPath)
	if err := bad.Run(); err == nil {
		t.Fatalf("expected verify with wrong key_id to exit non-zero")
	}
}
