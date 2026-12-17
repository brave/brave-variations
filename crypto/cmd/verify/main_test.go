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

func TestVerify(t *testing.T) {
	dir := t.TempDir()

	data := []byte("verify-payload")
	dataPath := filepath.Join(dir, "payload.bin")
	if err := os.WriteFile(dataPath, data, 0644); err != nil {
		t.Fatal(err)
	}

	handle, err := seedcrypto.GenerateKeysetHandle(seedcrypto.AlgorithmMLDSA44ECDSAP256)
	if err != nil {
		t.Fatal(err)
	}
	privJSON, err := seedcrypto.WriteKeysetJSON(handle, nil)
	if err != nil {
		t.Fatal(err)
	}
	pubHandle, err := handle.Public()
	if err != nil {
		t.Fatal(err)
	}
	pubJSON, err := seedcrypto.WritePublicKeysetJSON(pubHandle)
	if err != nil {
		t.Fatal(err)
	}

	keysetPath := filepath.Join(dir, "keyset.json")
	pubPath := filepath.Join(dir, "pub.json")
	if err := os.WriteFile(keysetPath, privJSON, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pubPath, pubJSON, 0644); err != nil {
		t.Fatal(err)
	}

	sig, err := seedcrypto.Sign(handle, data, 1)
	if err != nil {
		t.Fatal(err)
	}
	sigPath := filepath.Join(dir, "sig.txt")
	if err := os.WriteFile(sigPath, []byte(sig+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"--public_keyset", pubPath, "--key_id", "1", "--signature_file", sigPath, "--input", dataPath},
		{"--keyset", keysetPath, "--key_id", "1", "--signature", sig, "--input", dataPath},
	} {
		if err := run(args); err != nil {
			t.Fatalf("run(%v): %v", args, err)
		}
	}

	// Mismatched --key_id and invalid flag combinations fail.
	for _, args := range [][]string{
		{"--public_keyset", pubPath, "--key_id", "2", "--signature_file", sigPath, "--input", dataPath},
		{"--public_keyset", pubPath, "--input", dataPath},
		{"--signature_file", sigPath, "--input", dataPath},
		{"--public_keyset", pubPath, "--keyset", keysetPath, "--signature_file", sigPath, "--input", dataPath},
		{"--public_keyset", pubPath, "--signature", sig, "--signature_file", sigPath, "--input", dataPath},
		{"--public_keyset", pubPath, "--signature_file", sigPath},
		{"--public_keyset", pubPath, "--signature_file", sigPath, "--input", dataPath, "extra"},
	} {
		if err := run(args); err == nil {
			t.Fatalf("expected run(%v) to fail", args)
		}
	}
}
