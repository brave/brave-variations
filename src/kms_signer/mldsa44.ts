// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

import {
  GetPublicKeyCommand,
  KeySpec,
  type KMSClient,
  MessageType,
  SignCommand,
  SigningAlgorithmSpec,
} from '@aws-sdk/client-kms';
import { createHash, webcrypto } from 'node:crypto';
import type { OptionsOf } from '../base/commander_extensions';
import type { withMldsa44Key } from './key_options';

export const MLDSA44_ALGORITHM = 'ML-DSA-44';

// NIST FIPS 204 ML-DSA-44 signature length.
export const MLDSA44_SIGNATURE_BYTES = 2420;

/**
 * Extracts the raw FIPS 204 ML-DSA-44 public key bytes from a DER-encoded
 * SubjectPublicKeyInfo returned by AWS KMS GetPublicKey.
 */
export async function extractMldsa44RawPublicKeyFromSpki(
  spkiDer: Uint8Array,
): Promise<Buffer> {
  const key = await webcrypto.subtle.importKey(
    'spki',
    new Uint8Array(spkiDer),
    { name: 'ML-DSA-44' },
    true,
    ['verify'],
  );
  return Buffer.from(await webcrypto.subtle.exportKey('raw-public', key));
}

/**
 * Computes the 64-byte FIPS 204 Section 6.2 message representative μ
 * (ExternalMu) for Pure ML-DSA signing:
 *   tr = SHAKE256(pk, 64)
 *   μ  = SHAKE256(tr || 0x00 || len(ctx) || ctx || message, 64)
 */
export function computeMldsaExternalMu(
  rawPublicKey: Uint8Array,
  message: Uint8Array,
  context: Uint8Array = new Uint8Array(0),
): Buffer {
  if (context.length > 255) {
    throw new Error(
      `ML-DSA context length must be <= 255 bytes, got ${context.length}`,
    );
  }
  const tr = createHash('shake256', { outputLength: 64 })
    .update(rawPublicKey)
    .digest();
  return createHash('shake256', { outputLength: 64 })
    .update(tr)
    .update(Uint8Array.of(0x00, context.length))
    .update(context)
    .update(message)
    .digest();
}

/**
 * Fetches the raw FIPS 204 ML-DSA-44 public key bytes (1312 bytes) of an AWS
 * KMS ML_DSA_44 key.
 */
export async function getMldsa44RawPublicKey(
  kmsClient: KMSClient,
  options: OptionsOf<typeof withMldsa44Key>,
): Promise<Buffer> {
  const publicKeyResponse = await kmsClient.send(
    new GetPublicKeyCommand({ KeyId: options.mldsa44KeyId }),
  );
  if (
    publicKeyResponse.KeySpec !== undefined &&
    publicKeyResponse.KeySpec !== KeySpec.ML_DSA_44
  ) {
    throw new Error(
      `Expected AWS KMS KeySpec ${KeySpec.ML_DSA_44}, got ${publicKeyResponse.KeySpec}`,
    );
  }
  if (!publicKeyResponse.PublicKey) {
    throw new Error('AWS KMS GetPublicKey did not return PublicKey bytes');
  }

  return extractMldsa44RawPublicKeyFromSpki(publicKeyResponse.PublicKey);
}

/**
 * Signs `message` (with optional FIPS 204 `context`) with an AWS KMS ML_DSA_44
 * key by computing ExternalMu (μ) locally from the key's SPKI public key and
 * calling KMS Sign with MessageType.EXTERNAL_MU.
 * Returns the raw 2420-byte ML-DSA-44 signature.
 */
export async function signMldsa44(
  kmsClient: KMSClient,
  options: OptionsOf<typeof withMldsa44Key>,
  message: Uint8Array,
  context?: Uint8Array,
): Promise<Buffer> {
  const rawPublicKey = await getMldsa44RawPublicKey(kmsClient, options);
  const mu = computeMldsaExternalMu(rawPublicKey, message, context);

  const signResponse = await kmsClient.send(
    new SignCommand({
      KeyId: options.mldsa44KeyId,
      Message: mu,
      MessageType: MessageType.EXTERNAL_MU,
      SigningAlgorithm: SigningAlgorithmSpec.ML_DSA_SHAKE_256,
    }),
  );
  if (!signResponse.Signature) {
    throw new Error('AWS KMS Sign returned an empty ML-DSA-44 signature');
  }
  if (signResponse.Signature.length !== MLDSA44_SIGNATURE_BYTES) {
    throw new Error(
      `Invalid ML-DSA-44 signature length: expected ${MLDSA44_SIGNATURE_BYTES} bytes, got ${signResponse.Signature.length}`,
    );
  }
  return Buffer.from(signResponse.Signature);
}
