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
  buildCompositeMessage,
  COMPOSITE_SIGNATURE_LABEL,
  COMPOSITE_SIGNATURE_PREFIX,
  signCompositeMldsa44EcdsaP256Sha256,
} from './compsig_mldsa44_ecdsa_p256_sha256';
import {
  computeMldsaExternalMu,
  extractMldsa44RawPublicKeyFromSpki,
  MLDSA44_SIGNATURE_BYTES,
} from './mldsa44';

describe('compsig_mldsa44_ecdsa_p256_sha256', () => {
  describe('buildCompositeMessage', () => {
    it('constructs Prefix || Label || 0x00 || SHA256(data)', () => {
      const mPrime = buildCompositeMessage(Buffer.alloc(0));
      const expectedEmptySha256 = Buffer.from(
        'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
        'hex',
      );
      const expected = Buffer.concat([
        Buffer.from(COMPOSITE_SIGNATURE_PREFIX, 'ascii'),
        Buffer.from(COMPOSITE_SIGNATURE_LABEL, 'ascii'),
        Buffer.from([0x00]),
        expectedEmptySha256,
      ]);
      assert.strictEqual(mPrime.length, 98);
      assert.deepStrictEqual(mPrime, expected);
    });
  });

  describe('signCompositeMldsa44EcdsaP256Sha256', () => {
    it('produces ML-DSA-44 || ECDSA-P256-SHA256 signature verifiable per Chromium CL 8845209', async () => {
      const ecdsa = generateKeyPairSync('ec', { namedCurve: 'prime256v1' });
      const mldsa = generateKeyPairSync('ml-dsa-44');
      const mldsaSpki = mldsa.publicKey.export({ type: 'spki', format: 'der' });
      const data = Buffer.from('example-seed-payload-bytes', 'utf-8');
      const mPrime = buildCompositeMessage(data);
      const labelBytes = Buffer.from(COMPOSITE_SIGNATURE_LABEL, 'ascii');

      const mldsa44KeyId = 'alias/test-mldsa44';
      const ecdsaP256KeyId = 'alias/test-ecdsa-p256';

      let callCount = 0;
      const client = new KMSClient({});
      mock.method(
        client,
        'send',
        async (command: GetPublicKeyCommand | SignCommand) => {
          callCount++;
          if (command instanceof GetPublicKeyCommand) {
            assert.strictEqual(command.input.KeyId, mldsa44KeyId);
            return {
              $metadata: {},
              KeyId: mldsa44KeyId,
              KeySpec: KeySpec.ML_DSA_44,
              PublicKey: mldsaSpki,
            };
          }
          if (
            command.input.SigningAlgorithm ===
            SigningAlgorithmSpec.ML_DSA_SHAKE_256
          ) {
            assert.strictEqual(command.input.KeyId, mldsa44KeyId);
            assert.strictEqual(
              command.input.MessageType,
              MessageType.EXTERNAL_MU,
            );
            assert.ok(command.input.Message);
            const rawPk = await extractMldsa44RawPublicKeyFromSpki(mldsaSpki);
            assert.deepStrictEqual(
              Buffer.from(command.input.Message),
              computeMldsaExternalMu(rawPk, mPrime, labelBytes),
            );
            return {
              $metadata: {},
              KeyId: mldsa44KeyId,
              SigningAlgorithm: SigningAlgorithmSpec.ML_DSA_SHAKE_256,
              Signature: nodeSign(null, mPrime, {
                key: mldsa.privateKey,
                context: labelBytes,
              }),
            };
          }
          assert.strictEqual(command.input.KeyId, ecdsaP256KeyId);
          assert.strictEqual(
            command.input.SigningAlgorithm,
            SigningAlgorithmSpec.ECDSA_SHA_256,
          );
          assert.strictEqual(command.input.MessageType, MessageType.DIGEST);
          assert.ok(command.input.Message);
          assert.deepStrictEqual(
            Buffer.from(command.input.Message),
            createHash('sha256').update(mPrime).digest(),
          );
          return {
            $metadata: {},
            KeyId: ecdsaP256KeyId,
            SigningAlgorithm: SigningAlgorithmSpec.ECDSA_SHA_256,
            Signature: nodeSign('sha256', mPrime, ecdsa.privateKey),
          };
        },
      );

      const signature = await signCompositeMldsa44EcdsaP256Sha256(
        client,
        {
          mldsa44KeyId,
          ecdsaP256KeyId,
        },
        data,
      );

      assert.strictEqual(callCount, 3);
      assert.ok(signature.length > MLDSA44_SIGNATURE_BYTES);

      const mldsaSig = signature.subarray(0, MLDSA44_SIGNATURE_BYTES);
      const ecdsaSig = signature.subarray(MLDSA44_SIGNATURE_BYTES);

      assert.strictEqual(
        nodeVerify('sha256', mPrime, ecdsa.publicKey, ecdsaSig),
        true,
      );
      assert.strictEqual(
        nodeVerify(
          null,
          mPrime,
          { key: mldsa.publicKey, context: labelBytes },
          mldsaSig,
        ),
        true,
      );
      assert.strictEqual(
        nodeVerify(null, mPrime, { key: mldsa.publicKey }, mldsaSig),
        false,
      );
    });
  });
});
