# AWS KMS Signer

Signs arbitrary binary payloads and dumps public keys using AWS KMS.

## Signing (`sign`)

### `ECDSA-P256-SHA256`

Signs `SHA-256(data)` using an AWS KMS `ECC_NIST_P256` key (`ECDSA_SHA_256` with
`MessageType: DIGEST`) and outputs the ASN.1 DER-encoded ECDSA signature.

```bash
pnpm kms_signer sign ECDSA-P256-SHA256 --input <input_file> --ecdsa-p256-key-id <kms_key_id>
```

### `COMPSIG-MLDSA44-ECDSA-P256-SHA256`

Implements the `COMPSIG-MLDSA44-ECDSA-P256-SHA256` composite signature scheme
(matching Tink `COMPOSITE_SIGN_MLDSA_44_ECDSA_P256_TINK_RAW`) using an AWS KMS
`ML_DSA_44` key and an AWS KMS `ECC_NIST_P256` key:

1. Computes `M' = "CompositeAlgorithmSignatures2025" || "COMPSIG-MLDSA44-ECDSA-P256-SHA256" || 0x00 || SHA-256(data)`.
2. Fetches the `ML_DSA_44` public key via `kms:GetPublicKey`, computes the
   64-byte FIPS 204 `ExternalMu` (`μ`) for `M'` with context
   `"COMPSIG-MLDSA44-ECDSA-P256-SHA256"`, and signs it via `kms:Sign`
   (`ML_DSA_SHAKE_256`, `MessageType: EXTERNAL_MU`).
3. Signs `SHA-256(M')` via `kms:Sign` (`ECDSA_SHA_256`, `MessageType: DIGEST`).
4. Outputs `ml_dsa_44_signature (2420 bytes) || der_ecdsa_p256_signature`.

```bash
pnpm kms_signer sign COMPSIG-MLDSA44-ECDSA-P256-SHA256 \
  --input <input_file> \
  --mldsa44-key-id <kms_mldsa44_key_id> \
  --ecdsa-p256-key-id <kms_ecdsa_p256_key_id>
```

## Dumping public keys (`pub`)

Dumps AWS KMS public keys as comma-separated hex bytes:

```bash
pnpm kms_signer pub COMPSIG-MLDSA44-ECDSA-P256-SHA256 \
  --mldsa44-key-id <kms_mldsa44_key_id> \
  --ecdsa-p256-key-id <kms_ecdsa_p256_key_id>
```

## Options

- `-i, --input <file>`: Input file to sign, or `-` for `stdin` (`sign` only).
- `--ecdsa-p256-key-id <kms_key_id>`: AWS KMS `ECC_NIST_P256` key ID, ARN, or alias.
- `--mldsa44-key-id <kms_key_id>`: AWS KMS `ML_DSA_44` key ID, ARN, or alias.
- `-o, --output <file>`: Write output to a file instead of `stdout`.
- `--raw`: Output raw signature bytes instead of base64 (`sign` only).
- `--region <aws_region>`: Override AWS region (defaults to AWS SDK config/env).
- `--endpoint <url>`: Override AWS KMS endpoint URL.

## Required IAM permissions

- `sign ECDSA-P256-SHA256`: `kms:Sign` on the `ECC_NIST_P256` key.
- `sign COMPSIG-MLDSA44-ECDSA-P256-SHA256`: `kms:GetPublicKey` and `kms:Sign` on
  the `ML_DSA_44` key, and `kms:Sign` on the `ECC_NIST_P256` key.
- `pub`: `kms:GetPublicKey` on the specified key(s).
