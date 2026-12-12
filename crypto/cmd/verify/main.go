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
	"strings"

	"github.com/tink-crypto/tink-go/v2/keyset"
	"seed-crypto/internal/cli"
	"seed-crypto/internal/kms"
	"seed-crypto/internal/seedcrypto"
)

func main() {
	cli.Main(run)
}

func run(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	inputPath := fs.String("input", "", "path to input file to verify (required)")
	sigFlag := fs.String("signature", "", "X-Seed-Signature header value")
	sigFile := fs.String("signature_file", "", "file containing X-Seed-Signature header value")
	publicKeyPath := fs.String("public_keyset", "", "path to Tink public keyset JSON")
	keysetPath := fs.String("keyset", "", "path to Tink private keyset JSON (derives public key)")
	var kmsFlags kms.Flags
	kmsFlags.Register(fs, "AWS KMS key URI if --keyset is KMS-encrypted")
	expectedKeyID := fs.Int("key_id", -1, "optional expected key ID (0 or 1..3)")
	rejectECDSAP256 := fs.Bool("reject_ecdsa_p256", false, "reject ECDSA P-256 (Key ID 0) signatures")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := cli.EnsureNoExtraArgs(fs); err != nil {
		return err
	}
	if *inputPath == "" {
		return errors.New("--input is required")
	}

	sigHeader, err := readSignatureHeader(*sigFlag, *sigFile)
	if err != nil {
		return err
	}

	if (*publicKeyPath == "") == (*keysetPath == "") {
		return errors.New("specify exactly one of --public_keyset or --keyset")
	}

	var pubHandle *keyset.Handle
	if *publicKeyPath != "" {
		pubHandle, err = seedcrypto.ReadPublicKeysetFile(*publicKeyPath)
	} else {
		masterKey, aeadErr := kmsFlags.LoadAEAD()
		if aeadErr != nil {
			return aeadErr
		}
		pubHandle, err = seedcrypto.ReadPublicKeysetFromPrivateFile(*keysetPath, masterKey)
	}
	if err != nil {
		return err
	}

	data, err := os.ReadFile(*inputPath)
	if err != nil {
		return err
	}

	if err := seedcrypto.Verify(pubHandle, data, sigHeader, *expectedKeyID, *rejectECDSAP256); err != nil {
		return err
	}
	fmt.Println("Signature is valid")
	return nil
}

func readSignatureHeader(sigFlag, sigFile string) (string, error) {
	if (sigFlag == "") == (sigFile == "") {
		return "", errors.New("specify exactly one of --signature or --signature_file")
	}
	if sigFile == "" {
		return strings.TrimSpace(sigFlag), nil
	}
	raw, err := os.ReadFile(sigFile)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}
