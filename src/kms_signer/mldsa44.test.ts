// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

import {
  GetPublicKeyCommand,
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
  computeMldsaExternalMu,
  extractMldsa44RawPublicKeyFromSpki,
  MLDSA44_SIGNATURE_BYTES,
  signMldsa44,
} from './mldsa44';

function createMockKmsClient(send: (command: any) => Promise<any>): KMSClient {
  const client = new KMSClient({});
  mock.method(client, 'send', send);
  return client;
}

describe('mldsa44', () => {
  describe('extractMldsa44RawPublicKeyFromSpki', () => {
    it('extracts the 1312-byte raw public key from SPKI DER', async () => {
      const { publicKey } = generateKeyPairSync('ml-dsa-44');
      const spkiDer = publicKey.export({ type: 'spki', format: 'der' });
      const jwk = publicKey.export({ format: 'jwk' }) as { pub?: string };
      assert.ok(typeof jwk.pub === 'string');
      const expectedRaw = Buffer.from(jwk.pub, 'base64url');

      const extracted = await extractMldsa44RawPublicKeyFromSpki(spkiDer);
      assert.strictEqual(extracted.length, 1312);
      assert.deepStrictEqual(extracted, expectedRaw);
    });

    it('rejects non-ML-DSA-44 SPKI keys', async () => {
      const { publicKey: ecdsaPub } = generateKeyPairSync('ec', {
        namedCurve: 'prime256v1',
      });
      await assert.rejects(
        extractMldsa44RawPublicKeyFromSpki(
          ecdsaPub.export({ type: 'spki', format: 'der' }),
        ),
      );
    });
  });

  describe('computeMldsaExternalMu', () => {
    it('matches FIPS 204 SHAKE256(SHAKE256(pk, 64) || 0x00 || len(ctx) || ctx || msg, 64)', () => {
      const rawPk = Buffer.alloc(1312, 0x42);
      const message = Buffer.from('test-payload', 'utf-8');
      const context = Buffer.from('test-context', 'ascii');

      const mu = computeMldsaExternalMu(rawPk, message, context);
      assert.strictEqual(mu.length, 64);

      const expectedTr = createHash('shake256', { outputLength: 64 })
        .update(rawPk)
        .digest();
      const expectedMu = createHash('shake256', { outputLength: 64 })
        .update(
          Buffer.concat([
            expectedTr,
            Buffer.from([0x00, context.length]),
            context,
            message,
          ]),
        )
        .digest();
      assert.deepStrictEqual(mu, expectedMu);
    });

    it('rejects contexts longer than 255 bytes', () => {
      const rawPk = Buffer.alloc(1312);
      assert.throws(
        () =>
          computeMldsaExternalMu(
            rawPk,
            Buffer.from('msg'),
            Buffer.alloc(256, 0x61),
          ),
        /context length must be <= 255/,
      );
    });
  });

  describe('signMldsa44', () => {
    it('fetches public key, computes ExternalMu with context, and signs via KMS EXTERNAL_MU', async () => {
      const { publicKey, privateKey } = generateKeyPairSync('ml-dsa-44');
      const spki = publicKey.export({ type: 'spki', format: 'der' });
      const keyId = 'alias/test-mldsa44';
      const message = Buffer.from('test-message', 'utf-8');
      const context = Buffer.from('test-context', 'ascii');

      let callCount = 0;
      const client = createMockKmsClient(
        async (command: GetPublicKeyCommand | SignCommand) => {
          callCount++;
          if (command instanceof GetPublicKeyCommand) {
            assert.strictEqual(command.input.KeyId, keyId);
            return {
              $metadata: {},
              KeyId: keyId,
              KeySpec: KeySpec.ML_DSA_44,
              PublicKey: spki,
            };
          }
          assert.strictEqual(command.input.KeyId, keyId);
          assert.strictEqual(
            command.input.SigningAlgorithm,
            SigningAlgorithmSpec.ML_DSA_SHAKE_256,
          );
          assert.strictEqual(
            command.input.MessageType,
            MessageType.EXTERNAL_MU,
          );
          assert.ok(command.input.Message);
          const rawPk = await extractMldsa44RawPublicKeyFromSpki(spki);
          assert.deepStrictEqual(
            Buffer.from(command.input.Message),
            computeMldsaExternalMu(rawPk, message, context),
          );
          return {
            $metadata: {},
            KeyId: keyId,
            SigningAlgorithm: SigningAlgorithmSpec.ML_DSA_SHAKE_256,
            Signature: nodeSign(null, message, { key: privateKey, context }),
          };
        },
      );

      const signature = await signMldsa44(
        client,
        { mldsa44KeyId: keyId },
        message,
        context,
      );
      assert.strictEqual(callCount, 2);
      assert.strictEqual(signature.length, MLDSA44_SIGNATURE_BYTES);
      assert.strictEqual(
        nodeVerify(null, message, { key: publicKey, context }, signature),
        true,
      );
      assert.strictEqual(
        nodeVerify(null, message, { key: publicKey }, signature),
        false,
      );
    });

    it('rejects mismatched KMS KeySpec', async () => {
      const { publicKey } = generateKeyPairSync('ml-dsa-44');
      const spki = publicKey.export({ type: 'spki', format: 'der' });
      const client = createMockKmsClient(() =>
        Promise.resolve({
          $metadata: {},
          KeySpec: KeySpec.ML_DSA_65,
          PublicKey: spki,
        }),
      );

      await assert.rejects(
        signMldsa44(client, { mldsa44KeyId: 'key-id' }, Buffer.from('msg')),
        /Expected AWS KMS KeySpec ML_DSA_44, got ML_DSA_65/,
      );
    });

    it('rejects signatures with invalid length', async () => {
      const { publicKey } = generateKeyPairSync('ml-dsa-44');
      const spki = publicKey.export({ type: 'spki', format: 'der' });
      const client = createMockKmsClient(
        (command: GetPublicKeyCommand | SignCommand) => {
          if (command instanceof GetPublicKeyCommand) {
            return Promise.resolve({
              $metadata: {},
              KeySpec: KeySpec.ML_DSA_44,
              PublicKey: spki,
            });
          }
          return Promise.resolve({
            $metadata: {},
            Signature: Buffer.alloc(100),
          });
        },
      );

      await assert.rejects(
        signMldsa44(client, { mldsa44KeyId: 'key-id' }, Buffer.from('msg')),
        /Invalid ML-DSA-44 signature length/,
      );
    });
  });
});
