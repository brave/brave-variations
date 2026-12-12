// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"seed-crypto/internal/cli"
	"seed-crypto/internal/kms"
	"seed-crypto/internal/seedcrypto"
)

func main() {
	cli.Main(run)
}

func run(args []string) error {
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	inputPath := fs.String("input", "", "path to input file to sign (required)")
	keysetPath := fs.String("keyset", cli.DefaultKeysetPath, "path to Tink keyset JSON (or ECDSA P-256 PEM)")
	keyID := fs.Int("key_id", -1, "signing key ID (1..3 for mldsa44-ecdsa-p256, 0 for ecdsa-p256)")
	var kmsFlags kms.Flags
	kmsFlags.Register(fs, "AWS KMS key URI if the keyset is KMS-encrypted")
	outputPath := fs.String("output", cli.DefaultOutputPath, "file path to write the signature (- for stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := cli.EnsureNoExtraArgs(fs); err != nil {
		return err
	}
	if *inputPath == "" {
		return errors.New("--input is required")
	}

	masterKey, err := kmsFlags.LoadAEAD()
	if err != nil {
		return err
	}
	handle, err := seedcrypto.ReadPrivateKeysetFile(*keysetPath, masterKey)
	if err != nil {
		return err
	}

	alg, err := seedcrypto.KeysetAlgorithm(handle)
	if err != nil {
		return err
	}

	effectiveKeyID := *keyID
	if effectiveKeyID < 0 {
		if alg == seedcrypto.AlgorithmECDSAP256 {
			effectiveKeyID = seedcrypto.ECDSAP256KeyID
		} else {
			return fmt.Errorf("--key_id (1..%d) is required when signing with %s", seedcrypto.NumPinnedMLDSA44ECDSAP256Keys, alg)
		}
	} else if !seedcrypto.IsValidSigningKeyID(effectiveKeyID) {
		return fmt.Errorf("invalid --key_id %d (expected 0 or 1..%d)", effectiveKeyID, seedcrypto.NumPinnedMLDSA44ECDSAP256Keys)
	}

	data, err := os.ReadFile(*inputPath)
	if err != nil {
		return err
	}

	sig, err := seedcrypto.Sign(handle, data, effectiveKeyID)
	if err != nil {
		return err
	}

	return cli.WriteOutputLine(*outputPath, sig)
}
