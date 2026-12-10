// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

import type { Command as TypedCommand } from '@commander-js/extra-typings';
import { Command, type OptionValues } from 'commander';

// Passes the command to a function that adds arguments or options to it, so
// reusable groups of them can be applied without breaking the call chain.
declare module '@commander-js/extra-typings' {
  /* eslint-disable @typescript-eslint/no-empty-object-type */
  interface Command<
    Args extends any[] = [],
    Opts extends OptionValues = {},
    GlobalOpts extends OptionValues = {},
  > {
    apply<
      AddedArgs extends any[],
      AddedOpts extends OptionValues,
      AddedGlobalOpts extends OptionValues,
    >(
      fn: (
        command: Command<[], {}, {}>,
      ) => Command<AddedArgs, AddedOpts, AddedGlobalOpts>,
    ): Command<
      [...Args, ...AddedArgs],
      Opts & AddedOpts,
      GlobalOpts & AddedGlobalOpts
    >;
  }
  /* eslint-enable @typescript-eslint/no-empty-object-type */
}

declare module 'commander' {
  interface Command {
    apply<R>(fn: (command: this) => R): R;
  }
}

/* eslint-disable @typescript-eslint/no-empty-object-type */
export type OptionsOf<
  F extends (command: TypedCommand<[], {}, {}>) => TypedCommand<any, any, any>,
> =
  ReturnType<F> extends TypedCommand<any, infer Options, any> ? Options : never;
/* eslint-enable @typescript-eslint/no-empty-object-type */

Command.prototype.apply = function <R>(
  this: Command,
  fn: (command: Command) => R,
): R {
  return fn(this);
};
