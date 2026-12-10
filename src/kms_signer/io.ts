// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

import type { Command } from '@commander-js/extra-typings';
import { promises as fs } from 'node:fs';
import { buffer } from 'node:stream/consumers';
import type { OptionsOf } from '../base/commander_extensions';

export function withOutputOption(cmd: Command) {
  return cmd.option(
    '-o, --output <file>',
    'write output to file instead of stdout',
  );
}

export function withSignOptions(cmd: Command) {
  return cmd
    .requiredOption(
      '-i, --input <file>',
      'input file to sign, or "-" for stdin',
    )
    .option('--raw', 'output raw signature bytes instead of base64');
}

export function readInput(
  options: OptionsOf<typeof withSignOptions>,
): Promise<Buffer> {
  return options.input === '-'
    ? buffer(process.stdin)
    : fs.readFile(options.input);
}

export async function writeOutput(
  data: string | Buffer,
  options: OptionsOf<typeof withOutputOption>,
): Promise<void> {
  if (options.output !== undefined) {
    await fs.writeFile(options.output, data);
    return;
  }
  process.stdout.write(data);
}

export function writeSignature(
  signature: Buffer,
  options: OptionsOf<typeof withOutputOption> &
    OptionsOf<typeof withSignOptions>,
): Promise<void> {
  return writeOutput(
    options.raw ? signature : signature.toString('base64'),
    options,
  );
}

export function formatHexBytes(bytes: Uint8Array): string {
  return Array.from(bytes, (b) => `0x${b.toString(16).padStart(2, '0')}`).join(
    ', ',
  );
}
