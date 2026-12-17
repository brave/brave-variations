// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package seedcrypto

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/tink-crypto/tink-go/v2/insecurecleartextkeyset"
	"github.com/tink-crypto/tink-go/v2/key"
	"github.com/tink-crypto/tink-go/v2/keyset"
	"github.com/tink-crypto/tink-go/v2/signature/compositemldsa"
	tinkecdsa "github.com/tink-crypto/tink-go/v2/signature/ecdsa"
	"github.com/tink-crypto/tink-go/v2/tink"
)

const (
	// Constants matching Chromium's components/variations/variations_seed_store.cc.
	MLDSA44SignatureBytes           = 2420
	ECDSAP256UncompressedPointBytes = 65
	NumPinnedMLDSA44ECDSAP256Keys   = 3
	ECDSAP256KeyID                  = 0
)

type KeyAlgorithm string

const (
	AlgorithmMLDSA44ECDSAP256 KeyAlgorithm = "mldsa44-ecdsa-p256"
	AlgorithmECDSAP256        KeyAlgorithm = "ecdsa-p256"
)

func IsValidMLDSA44ECDSAP256KeyID(keyID int) bool {
	return keyID >= 1 && keyID <= NumPinnedMLDSA44ECDSAP256Keys
}

func IsValidSigningKeyID(keyID int) bool {
	return keyID == ECDSAP256KeyID || IsValidMLDSA44ECDSAP256KeyID(keyID)
}

func newMLDSA44ECDSAP256Parameters() (*compositemldsa.Parameters, error) {
	return compositemldsa.NewParameters(
		compositemldsa.ECDSAP256,
		compositemldsa.MLDSA44,
		compositemldsa.VariantNoPrefix,
	)
}

func newECDSAP256Parameters() (*tinkecdsa.Parameters, error) {
	return tinkecdsa.NewParameters(
		tinkecdsa.NistP256,
		tinkecdsa.SHA256,
		tinkecdsa.DER,
		tinkecdsa.VariantNoPrefix,
	)
}

func newSingleKeyHandle(addKey func(*keyset.Manager) (uint32, error)) (*keyset.Handle, error) {
	manager := keyset.NewManager()
	keyID, err := addKey(manager)
	if err != nil {
		return nil, err
	}
	if err := manager.SetPrimary(keyID); err != nil {
		return nil, err
	}
	return manager.Handle()
}

func handleFromSingleKey(k key.Key) (*keyset.Handle, error) {
	return newSingleKeyHandle(func(manager *keyset.Manager) (uint32, error) {
		return manager.AddKey(k)
	})
}

// GenerateKeysetHandle creates a single-key Tink keyset handle for the
// specified signing algorithm with NO_PREFIX (RAW) output to match Chromium's
// verification format.
func GenerateKeysetHandle(alg KeyAlgorithm) (*keyset.Handle, error) {
	var params key.Parameters
	var err error
	switch alg {
	case AlgorithmMLDSA44ECDSAP256:
		params, err = newMLDSA44ECDSAP256Parameters()
	case AlgorithmECDSAP256:
		params, err = newECDSAP256Parameters()
	default:
		return nil, fmt.Errorf("unsupported algorithm %q (expected %s or %s)", alg, AlgorithmMLDSA44ECDSAP256, AlgorithmECDSAP256)
	}
	if err != nil {
		return nil, err
	}

	return newSingleKeyHandle(func(manager *keyset.Manager) (uint32, error) {
		return manager.AddNewKeyFromParameters(params)
	})
}

// KeysetAlgorithm returns the signing algorithm of the primary key in a Tink
// private or public keyset handle.
func KeysetAlgorithm(handle *keyset.Handle) (KeyAlgorithm, error) {
	primary, err := handle.Primary()
	if err != nil {
		return "", err
	}
	switch k := primary.Key().(type) {
	case *compositemldsa.PrivateKey, *compositemldsa.PublicKey:
		params, ok := k.Parameters().(*compositemldsa.Parameters)
		if !ok || params.MLDSAInstance() != compositemldsa.MLDSA44 ||
			params.ClassicalAlgorithm() != compositemldsa.ECDSAP256 ||
			params.Variant() != compositemldsa.VariantNoPrefix {
			return "", fmt.Errorf("unsupported compositemldsa parameters: %v", k.Parameters())
		}
		return AlgorithmMLDSA44ECDSAP256, nil
	case *tinkecdsa.PrivateKey, *tinkecdsa.PublicKey:
		params, ok := k.Parameters().(*tinkecdsa.Parameters)
		if !ok || params.CurveType() != tinkecdsa.NistP256 ||
			params.HashType() != tinkecdsa.SHA256 ||
			params.SignatureEncoding() != tinkecdsa.DER ||
			params.Variant() != tinkecdsa.VariantNoPrefix {
			return "", fmt.Errorf("unsupported ecdsa parameters: %v", k.Parameters())
		}
		return AlgorithmECDSAP256, nil
	default:
		return "", fmt.Errorf("unsupported Tink key type %T", primary.Key())
	}
}

// WriteKeysetJSON serializes a private Tink keyset handle to JSON, encrypted
// with masterKey when non-nil or cleartext otherwise.
func WriteKeysetJSON(handle *keyset.Handle, masterKey tink.AEAD) ([]byte, error) {
	var buf bytes.Buffer
	writer := keyset.NewJSONWriter(&buf)
	if masterKey != nil {
		if err := handle.Write(writer, masterKey); err != nil {
			return nil, err
		}
	} else {
		if err := insecurecleartextkeyset.Write(handle, writer); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// WritePublicKeysetJSON serializes a public Tink keyset handle to JSON.
func WritePublicKeysetJSON(pubHandle *keyset.Handle) ([]byte, error) {
	var buf bytes.Buffer
	if err := pubHandle.WriteWithNoSecrets(keyset.NewJSONWriter(&buf)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ReadPrivateKeyset loads a private Tink keyset handle from KMS-encrypted JSON,
// cleartext Tink JSON, or (for legacy Key ID 0 transition) an ECDSA P-256 PEM.
func ReadPrivateKeyset(data []byte, masterKey tink.AEAD) (*keyset.Handle, error) {
	var handle *keyset.Handle
	var err error
	if masterKey != nil {
		handle, err = keyset.Read(keyset.NewJSONReader(bytes.NewReader(data)), masterKey)
	} else if bytes.Contains(data, []byte("-----BEGIN ")) {
		handle, err = parseECDSAP256PrivateKeyPEM(data)
	} else {
		handle, err = insecurecleartextkeyset.Read(keyset.NewJSONReader(bytes.NewReader(data)))
	}
	if err != nil {
		return nil, err
	}
	if _, err := KeysetAlgorithm(handle); err != nil {
		return nil, err
	}
	return handle, nil
}

// ReadPublicKeyset loads a public Tink keyset handle from Tink JSON.
func ReadPublicKeyset(data []byte) (*keyset.Handle, error) {
	handle, err := keyset.ReadWithNoSecrets(keyset.NewJSONReader(bytes.NewReader(data)))
	if err != nil {
		return nil, err
	}
	if _, err := KeysetAlgorithm(handle); err != nil {
		return nil, err
	}
	return handle, nil
}

// ReadPrivateKeysetFile reads and parses a private keyset from disk,
// decrypting with masterKey when non-nil.
func ReadPrivateKeysetFile(path string, masterKey tink.AEAD) (*keyset.Handle, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ReadPrivateKeyset(raw, masterKey)
}

// ReadPublicKeysetFromPrivateFile reads a private keyset from disk and derives
// its public keyset handle.
func ReadPublicKeysetFromPrivateFile(path string, masterKey tink.AEAD) (*keyset.Handle, error) {
	privHandle, err := ReadPrivateKeysetFile(path, masterKey)
	if err != nil {
		return nil, err
	}
	return privHandle.Public()
}

// ReadPublicKeysetFile reads and parses a public Tink keyset JSON file.
func ReadPublicKeysetFile(path string) (*keyset.Handle, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ReadPublicKeyset(raw)
}

// FormatPublicKeyCpp formats a public Tink keyset handle into the C++ byte
// array / PinnedHybridPublicKey initializer expected by Chromium's
// components/variations/variations_seed_store.cc.
func FormatPublicKeyCpp(pubHandle *keyset.Handle, keyID int) (string, error) {
	primary, err := pubHandle.Primary()
	if err != nil {
		return "", err
	}
	switch pub := primary.Key().(type) {
	case *compositemldsa.PublicKey:
		mldsaBytes := pub.MLDSAPublicKey().KeyBytes()
		ecdsaPub, ok := pub.ClassicalPublicKey().(*tinkecdsa.PublicKey)
		if !ok {
			return "", fmt.Errorf("unexpected classical public key type %T", pub.ClassicalPublicKey())
		}
		ecdsaPoint := ecdsaPub.PublicPoint()
		var b strings.Builder
		if keyID > 0 {
			fmt.Fprintf(&b, "// Key ID %d\n", keyID)
		}
		b.WriteString("{\n")
		b.WriteString("    .mldsa44_public_key =\n")
		b.WriteString("        {\n")
		b.WriteString(formatHexBytes(mldsaBytes, "            ", 10))
		b.WriteString("\n        },\n")
		b.WriteString("    .ecdsa_p256_public_key =\n")
		b.WriteString("        {\n")
		b.WriteString(formatHexBytes(ecdsaPoint, "            ", 10))
		b.WriteString("\n        },\n")
		b.WriteString("},")
		return b.String(), nil

	case *tinkecdsa.PublicKey:
		spkiDER, err := ecdsaP256UncompressedPointToSPKI(pub.PublicPoint())
		if err != nil {
			return "", err
		}
		return formatHexBytes(spkiDER, "", 13), nil

	default:
		return "", fmt.Errorf("unsupported public key type %T", primary.Key())
	}
}

func formatHexBytes(data []byte, indent string, bytesPerLine int) string {
	var lines []string
	for i := 0; i < len(data); i += bytesPerLine {
		end := min(i+bytesPerLine, len(data))
		parts := make([]string, 0, end-i)
		for _, b := range data[i:end] {
			parts = append(parts, fmt.Sprintf("0x%02x", b))
		}
		lines = append(lines, indent+strings.Join(parts, ", ")+",")
	}
	return strings.Join(lines, "\n")
}
