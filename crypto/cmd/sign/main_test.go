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

func writeTestKeyset(t *testing.T, dir, name string, alg seedcrypto.KeyAlgorithm) string {
	t.Helper()
	handle, err := seedcrypto.GenerateKeysetHandle(alg)
	if err != nil {
		t.Fatalf("GenerateKeysetHandle: %v", err)
	}
	raw, err := seedcrypto.WriteKeysetJSON(handle, nil)
	if err != nil {
		t.Fatalf("WriteKeysetJSON: %v", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSign(t *testing.T) {
	dir := t.TempDir()

	dataPath := filepath.Join(dir, "payload.bin")
	if err := os.WriteFile(dataPath, []byte("sign-payload"), 0644); err != nil {
		t.Fatal(err)
	}

	hybridKeyset := writeTestKeyset(t, dir, "hybrid.json", seedcrypto.AlgorithmMLDSA44ECDSAP256)
	ecdsaKeyset := writeTestKeyset(t, dir, "ecdsa.json", seedcrypto.AlgorithmECDSAP256)

	// Hybrid signing requires explicit --key_id.
	if err := run([]string{"--keyset", hybridKeyset, "--input", dataPath}); err == nil {
		t.Fatalf("expected error when --key_id is omitted for hybrid key")
	}

	hybridSigPath := filepath.Join(dir, "hybrid.sig")
	if err := run([]string{"--keyset", hybridKeyset, "--key_id", "1", "--input", dataPath, "--output", hybridSigPath}); err != nil {
		t.Fatalf("run(hybrid): %v", err)
	}
	sigBytes, err := os.ReadFile(hybridSigPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(strings.TrimSpace(string(sigBytes)), "1:") {
		t.Fatalf("expected 1: prefix, got %q", string(sigBytes))
	}

	// ECDSA P-256 defaults --key_id to 0 when omitted.
	ecdsaSigPath := filepath.Join(dir, "ecdsa.sig")
	if err := run([]string{"--keyset", ecdsaKeyset, "--input", dataPath, "--output", ecdsaSigPath}); err != nil {
		t.Fatalf("run(ecdsa): %v", err)
	}

	if err := run([]string{"--keyset", ecdsaKeyset}); err == nil {
		t.Fatalf("expected error when --input is omitted")
	}
	if err := run([]string{"--keyset", ecdsaKeyset, "--input", dataPath, "extra"}); err == nil {
		t.Fatalf("expected error on extra positional argument")
	}
}
