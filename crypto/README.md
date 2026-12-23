# Seed Signing Tools (`crypto/`)

Go CLI tools powered by Google's [Tink](https://github.com/tink-crypto/tink-go) (`tink-go/v2` + `tink-go-awskms/v3`) for generating keys, signing arbitrary data (such as `seed.bin`), and verifying signatures using Chromium's composite **ML-DSA-44 + ECDSA P-256** (`COMPOSITE_SIGN_MLDSA_44_ECDSA_P256_TINK_RAW`, Key IDs `1..3`) and **ECDSA P-256** (Key ID `0`) schemes.

Run commands from the `crypto/` directory (`cd crypto`).

## Commands

### `cmd/keygen`

Generates a Tink signing keyset (`mldsa44-ecdsa-p256` by default, or `--type ecdsa-p256`), optionally saving the Tink public keyset JSON (`--output_public_keyset`):

```bash
# Cleartext keyset JSON (local / vault-managed)
go run ./cmd/keygen --output_keyset ./keyset_k1.json --output_public_keyset ./keyset_k1.pub.json

# AWS KMS envelope-encrypted Tink keyset JSON
go run ./cmd/keygen \
  --kms_key_uri "aws-kms://arn:aws:kms:us-west-2:123456789012:key/..." \
  --output_keyset ./keyset_k1.enc.json \
  --output_public_keyset ./keyset_k1.pub.json
```

### `cmd/sign`

Signs an input file and outputs the `X-Seed-Signature` header value (`<key_id>:<base64>` for `mldsa44-ecdsa-p256`, or bare `<base64>` for `ecdsa-p256`):

```bash
# Composite ML-DSA-44 + ECDSA P-256 (Key ID 1..3)
go run ./cmd/sign --keyset ./keyset_k1.enc.json \
  --kms_key_uri "aws-kms://arn:aws:kms:us-west-2:123456789012:key/..." \
  --key_id 1 --input ../seed.bin

# ECDSA P-256 (Key ID 0; accepts either Tink JSON or legacy privatekey.pem)
go run ./cmd/sign --keyset ./privatekey.pem --key_id 0 --input ../seed.bin
```

### `cmd/verify`

Verifies an `X-Seed-Signature` value against an input file and a Tink public keyset JSON (`--public_keyset`) or private keyset (`--keyset`):

```bash
go run ./cmd/verify --public_keyset ./keyset_k1.pub.json --key_id 1 --signature "<sig>" --input ../seed.bin
```

### `cmd/pubkey`

Exports the public key from a Tink private keyset as standard Tink public keyset JSON (`--format tink-json`, default) or C++ bytes for `variations_seed_store.cc` (`--format cpp`):

```bash
go run ./cmd/pubkey --keyset ./keyset_k1.enc.json \
  --kms_key_uri "aws-kms://arn:aws:kms:us-west-2:123456789012:key/..." \
  --format cpp --key_id 1
```

## Legacy Tool (`crypto_util.go`)

`crypto_util.go` is a standalone, stdlib-only ECDSA P-256 (Key ID `0`) tool retained for backward compatibility with the existing CI pipeline until it migrates to `cmd/sign`. Run it from the repository root (reads `./privatekey.pem` and `./seed.bin`):

```bash
go run crypto/crypto_util.go keygen
go run crypto/crypto_util.go sign
```

For new keys and hybrid PQ signing, use the `cmd/*` tools above.

## Tests

```bash
cd crypto && go test -v ./...
```
