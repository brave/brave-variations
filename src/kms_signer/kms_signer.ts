// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

import { Command } from '@commander-js/extra-typings';
import '../base/commander_extensions';
import {
  COMPSIG_MLDSA44_ECDSA_P256_SHA256_ALGORITHM,
  getCompositeMldsa44EcdsaP256PublicKey,
  signCompositeMldsa44EcdsaP256Sha256,
} from './compsig_mldsa44_ecdsa_p256_sha256';
import {
  ECDSA_P256_SHA256_ALGORITHM,
  signEcdsaP256Sha256,
} from './ecdsa_p256_sha256';
import {
  formatHexBytes,
  readInput,
  withOutputOption,
  withSignOptions,
  writeOutput,
  writeSignature,
} from './io';
import {
  withCompositeMldsa44EcdsaP256Keys,
  withEcdsaP256Key,
} from './key_options';
import {
  defaultKmsClientFactory,
  type KmsClientFactory,
  withKmsClient,
  withKmsOptions,
} from './kms_client';

export function createSignerProgram(
  createKmsClient: KmsClientFactory = defaultKmsClientFactory,
) {
  const program = new Command()
    .name('kms_signer')
    .description('Sign binary payloads and dump public keys using AWS KMS.');

  const sign = program
    .command('sign')
    .description('Sign input data using AWS KMS.');

  sign
    .command(ECDSA_P256_SHA256_ALGORITHM)
    .description('Sign input data with ECDSA-P256-SHA256.')
    .apply(withSignOptions)
    .apply(withEcdsaP256Key)
    .apply(withOutputOption)
    .apply(withKmsOptions)
    .action(async (options) => {
      const data = await readInput(options);
      const signature = await withKmsClient(
        createKmsClient,
        options,
        (kmsClient) => signEcdsaP256Sha256(kmsClient, options, data),
      );
      await writeSignature(signature, options);
    });

  sign
    .command(COMPSIG_MLDSA44_ECDSA_P256_SHA256_ALGORITHM)
    .description('Sign input data with COMPSIG-MLDSA44-ECDSA-P256-SHA256.')
    .apply(withSignOptions)
    .apply(withCompositeMldsa44EcdsaP256Keys)
    .apply(withOutputOption)
    .apply(withKmsOptions)
    .action(async (options) => {
      const data = await readInput(options);
      const signature = await withKmsClient(
        createKmsClient,
        options,
        (kmsClient) =>
          signCompositeMldsa44EcdsaP256Sha256(kmsClient, options, data),
      );
      await writeSignature(signature, options);
    });

  const pub = program
    .command('pub')
    .description('Dump AWS KMS public key(s) as comma-separated hex bytes.');

  pub
    .command(COMPSIG_MLDSA44_ECDSA_P256_SHA256_ALGORITHM)
    .description(
      'Dump ML_DSA_44 (raw 1312 bytes) and ECC_NIST_P256 (uncompressed X9.62 65 bytes) public keys.',
    )
    .apply(withCompositeMldsa44EcdsaP256Keys)
    .apply(withOutputOption)
    .apply(withKmsOptions)
    .action(async (options) => {
      const { mldsa44PublicKey, ecdsaP256PublicKey } = await withKmsClient(
        createKmsClient,
        options,
        (kmsClient) =>
          getCompositeMldsa44EcdsaP256PublicKey(kmsClient, options),
      );
      const output = [
        `ML-DSA-44 (${mldsa44PublicKey.length} bytes):`,
        formatHexBytes(mldsa44PublicKey),
        `ECDSA-P256 (${ecdsaP256PublicKey.length} bytes):`,
        formatHexBytes(ecdsaP256PublicKey),
      ].join('\n');
      await writeOutput(output, options);
    });

  return program;
}

if (require.main === module) {
  void createSignerProgram().parseAsync();
}
