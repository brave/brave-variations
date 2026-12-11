// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

import type { KMSClient } from '@aws-sdk/client-kms';
import { createHash } from 'node:crypto';
import type { OptionsOf } from '../base/commander_extensions';
import {
  getEcdsaP256UncompressedPoint,
  signEcdsaP256Sha256,
} from './ecdsa_p256_sha256';
import type { withCompositeMldsa44EcdsaP256Keys } from './key_options';
import { getMldsa44RawPublicKey, signMldsa44 } from './mldsa44';

export const COMPSIG_MLDSA44_ECDSA_P256_SHA256_ALGORITHM =
  'COMPSIG-MLDSA44-ECDSA-P256-SHA256';

// Composite signature domain prefix and algorithm label per
// draft-ietf-lamps-pq-composite-sigs / Tink
// COMPOSITE_SIGN_MLDSA_44_ECDSA_P256_TINK_RAW.
export const COMPOSITE_SIGNATURE_PREFIX = 'CompositeAlgorithmSignatures2025';
export const COMPOSITE_SIGNATURE_LABEL =
  COMPSIG_MLDSA44_ECDSA_P256_SHA256_ALGORITHM;

const COMPOSITE_SIGNATURE_PREFIX_BYTES = Buffer.from(
  COMPOSITE_SIGNATURE_PREFIX,
  'ascii',
);
const COMPOSITE_SIGNATURE_LABEL_BYTES = Buffer.from(
  COMPOSITE_SIGNATURE_LABEL,
  'ascii',
);

export interface CompositeMldsa44EcdsaP256PublicKey {
  mldsa44PublicKey: Buffer;
  ecdsaP256PublicKey: Buffer;
}

/**
 * Fetches both component public keys for COMPSIG-MLDSA44-ECDSA-P256-SHA256:
 * - `mldsa44PublicKey`: raw FIPS 204 ML-DSA-44 public key (1312 bytes)
 * - `ecdsaP256PublicKey`: uncompressed X9.62 P-256 point (65 bytes)
 */
export async function getCompositeMldsa44EcdsaP256PublicKey(
  kmsClient: KMSClient,
  options: OptionsOf<typeof withCompositeMldsa44EcdsaP256Keys>,
): Promise<CompositeMldsa44EcdsaP256PublicKey> {
  const [mldsa44PublicKey, ecdsaP256PublicKey] = await Promise.all([
    getMldsa44RawPublicKey(kmsClient, options),
    getEcdsaP256UncompressedPoint(kmsClient, options),
  ]);
  return { mldsa44PublicKey, ecdsaP256PublicKey };
}

/**
 * Constructs M' for COMPSIG-MLDSA44-ECDSA-P256-SHA256 with empty composite
 * context:
 *   M' = "CompositeAlgorithmSignatures2025" ||
 *        "COMPSIG-MLDSA44-ECDSA-P256-SHA256" || 0x00 || SHA256(data)
 */
export function buildCompositeMessage(data: Uint8Array): Buffer {
  const dataHash = createHash('sha256').update(data).digest();
  return Buffer.concat([
    COMPOSITE_SIGNATURE_PREFIX_BYTES,
    COMPOSITE_SIGNATURE_LABEL_BYTES,
    Buffer.from([0x00]),
    dataHash,
  ]);
}

/**
 * Signs `data` with COMPSIG-MLDSA44-ECDSA-P256-SHA256 (matching Tink's
 * COMPOSITE_SIGN_MLDSA_44_ECDSA_P256_TINK_RAW profile) using an AWS KMS
 * ML_DSA_44 key and an AWS KMS ECC_NIST_P256 key.
 * Returns raw signature bytes: ML-DSA-44 signature (2420 bytes) || DER ECDSA
 * P-256 signature.
 */
export async function signCompositeMldsa44EcdsaP256Sha256(
  kmsClient: KMSClient,
  options: OptionsOf<typeof withCompositeMldsa44EcdsaP256Keys>,
  data: Uint8Array,
): Promise<Buffer> {
  const compositeMessage = buildCompositeMessage(data);

  const [mldsa44Signature, ecdsaP256Signature] = await Promise.all([
    signMldsa44(
      kmsClient,
      options,
      compositeMessage,
      COMPOSITE_SIGNATURE_LABEL_BYTES,
    ),
    signEcdsaP256Sha256(kmsClient, options, compositeMessage),
  ]);

  return Buffer.concat([mldsa44Signature, ecdsaP256Signature]);
}
