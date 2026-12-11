// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

import {
  KeySpec,
  KMSClient,
  MessageType,
  SignCommand,
  SigningAlgorithmSpec,
} from '@aws-sdk/client-kms';
import assert from 'node:assert';
import {
  createHash,
  generateKeyPairSync,
  sign as nodeSign,
  verify as nodeVerify,
} from 'node:crypto';
import { describe, it, mock } from 'node:test';
import {
  extractEcdsaP256UncompressedPointFromSpki,
  getEcdsaP256SpkiPublicKey,
  getEcdsaP256UncompressedPoint,
  signEcdsaP256Sha256,
} from './ecdsa_p256_sha256';

function createMockKmsClient(send: (command: any) => Promise<any>): KMSClient {
  const client = new KMSClient({});
  mock.method(client, 'send', send);
  return client;
}

describe('ecdsa_p256_sha256', () => {
  it('signs arbitrary payloads (including > 4KB) using DIGEST and verifies with Node crypto', async () => {
    const { publicKey, privateKey } = generateKeyPairSync('ec', {
      namedCurve: 'prime256v1',
    });
    const data = Buffer.alloc(64 * 1024, 0xab);
    const keyId = 'arn:aws:kms:us-west-2:123456789012:key/ecdsa-test-key';

    let callCount = 0;
    const client = createMockKmsClient((command: SignCommand) => {
      callCount++;
      assert.strictEqual(command.input.KeyId, keyId);
      assert.strictEqual(
        command.input.SigningAlgorithm,
        SigningAlgorithmSpec.ECDSA_SHA_256,
      );
      assert.strictEqual(command.input.MessageType, MessageType.DIGEST);
      assert.ok(command.input.Message);
      assert.deepStrictEqual(
        Buffer.from(command.input.Message),
        createHash('sha256').update(data).digest(),
      );
      return Promise.resolve({
        $metadata: {},
        KeyId: keyId,
        SigningAlgorithm: SigningAlgorithmSpec.ECDSA_SHA_256,
        Signature: nodeSign('sha256', data, privateKey),
      });
    });

    const signature = await signEcdsaP256Sha256(
      client,
      { ecdsaP256KeyId: keyId },
      data,
    );
    assert.strictEqual(callCount, 1);
    assert.strictEqual(nodeVerify('sha256', data, publicKey, signature), true);
    assert.strictEqual(
      nodeVerify('sha256', Buffer.from('tampered'), publicKey, signature),
      false,
    );
  });

  it('throws if AWS KMS returns an empty signature', async () => {
    const client = createMockKmsClient(() =>
      Promise.resolve({ $metadata: {} }),
    );
    await assert.rejects(
      signEcdsaP256Sha256(
        client,
        { ecdsaP256KeyId: 'key-id' },
        Buffer.from('data'),
      ),
      /empty ECDSA-P256-SHA256 signature/,
    );
  });

  it('fetches P-256 SPKI (91 bytes) and extracts 65-byte uncompressed X9.62 point', async () => {
    const { publicKey } = generateKeyPairSync('ec', {
      namedCurve: 'prime256v1',
    });
    const spkiDer = publicKey.export({ type: 'spki', format: 'der' });
    const client = createMockKmsClient(() =>
      Promise.resolve({
        $metadata: {},
        KeySpec: KeySpec.ECC_NIST_P256,
        PublicKey: spkiDer,
      }),
    );

    const spki = await getEcdsaP256SpkiPublicKey(client, {
      ecdsaP256KeyId: 'ecdsa-key',
    });
    assert.strictEqual(spki.length, 91);
    assert.deepStrictEqual(spki, spkiDer);

    const point = await getEcdsaP256UncompressedPoint(client, {
      ecdsaP256KeyId: 'ecdsa-key',
    });
    assert.strictEqual(point.length, 65);
    assert.strictEqual(point[0], 0x04);
    assert.deepStrictEqual(
      point,
      await extractEcdsaP256UncompressedPointFromSpki(spkiDer),
    );
  });

  it('rejects mismatched KMS KeySpec when fetching P-256 public key', async () => {
    const { publicKey } = generateKeyPairSync('ec', {
      namedCurve: 'prime256v1',
    });
    const client = createMockKmsClient(() =>
      Promise.resolve({
        $metadata: {},
        KeySpec: KeySpec.ECC_NIST_P384,
        PublicKey: publicKey.export({ type: 'spki', format: 'der' }),
      }),
    );
    await assert.rejects(
      getEcdsaP256SpkiPublicKey(client, { ecdsaP256KeyId: 'ecdsa-key' }),
      /Expected AWS KMS KeySpec ECC_NIST_P256, got ECC_NIST_P384/,
    );
  });
});
