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
import type { withEcdsaP256Key } from './key_options';

export const ECDSA_P256_SHA256_ALGORITHM = 'ECDSA-P256-SHA256';

/**
 * Extracts the 65-byte uncompressed X9.62 P-256 point (0x04 || X || Y) from a
 * DER-encoded SubjectPublicKeyInfo.
 */
export async function extractEcdsaP256UncompressedPointFromSpki(
  spkiDer: Uint8Array,
): Promise<Buffer> {
  const key = await webcrypto.subtle.importKey(
    'spki',
    new Uint8Array(spkiDer),
    { name: 'ECDSA', namedCurve: 'P-256' },
    true,
    ['verify'],
  );
  return Buffer.from(await webcrypto.subtle.exportKey('raw', key));
}

/**
 * Fetches the DER-encoded SubjectPublicKeyInfo (91 bytes) of an AWS KMS
 * ECC_NIST_P256 key.
 */
export async function getEcdsaP256SpkiPublicKey(
  kmsClient: KMSClient,
  options: OptionsOf<typeof withEcdsaP256Key>,
): Promise<Buffer> {
  const response = await kmsClient.send(
    new GetPublicKeyCommand({ KeyId: options.ecdsaP256KeyId }),
  );
  if (
    response.KeySpec !== undefined &&
    response.KeySpec !== KeySpec.ECC_NIST_P256
  ) {
    throw new Error(
      `Expected AWS KMS KeySpec ${KeySpec.ECC_NIST_P256}, got ${response.KeySpec}`,
    );
  }
  if (!response.PublicKey) {
    throw new Error('AWS KMS GetPublicKey did not return PublicKey bytes');
  }
  // Validate that the SPKI is a valid P-256 key.
  await extractEcdsaP256UncompressedPointFromSpki(response.PublicKey);
  return Buffer.from(response.PublicKey);
}

/**
 * Fetches the 65-byte uncompressed X9.62 P-256 public key point (0x04 || X || Y)
 * of an AWS KMS ECC_NIST_P256 key.
 */
export async function getEcdsaP256UncompressedPoint(
  kmsClient: KMSClient,
  options: OptionsOf<typeof withEcdsaP256Key>,
): Promise<Buffer> {
  const spki = await getEcdsaP256SpkiPublicKey(kmsClient, options);
  return extractEcdsaP256UncompressedPointFromSpki(spki);
}

/**
 * Signs `data` with ECDSA-P256-SHA256 via AWS KMS using MessageType.DIGEST
 * (so payloads larger than KMS's 4096-byte RAW limit are supported natively).
 * Returns the ASN.1 DER-encoded ECDSA signature.
 */
export async function signEcdsaP256Sha256(
  kmsClient: KMSClient,
  options: OptionsOf<typeof withEcdsaP256Key>,
  data: Uint8Array,
): Promise<Buffer> {
  const digest = createHash('sha256').update(data).digest();
  const response = await kmsClient.send(
    new SignCommand({
      KeyId: options.ecdsaP256KeyId,
      Message: digest,
      MessageType: MessageType.DIGEST,
      SigningAlgorithm: SigningAlgorithmSpec.ECDSA_SHA_256,
    }),
  );
  if (!response.Signature || response.Signature.length === 0) {
    throw new Error(
      'AWS KMS Sign returned an empty ECDSA-P256-SHA256 signature',
    );
  }
  return Buffer.from(response.Signature);
}
