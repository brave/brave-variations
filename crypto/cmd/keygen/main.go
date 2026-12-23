// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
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
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	keyType := fs.String("type", string(seedcrypto.AlgorithmMLDSA44ECDSAP256), "key algorithm: mldsa44-ecdsa-p256 or ecdsa-p256")
	outputKeyset := fs.String("output_keyset", cli.DefaultKeysetPath, "output path for Tink private keyset JSON")
	outputPublicKeyset := fs.String("output_public_keyset", "", "optional output path for Tink public keyset JSON")
	var kmsFlags kms.Flags
	kmsFlags.Register(fs, "optional AWS KMS key URI (aws-kms://arn:...) to encrypt the keyset")
	force := fs.Bool("force", false, "overwrite existing keyset file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := cli.EnsureNoExtraArgs(fs); err != nil {
		return err
	}

	handle, err := seedcrypto.GenerateKeysetHandle(seedcrypto.KeyAlgorithm(*keyType))
	if err != nil {
		return err
	}

	masterKey, err := kmsFlags.LoadAEAD()
	if err != nil {
		return err
	}

	keysetJSON, err := seedcrypto.WriteKeysetJSON(handle, masterKey)
	if err != nil {
		return err
	}
	if err := writeFileExclusive(*outputKeyset, keysetJSON, 0600, *force); err != nil {
		return fmt.Errorf("failed to write keyset to %s: %w", *outputKeyset, err)
	}

	if *outputPublicKeyset != "" {
		pubHandle, err := handle.Public()
		if err != nil {
			return err
		}
		pubJSON, err := seedcrypto.WritePublicKeysetJSON(pubHandle)
		if err != nil {
			return err
		}
		if err := os.WriteFile(*outputPublicKeyset, pubJSON, 0644); err != nil {
			return err
		}
	}
	return nil
}

func writeFileExclusive(path string, data []byte, perm os.FileMode, force bool) error {
	flags := os.O_WRONLY | os.O_CREATE
	if force {
		flags |= os.O_TRUNC
	} else {
		flags |= os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
