// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"seed-crypto/internal/seedcrypto"
)

func TestPubkey(t *testing.T) {
	dir := t.TempDir()

	handle, err := seedcrypto.GenerateKeysetHandle(seedcrypto.AlgorithmMLDSA44ECDSAP256)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := seedcrypto.WriteKeysetJSON(handle, nil)
	if err != nil {
		t.Fatal(err)
	}
	keysetPath := filepath.Join(dir, "keyset.json")
	if err := os.WriteFile(keysetPath, raw, 0600); err != nil {
		t.Fatal(err)
	}

	cppPath := filepath.Join(dir, "pub.cpp")
	if err := run([]string{"--keyset", keysetPath, "--format", "cpp", "--key_id", "1", "--output", cppPath}); err != nil {
		t.Fatalf("run(cpp): %v", err)
	}
	cppOut, err := os.ReadFile(cppPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cppOut), "// Key ID 1") || !strings.Contains(string(cppOut), ".mldsa44_public_key =") {
		t.Fatalf("unexpected cpp output: %s", string(cppOut))
	}

	jsonPath := filepath.Join(dir, "pub.json")
	if err := run([]string{"--keyset", keysetPath, "--format", "tink-json", "--output", jsonPath}); err != nil {
		t.Fatalf("run(tink-json): %v", err)
	}
	jsonOut, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seedcrypto.ReadPublicKeyset(jsonOut); err != nil {
		t.Fatalf("ReadPublicKeyset: %v", err)
	}

	if err := run([]string{"--keyset", keysetPath, "--format", "invalid"}); err == nil {
		t.Fatalf("expected error on invalid --format")
	}
	if err := run([]string{"--keyset", keysetPath, "extra"}); err == nil {
		t.Fatalf("expected error on extra positional argument")
	}
}
