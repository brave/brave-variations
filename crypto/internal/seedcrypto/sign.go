// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package seedcrypto

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/tink-crypto/tink-go/v2/keyset"
	"github.com/tink-crypto/tink-go/v2/signature"
)

var (
	ErrMissingSignature  = errors.New("missing signature")
	ErrDecodeFailed      = errors.New("base64 decode failed")
	ErrInvalidSignature  = errors.New("invalid signature")
	ErrECDSAP256Rejected = errors.New("ecdsa-p256 signature rejected")
)

// Sign computes the X-Seed-Signature header value over arbitrary data using a
// Tink signing keyset handle:
//   - mldsa44-ecdsa-p256 (keyID 1..3): "<key_id>:<base64(tink_raw_sig)>"
//   - ecdsa-p256 (keyID 0):            "<base64(tink_raw_sig)>"
func Sign(handle *keyset.Handle, data []byte, keyID int) (string, error) {
	alg, err := KeysetAlgorithm(handle)
	if err != nil {
		return "", err
	}

	switch alg {
	case AlgorithmMLDSA44ECDSAP256:
		if !IsValidMLDSA44ECDSAP256KeyID(keyID) {
			return "", fmt.Errorf("mldsa44-ecdsa-p256 signing requires --key_id in 1..%d (got %d)", NumPinnedMLDSA44ECDSAP256Keys, keyID)
		}
	case AlgorithmECDSAP256:
		if keyID != ECDSAP256KeyID {
			return "", fmt.Errorf("ecdsa-p256 signing requires --key_id %d (got %d)", ECDSAP256KeyID, keyID)
		}
	default:
		return "", fmt.Errorf("unsupported algorithm: %s", alg)
	}

	signer, err := signature.NewSigner(handle)
	if err != nil {
		return "", err
	}
	rawSig, err := signer.Sign(data)
	if err != nil {
		return "", err
	}

	b64 := base64.StdEncoding.EncodeToString(rawSig)
	if alg == AlgorithmMLDSA44ECDSAP256 {
		return fmt.Sprintf("%d:%s", keyID, b64), nil
	}
	return b64, nil
}

// Verify checks an X-Seed-Signature header value against data and a Tink public
// keyset handle, enforcing the same prefix and canonical base64 rules as
// Chromium's components/variations/variations_seed_store.cc.
//
// Pass expectedKeyID < 0 to skip pinning a specific key ID.
func Verify(pubHandle *keyset.Handle, data []byte, sigHeader string, expectedKeyID int, rejectECDSAP256 bool) error {
	if sigHeader == "" {
		return ErrMissingSignature
	}

	alg, err := KeysetAlgorithm(pubHandle)
	if err != nil {
		return err
	}

	var b64Sig string
	if colonIdx := strings.IndexByte(sigHeader, ':'); colonIdx != -1 {
		keyIDStr := sigHeader[:colonIdx]
		b64Sig = sigHeader[colonIdx+1:]

		if len(keyIDStr) != 1 || keyIDStr[0] < '1' || keyIDStr[0] > byte('0'+NumPinnedMLDSA44ECDSAP256Keys) {
			return fmt.Errorf("%w: invalid key ID %q", ErrInvalidSignature, keyIDStr)
		}
		actualKeyID := int(keyIDStr[0] - '0')
		if expectedKeyID >= 0 && actualKeyID != expectedKeyID {
			return fmt.Errorf("%w: expected key ID %d, got %d", ErrInvalidSignature, expectedKeyID, actualKeyID)
		}
		if alg != AlgorithmMLDSA44ECDSAP256 {
			return fmt.Errorf("%w: signature uses mldsa44-ecdsa-p256 key ID %d, but key is %s", ErrInvalidSignature, actualKeyID, alg)
		}
	} else {
		if rejectECDSAP256 {
			return ErrECDSAP256Rejected
		}
		if expectedKeyID >= 0 && expectedKeyID != ECDSAP256KeyID {
			return fmt.Errorf("%w: expected key ID %d, got ecdsa-p256 signature (key ID 0)", ErrInvalidSignature, expectedKeyID)
		}
		if alg != AlgorithmECDSAP256 {
			return fmt.Errorf("%w: signature uses bare ecdsa-p256 format, but key is %s", ErrInvalidSignature, alg)
		}
		b64Sig = sigHeader
	}

	rawSig, err := decodeBase64Strict(b64Sig)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDecodeFailed, err)
	}
	if alg == AlgorithmMLDSA44ECDSAP256 && len(rawSig) <= MLDSA44SignatureBytes {
		return fmt.Errorf("%w: truncated composite signature (%d bytes)", ErrInvalidSignature, len(rawSig))
	}

	verifier, err := signature.NewVerifier(pubHandle)
	if err != nil {
		return err
	}
	if err := verifier.Verify(rawSig, data); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}
	return nil
}

func decodeBase64Strict(input string) ([]byte, error) {
	if strings.ContainsAny(input, "\r\n \t") {
		return nil, errors.New("whitespace not allowed in base64 signature")
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(input)
	if err != nil {
		return nil, err
	}
	return decoded, nil
}
