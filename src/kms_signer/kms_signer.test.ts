// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

import {
  GetPublicKeyCommand,
  KeySpec,
  KMSClient,
  SignCommand,
  SigningAlgorithmSpec,
} from '@aws-sdk/client-kms';
import assert from 'node:assert';
import {
  generateKeyPairSync,
  sign as nodeSign,
  verify as nodeVerify,
} from 'node:crypto';
import { promises as fs } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { afterEach, beforeEach, describe, it, mock } from 'node:test';
import {
  buildCompositeMessage,
  COMPOSITE_SIGNATURE_LABEL,
  COMPSIG_MLDSA44_ECDSA_P256_SHA256_ALGORITHM,
} from './compsig_mldsa44_ecdsa_p256_sha256';
import {
  ECDSA_P256_SHA256_ALGORITHM,
  extractEcdsaP256UncompressedPointFromSpki,
} from './ecdsa_p256_sha256';
import { createSignerProgram } from './kms_signer';
import {
  extractMldsa44RawPublicKeyFromSpki,
  MLDSA44_SIGNATURE_BYTES,
} from './mldsa44';

function createMockKmsClient(
  send: (command: any) => Promise<any>,
  onDestroy?: () => void,
): KMSClient {
  const client = new KMSClient({});
  mock.method(client, 'send', send);
  if (onDestroy) {
    mock.method(client, 'destroy', onDestroy);
  }
  return client;
}

function parseHexBytes(text: string): Buffer {
  const matches = text.match(/0x[0-9a-f]{2}/g) ?? [];
  return Buffer.from(matches.map((hex) => parseInt(hex, 16)));
}

describe('kms_signer CLI', () => {
  let tempDir: string;

  beforeEach(async () => {
    tempDir = await fs.mkdtemp(path.join(os.tmpdir(), 'kms_signer-test-'));
  });

  afterEach(async () => {
    await fs.rm(tempDir, { recursive: true, force: true });
    mock.restoreAll();
  });

  it('signs with ECDSA-P256-SHA256 to file (base64 and raw) and stdout', async () => {
    const ecdsa = generateKeyPairSync('ec', { namedCurve: 'prime256v1' });
    const data = Buffer.from('seed-binary-content', 'utf-8');
    const inputFile = path.join(tempDir, 'input.bin');
    const b64OutputFile = path.join(tempDir, 'sig.b64');
    const rawOutputFile = path.join(tempDir, 'sig.bin');
    await fs.writeFile(inputFile, data);

    let destroyed = 0;
    const makeClient = () =>
      createMockKmsClient(
        () =>
          Promise.resolve({
            $metadata: {},
            Signature: nodeSign('sha256', data, ecdsa.privateKey),
          }),
        () => {
          destroyed++;
        },
      );

    await createSignerProgram(makeClient).parseAsync([
      'node',
      'signer',
      'sign',
      ECDSA_P256_SHA256_ALGORITHM,
      '--input',
      inputFile,
      '--ecdsa-p256-key-id',
      'ecdsa-key',
      '--output',
      b64OutputFile,
    ]);
    const b64Sig = await fs.readFile(b64OutputFile, 'ascii');
    assert.strictEqual(b64Sig.includes('\n'), false);
    assert.strictEqual(
      nodeVerify(
        'sha256',
        data,
        ecdsa.publicKey,
        Buffer.from(b64Sig, 'base64'),
      ),
      true,
    );

    await createSignerProgram(makeClient).parseAsync([
      'node',
      'signer',
      'sign',
      ECDSA_P256_SHA256_ALGORITHM,
      '--input',
      inputFile,
      '--ecdsa-p256-key-id',
      'ecdsa-key',
      '--raw',
      '--output',
      rawOutputFile,
    ]);
    const rawSig = await fs.readFile(rawOutputFile);
    assert.strictEqual(
      nodeVerify('sha256', data, ecdsa.publicKey, rawSig),
      true,
    );

    let stdoutText = '';
    mock.method(process.stdout, 'write', (chunk: string | Uint8Array) => {
      stdoutText +=
        typeof chunk === 'string' ? chunk : Buffer.from(chunk).toString();
      return true;
    });
    await createSignerProgram(makeClient).parseAsync([
      'node',
      'signer',
      'sign',
      ECDSA_P256_SHA256_ALGORITHM,
      '-i',
      inputFile,
      '--ecdsa-p256-key-id',
      'ecdsa-key',
    ]);
    assert.strictEqual(stdoutText.includes('\n'), false);
    assert.strictEqual(
      nodeVerify(
        'sha256',
        data,
        ecdsa.publicKey,
        Buffer.from(stdoutText, 'base64'),
      ),
      true,
    );
    assert.strictEqual(destroyed, 3);
  });

  it('signs with COMPSIG-MLDSA44-ECDSA-P256-SHA256 and passes AWS region/endpoint config', async () => {
    const ecdsa = generateKeyPairSync('ec', { namedCurve: 'prime256v1' });
    const mldsa = generateKeyPairSync('ml-dsa-44');
    const data = Buffer.from('seed-binary-content-pq', 'utf-8');
    const mPrime = buildCompositeMessage(data);
    const labelBytes = Buffer.from(COMPOSITE_SIGNATURE_LABEL, 'ascii');

    const inputFile = path.join(tempDir, 'input.bin');
    const outputFile = path.join(tempDir, 'sig.b64');
    await fs.writeFile(inputFile, data);

    const client = createMockKmsClient(
      (command: GetPublicKeyCommand | SignCommand) => {
        if (command instanceof GetPublicKeyCommand) {
          return Promise.resolve({
            $metadata: {},
            KeySpec: KeySpec.ML_DSA_44,
            PublicKey: mldsa.publicKey.export({ type: 'spki', format: 'der' }),
          });
        }
        if (
          command.input.SigningAlgorithm ===
          SigningAlgorithmSpec.ML_DSA_SHAKE_256
        ) {
          return Promise.resolve({
            $metadata: {},
            Signature: nodeSign(null, mPrime, {
              key: mldsa.privateKey,
              context: labelBytes,
            }),
          });
        }
        return Promise.resolve({
          $metadata: {},
          Signature: nodeSign('sha256', mPrime, ecdsa.privateKey),
        });
      },
    );

    let receivedConfig: { region?: unknown; endpoint?: unknown } | undefined;
    await createSignerProgram((config) => {
      receivedConfig = config;
      return client;
    }).parseAsync([
      'node',
      'signer',
      'sign',
      COMPSIG_MLDSA44_ECDSA_P256_SHA256_ALGORITHM,
      '--input',
      inputFile,
      '--mldsa44-key-id',
      'mldsa-key',
      '--ecdsa-p256-key-id',
      'ecdsa-key',
      '--region',
      'us-west-2',
      '--endpoint',
      'http://localhost:4566',
      '--output',
      outputFile,
    ]);

    assert.deepStrictEqual(receivedConfig, {
      region: 'us-west-2',
      endpoint: 'http://localhost:4566',
    });

    const sig = Buffer.from(await fs.readFile(outputFile, 'ascii'), 'base64');
    const mldsaSig = sig.subarray(0, MLDSA44_SIGNATURE_BYTES);
    const ecdsaSig = sig.subarray(MLDSA44_SIGNATURE_BYTES);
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
      nodeVerify('sha256', mPrime, ecdsa.publicKey, ecdsaSig),
      true,
    );
  });

  it('dumps COMPSIG-MLDSA44-ECDSA-P256-SHA256 public key as comma-separated hex bytes', async () => {
    const ecdsa = generateKeyPairSync('ec', { namedCurve: 'prime256v1' });
    const mldsa = generateKeyPairSync('ml-dsa-44');
    const ecdsaSpki = ecdsa.publicKey.export({ type: 'spki', format: 'der' });
    const mldsaSpki = mldsa.publicKey.export({ type: 'spki', format: 'der' });

    const client = createMockKmsClient(
      (command: GetPublicKeyCommand | SignCommand) => {
        assert.ok(command instanceof GetPublicKeyCommand);
        if (command.input.KeyId === 'ecdsa-key') {
          return Promise.resolve({
            $metadata: {},
            KeySpec: KeySpec.ECC_NIST_P256,
            PublicKey: ecdsaSpki,
          });
        }
        return Promise.resolve({
          $metadata: {},
          KeySpec: KeySpec.ML_DSA_44,
          PublicKey: mldsaSpki,
        });
      },
    );

    const compositeOut = path.join(tempDir, 'composite_pub.txt');
    await createSignerProgram(() => client).parseAsync([
      'node',
      'signer',
      'pub',
      COMPSIG_MLDSA44_ECDSA_P256_SHA256_ALGORITHM,
      '--mldsa44-key-id',
      'mldsa-key',
      '--ecdsa-p256-key-id',
      'ecdsa-key',
      '--output',
      compositeOut,
    ]);
    const lines = (await fs.readFile(compositeOut, 'utf-8')).split('\n');
    assert.strictEqual(lines.length, 4);
    assert.strictEqual(lines[0], 'ML-DSA-44 (1312 bytes):');
    assert.strictEqual(lines[2], 'ECDSA-P256 (65 bytes):');

    assert.deepStrictEqual(
      parseHexBytes(lines[1]),
      await extractMldsa44RawPublicKeyFromSpki(mldsaSpki),
    );
    assert.deepStrictEqual(
      parseHexBytes(lines[3]),
      await extractEcdsaP256UncompressedPointFromSpki(ecdsaSpki),
    );
  });

  it('errors when a required key ID flag is missing for the selected algorithm', async () => {
    const inputFile = path.join(tempDir, 'input.bin');
    await fs.writeFile(inputFile, 'data');

    const program = createSignerProgram(() => {
      throw new Error('should not instantiate client');
    });
    program.exitOverride();
    program.configureOutput({ writeErr: () => undefined });
    for (const cmd of program.commands) {
      cmd.exitOverride();
      cmd.configureOutput({ writeErr: () => undefined });
      for (const sub of cmd.commands) {
        sub.exitOverride();
        sub.configureOutput({ writeErr: () => undefined });
      }
    }

    await assert.rejects(
      program.parseAsync([
        'node',
        'signer',
        'sign',
        COMPSIG_MLDSA44_ECDSA_P256_SHA256_ALGORITHM,
        '--input',
        inputFile,
        '--ecdsa-p256-key-id',
        'ecdsa-key',
      ]),
      /required option '--mldsa44-key-id <kms_key_id>' not specified/,
    );
  });
});
