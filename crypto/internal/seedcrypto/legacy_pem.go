// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

// Legacy compatibility helpers for Brave's pre-Tink ECDSA P-256 privatekey.pem
// and kPublicKey SPKI format (Key ID 0). This file can be deleted once Key ID 0
// is retired and all signing keys are stored as Tink keysets.

package seedcrypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"

	"github.com/tink-crypto/tink-go/v2/insecuresecretdataaccess"
	"github.com/tink-crypto/tink-go/v2/keyset"
	"github.com/tink-crypto/tink-go/v2/secretdata"
	tinkecdsa "github.com/tink-crypto/tink-go/v2/signature/ecdsa"
)

func parseECDSAP256PrivateKeyPEM(pemData []byte) (*keyset.Handle, error) {
	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, errors.New("failed to decode PEM private key")
	}

	var stdPriv *ecdsa.PrivateKey
	if k, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		stdPriv = k
	} else if kAny, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		ecKey, ok := kAny.(*ecdsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("PKCS#8 PEM contains %T, expected ECDSA P-256 private key", kAny)
		}
		stdPriv = ecKey
	} else {
		return nil, fmt.Errorf("failed to parse ECDSA private key PEM: %w", err)
	}

	if stdPriv.Curve != elliptic.P256() {
		return nil, fmt.Errorf("unsupported ECDSA curve %s (expected P-256)", stdPriv.Curve.Params().Name)
	}

	ecdhPriv, err := stdPriv.ECDH()
	if err != nil {
		return nil, err
	}
	params, err := newECDSAP256Parameters()
	if err != nil {
		return nil, err
	}
	tinkPriv, err := tinkecdsa.NewPrivateKey(
		secretdata.NewBytesFromData(ecdhPriv.Bytes(), insecuresecretdataaccess.Token{}),
		0,
		params,
	)
	if err != nil {
		return nil, err
	}
	return handleFromSingleKey(tinkPriv)
}

func ecdsaP256UncompressedPointToSPKI(point []byte) ([]byte, error) {
	if len(point) != ECDSAP256UncompressedPointBytes || point[0] != 0x04 {
		return nil, fmt.Errorf("invalid P-256 uncompressed point length %d", len(point))
	}
	// Fixed DER SPKI prefix for id-ecPublicKey + prime256v1 (26 bytes) + 65-byte uncompressed point.
	prefix := []byte{
		0x30, 0x59, 0x30, 0x13, 0x06, 0x07, 0x2a, 0x86,
		0x48, 0xce, 0x3d, 0x02, 0x01, 0x06, 0x08, 0x2a,
		0x86, 0x48, 0xce, 0x3d, 0x03, 0x01, 0x07, 0x03,
		0x42, 0x00,
	}
	spki := make([]byte, 0, len(prefix)+len(point))
	spki = append(spki, prefix...)
	spki = append(spki, point...)
	if _, err := x509.ParsePKIXPublicKey(spki); err != nil {
		return nil, err
	}
	return spki, nil
}
