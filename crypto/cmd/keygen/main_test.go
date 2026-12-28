// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"os"
	"path/filepath"
	"testing"

	"seed-crypto/internal/seedcrypto"
)

func TestKeygen(t *testing.T) {
	dir := t.TempDir()

	keysetPath := filepath.Join(dir, "keyset.json")
	pubPath := filepath.Join(dir, "pub.json")

	if err := run([]string{"--output_keyset", keysetPath, "--output_public_keyset", pubPath}); err != nil {
		t.Fatalf("run: %v", err)
	}

	// Refuses to overwrite existing keyset without --force.
	if err := run([]string{"--output_keyset", keysetPath}); err == nil {
		t.Fatalf("expected overwrite protection without --force")
	}

	// Succeeds with --force.
	if err := run([]string{"--type", "ecdsa-p256", "--output_keyset", keysetPath, "--force"}); err != nil {
		t.Fatalf("run(--force): %v", err)
	}
	raw, err := os.ReadFile(keysetPath)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := seedcrypto.ReadPrivateKeyset(raw, nil)
	if err != nil {
		t.Fatalf("ReadPrivateKeyset: %v", err)
	}
	alg, err := seedcrypto.KeysetAlgorithm(handle)
	if err != nil || alg != seedcrypto.AlgorithmECDSAP256 {
		t.Fatalf("expected %s, got %q (err=%v)", seedcrypto.AlgorithmECDSAP256, alg, err)
	}

	if err := run([]string{"extra"}); err == nil {
		t.Fatalf("expected error on extra positional argument")
	}
}
