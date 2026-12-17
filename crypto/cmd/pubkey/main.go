// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"flag"
	"fmt"
	"strings"

	"seed-crypto/internal/cli"
	"seed-crypto/internal/kms"
	"seed-crypto/internal/seedcrypto"
)

func main() {
	cli.Main(run)
}

func run(args []string) error {
	fs := flag.NewFlagSet("pubkey", flag.ContinueOnError)
	keysetPath := fs.String("keyset", cli.DefaultKeysetPath, "path to Tink keyset JSON (or ECDSA P-256 PEM)")
	var kmsFlags kms.Flags
	kmsFlags.Register(fs, "AWS KMS key URI if the keyset is KMS-encrypted")
	keyID := fs.Int("key_id", 0, "optional mldsa44-ecdsa-p256 key ID (1..3) for C++ header comment")
	format := fs.String("format", "tink-json", "output format: tink-json or cpp")
	outputPath := fs.String("output", cli.DefaultOutputPath, "file path to write the public key (- for stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := cli.EnsureNoExtraArgs(fs); err != nil {
		return err
	}

	masterKey, err := kmsFlags.LoadAEAD()
	if err != nil {
		return err
	}
	pubHandle, err := seedcrypto.ReadPublicKeysetFromPrivateFile(*keysetPath, masterKey)
	if err != nil {
		return err
	}

	var out string
	switch *format {
	case "cpp":
		out, err = seedcrypto.FormatPublicKeyCpp(pubHandle, *keyID)
		if err != nil {
			return err
		}
	case "tink-json":
		jsonBytes, err := seedcrypto.WritePublicKeysetJSON(pubHandle)
		if err != nil {
			return err
		}
		out = strings.TrimSpace(string(jsonBytes))
	default:
		return fmt.Errorf("invalid --format %q (expected cpp or tink-json)", *format)
	}

	return cli.WriteOutputLine(*outputPath, out)
}
