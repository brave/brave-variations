// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

import type { Command } from '@commander-js/extra-typings';
import '../base/commander_extensions';

export function withEcdsaP256Key(cmd: Command) {
  return cmd.requiredOption(
    '--ecdsa-p256-key-id <kms_key_id>',
    'AWS KMS ECC_NIST_P256 key ID, ARN, or alias',
  );
}

export function withMldsa44Key(cmd: Command) {
  return cmd.requiredOption(
    '--mldsa44-key-id <kms_key_id>',
    'AWS KMS ML_DSA_44 key ID, ARN, or alias',
  );
}

export function withCompositeMldsa44EcdsaP256Keys(cmd: Command) {
  return cmd.apply(withMldsa44Key).apply(withEcdsaP256Key);
}
