# Brave Variations (Griffin)

Griffin is Brave's version of Google's Finch - A backend for Chromium's variation service. This repository contains resources to compile, publish and inspect the so called _seed_ file, which contains definitions for all variations.

See the [Wiki](<https://github.com/brave/brave-browser/wiki/Brave-Variations-(Griffin)>) to learn more about what variations are and how to use them for (1) staged rollouts, (2) parameter updates and (3) experiments.

## Overview

A continuous integration server (CI) serializes and signs the updated seed file before publishing it to a CDN endpoint at https://variations.brave.com/seed. To browse the contents of the seed file a dashboard is hosted at https://griffin.brave.com. The repo is organized as follows:

- `/crypto` contains a util to create key pairs and sign the seed file.
- `/seed` contains a deprecated JSON seed definition and serialisation code.
- `/src` contains the web dashboard to browse the seed contents, the tracker code to track seed changes and the current seed generator. See [src/README.md](src/README.md) for details.
- `/studies` contains the studies used to generate the seed.

## Git flow for `studies`

1. Run `pnpm install` after checking out the repository.
2. Create or modify a study file in `studies` directory, following the protobuf
   schema in [`src/proto/study.proto`](/src/proto/study.proto).
3. Run `pnpm seed_tools lint --fix` and address found issues.
4. Create a Pull Request targeting the `main` branch.
5. Follow the PR instructions to verify that everything works as intended.

## Key Generation and Exchange

On initial deployment and subsequent key rotations a new key pair has to be generated. Chromium pins three composite ML-DSA-44 + ECDSA P-256 public keys (`kPinnedHybridKeys`, Key IDs `1`, `2`, `3`) alongside the legacy ECDSA P-256 key (`kPublicKey`, Key ID `0`) in `components/variations/variations_seed_store.cc`. The signing tool in [crypto/](crypto/README.md) uses Google's [Tink](https://github.com/tink-crypto/tink-go) (`tink-go/v2` + `tink-go-awskms/v3`):

1. Generate a Tink keyset (optionally envelope-encrypted with AWS KMS via `--kms_key_uri`):
   `$ (cd crypto && go run ./cmd/keygen --output_keyset ./keyset.json --output_public_keyset ./keyset.pub.json [--kms_key_uri aws-kms://arn:...])`
2. Export the C++ public key bytes (`$ (cd crypto && go run ./cmd/pubkey --keyset ./keyset.json --format cpp --key_id <1|2|3>)`) and update the patched pinned public keys in `brave-core` (`chromium_src/components/variations/variations_seed_store.cc`).
3. Store the keyset (or AWS KMS-encrypted keyset) securely so it is accessible by CI.

To generate an ECDSA P-256 keyset (Key ID `0`), pass `--type ecdsa-p256`.

See [docs/hybrid-pq-seed-signatures.md](docs/hybrid-pq-seed-signatures.md) for full details on the upstream Chromium protocol (`X-Seed-Key-Ids`, `X-Seed-Signature`, server-side selection, CDN caveats, and rollout/key rotation).

## Seed Serialization, Signing and Serving

The following steps are performed by CI to publish the updated seed file:

1. Run `$ pnpm seed_tools create` to compile the protobuf.
2. Sign the seed file (from `crypto/`, passing `--kms_key_uri` if the keyset is AWS KMS-encrypted):
   - ML-DSA-44 + ECDSA P-256 signature (Key ID `1`, `2`, or `3`, formatted as `<key_id>:<base64_sig>`):
     `$ (cd crypto && go run ./cmd/sign --keyset ./keyset_k1.json --key_id <1|2|3> --input ../seed.bin)`
   - ECDSA P-256 signature (Key ID `0`, formatted as `<base64_sig>`; supports Tink JSON or legacy `privatekey.pem`):
     `$ (cd crypto && go run ./cmd/sign --keyset ./privatekey.pem --key_id 0 --input ../seed.bin)`
   - (Optional) Verify the generated signature:
     `$ (cd crypto && go run ./cmd/verify --keyset ./keyset_k1.json --key_id <0|1|2|3> --signature "<sig>" --input ../seed.bin)`
3. Update the `X-Seed-Signature` response header (selecting the signature based on the client's `X-Seed-Key-Ids` request header).
4. Update the ETAG header with the contents of `serialnumber`.
5. Gzip the seed and set `Content-Encoding: gzip` response header.

Constraints:

- All studies are [one time randomized](https://source.chromium.org/chromium/chromium/src/+/main:base/metrics/field_trial.h;l=43;drc=60a72b0afdb415164c8f72cb0cada4317e4464a1).
- Platform and channel filters must be applied.
- Brave Ads studies must contain the substring "BraveAds" in their study name. Only one ads study with page visible side effects is allowed to run. Multiple studies without visible side effects can run simultanesouly.

## Some Notes on using variations in the Browser

- Studies only take effect after restarting the browser.
- Pull from staging endpoint with `--variations-server-url=https://variations.bravesoftware.com/seed`.
- Precedence rules for feature overrides (starting with highest precedence):
  - Flags via `brave://flags`
  - CLI overrides with `--disable-features="..." --enable-features="..."`, e.g. enable feature `FooBar` with parameters `param1=2` and `param3=4` via `--enable-features=FooBar:param1/2/param3/4`
  - Variations overrides as defined in the `seed`
  - hard-coded `base::feature` defaults
- Filter rules might include
  - Countries: The ISO country code is set in the `X-Country` response header and is inferred from the source IP by the CDN but can be faked with e.g. `--variations-override-country=US`
  - Channels: Use e.g. `--fake-variations-channel=beta` to override the channel of your build.
- To verify if the browser signed up for any studies eight augment logs with `--vmodule="*/variations/*"=1` or inspect `brave://version/?show-variations-cmd` under the "Variations" section.
- for logging add `--vmodule="*/variations/*"=1` or higher

## Dashboard

To build the dashboard:

1. Install dependencies `$ pnpm install`
2. Bundle resources `$ pnpm build`
