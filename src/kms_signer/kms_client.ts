// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

import { KMSClient, type KMSClientConfig } from '@aws-sdk/client-kms';
import type { Command } from '@commander-js/extra-typings';
import type { OptionsOf } from '../base/commander_extensions';

export type KmsClientFactory = (config: KMSClientConfig) => KMSClient;

export const defaultKmsClientFactory: KmsClientFactory = (config) =>
  new KMSClient(config);

export function withKmsOptions(cmd: Command) {
  return cmd
    .option('--region <aws_region>', 'AWS region override')
    .option('--endpoint <url>', 'custom AWS KMS endpoint URL');
}

export async function withKmsClient<T>(
  createKmsClient: KmsClientFactory,
  options: OptionsOf<typeof withKmsOptions>,
  fn: (kmsClient: KMSClient) => Promise<T>,
): Promise<T> {
  const config: KMSClientConfig = {};
  if (options.region !== undefined) {
    config.region = options.region;
  }
  if (options.endpoint !== undefined) {
    config.endpoint = options.endpoint;
  }
  const kmsClient = createKmsClient(config);
  try {
    return await fn(kmsClient);
  } finally {
    kmsClient.destroy();
  }
}
