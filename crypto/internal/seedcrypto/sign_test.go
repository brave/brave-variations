// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package seedcrypto

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tink-crypto/tink-go/v2/aead"
	"github.com/tink-crypto/tink-go/v2/insecuresecretdataaccess"
	"github.com/tink-crypto/tink-go/v2/keyset"
	"github.com/tink-crypto/tink-go/v2/secretdata"
	"github.com/tink-crypto/tink-go/v2/signature/compositemldsa"
	tinkecdsa "github.com/tink-crypto/tink-go/v2/signature/ecdsa"
	"github.com/tink-crypto/tink-go/v2/signature/mldsa"
)

func TestMLDSA44ECDSAP256RoundTrip(t *testing.T) {
	seedBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "src", "test", "data", "seed1.bin"))
	if err != nil {
		t.Fatalf("failed to read test seed: %v", err)
	}

	for _, keyID := range []int{1, 2, 3} {
		handle, err := GenerateKeysetHandle(AlgorithmMLDSA44ECDSAP256)
		if err != nil {
			t.Fatalf("GenerateKeysetHandle: %v", err)
		}

		// Cleartext JSON round-trip.
		rawJSON, err := WriteKeysetJSON(handle, nil)
		if err != nil {
			t.Fatalf("WriteKeysetJSON: %v", err)
		}
		reloaded, err := ReadPrivateKeyset(rawJSON, nil)
		if err != nil {
			t.Fatalf("ReadPrivateKeyset: %v", err)
		}

		sig, err := Sign(reloaded, seedBytes, keyID)
		if err != nil {
			t.Fatalf("Sign(keyID=%d): %v", keyID, err)
		}
		if !strings.HasPrefix(sig, fmt.Sprintf("%d:", keyID)) {
			t.Fatalf("expected signature prefix %d:, got %q", keyID, sig[:min(10, len(sig))])
		}

		pubHandle, err := reloaded.Public()
		if err != nil {
			t.Fatalf("Public(): %v", err)
		}

		// Verify against Tink public handle and Tink public keyset JSON.
		if err := Verify(pubHandle, seedBytes, sig, keyID, true); err != nil {
			t.Fatalf("Verify(pubHandle): %v", err)
		}

		pubJSON, err := WritePublicKeysetJSON(pubHandle)
		if err != nil {
			t.Fatalf("WritePublicKeysetJSON: %v", err)
		}
		parsedJSONPub, err := ReadPublicKeyset(pubJSON)
		if err != nil {
			t.Fatalf("ReadPublicKeyset: %v", err)
		}
		if err := Verify(parsedJSONPub, seedBytes, sig, keyID, true); err != nil {
			t.Fatalf("Verify(parsedJSONPub): %v", err)
		}

		pubCpp, err := FormatPublicKeyCpp(pubHandle, keyID)
		if err != nil {
			t.Fatalf("FormatPublicKeyCpp: %v", err)
		}
		if !strings.Contains(pubCpp, fmt.Sprintf("// Key ID %d", keyID)) ||
			!strings.Contains(pubCpp, ".mldsa44_public_key =") ||
			!strings.Contains(pubCpp, ".ecdsa_p256_public_key =") {
			t.Fatalf("unexpected C++ output format")
		}
	}
}

func TestEncryptedKeysetRoundTrip(t *testing.T) {
	// Exercise the exact Tink envelope encryption path used with AWS KMS AEAD.
	kekHandle, err := keyset.NewHandle(aead.AES256GCMKeyTemplate())
	if err != nil {
		t.Fatalf("NewHandle(AES256GCM): %v", err)
	}
	masterAEAD, err := aead.New(kekHandle)
	if err != nil {
		t.Fatalf("aead.New: %v", err)
	}

	privHandle, err := GenerateKeysetHandle(AlgorithmMLDSA44ECDSAP256)
	if err != nil {
		t.Fatalf("GenerateKeysetHandle: %v", err)
	}

	encryptedJSON, err := WriteKeysetJSON(privHandle, masterAEAD)
	if err != nil {
		t.Fatalf("WriteKeysetJSON(encrypted): %v", err)
	}
	if !strings.Contains(string(encryptedJSON), "encryptedKeyset") {
		t.Fatalf("expected encryptedKeyset field in JSON output")
	}

	// Reading without master key must fail.
	if _, err := ReadPrivateKeyset(encryptedJSON, nil); err == nil {
		t.Fatalf("expected cleartext read of encrypted keyset to fail")
	}

	decryptedHandle, err := ReadPrivateKeyset(encryptedJSON, masterAEAD)
	if err != nil {
		t.Fatalf("ReadPrivateKeyset(encrypted): %v", err)
	}

	data := []byte("encrypted-keyset-payload")
	sig, err := Sign(decryptedHandle, data, 1)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	pubHandle, err := privHandle.Public()
	if err != nil {
		t.Fatalf("Public: %v", err)
	}
	if err := Verify(pubHandle, data, sig, 1, true); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

func TestECDSAP256TinkRoundTrip(t *testing.T) {
	handle, err := GenerateKeysetHandle(AlgorithmECDSAP256)
	if err != nil {
		t.Fatalf("GenerateKeysetHandle: %v", err)
	}

	data := []byte("ecdsa-p256-tink-payload")
	sig, err := Sign(handle, data, ECDSAP256KeyID)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if strings.Contains(sig, ":") {
		t.Fatalf("expected bare base64 for ecdsa-p256, got %q", sig)
	}

	pubHandle, err := handle.Public()
	if err != nil {
		t.Fatalf("Public: %v", err)
	}
	if err := Verify(pubHandle, data, sig, ECDSAP256KeyID, false); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if err := Verify(pubHandle, data, sig, -1, true); !errors.Is(err, ErrECDSAP256Rejected) {
		t.Fatalf("expected ErrECDSAP256Rejected, got %v", err)
	}
}

func TestNegativeVerificationCases(t *testing.T) {
	handle, err := GenerateKeysetHandle(AlgorithmMLDSA44ECDSAP256)
	if err != nil {
		t.Fatalf("GenerateKeysetHandle: %v", err)
	}
	pubHandle, err := handle.Public()
	if err != nil {
		t.Fatalf("Public: %v", err)
	}

	data := []byte("variations-seed-bytes")
	validHeader, err := Sign(handle, data, 2)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	validB64 := validHeader[2:]
	validRaw, err := base64.StdEncoding.DecodeString(validB64)
	if err != nil {
		t.Fatalf("DecodeString: %v", err)
	}

	// Empty signature.
	if err := Verify(pubHandle, data, "", 2, false); !errors.Is(err, ErrMissingSignature) {
		t.Fatalf("expected ErrMissingSignature, got %v", err)
	}

	// Corrupted bytes in ML-DSA-44 and ECDSA P-256 portions.
	for _, idx := range []int{0, MLDSA44SignatureBytes - 1, MLDSA44SignatureBytes, len(validRaw) - 1} {
		corrupted := append([]byte(nil), validRaw...)
		corrupted[idx] ^= 0x01
		header := "2:" + base64.StdEncoding.EncodeToString(corrupted)
		if err := Verify(pubHandle, data, header, 2, false); !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("byte %d: expected ErrInvalidSignature, got %v", idx, err)
		}
	}

	// Truncated signatures (<= MLDSA44SignatureBytes).
	for _, size := range []int{0, MLDSA44SignatureBytes - 1, MLDSA44SignatureBytes} {
		header := "2:" + base64.StdEncoding.EncodeToString(validRaw[:size])
		if err := Verify(pubHandle, data, header, 2, false); !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("truncated size %d: expected ErrInvalidSignature, got %v", size, err)
		}
	}

	// Invalid base64.
	if err := Verify(pubHandle, data, "2:!!!not-base64!!!", 2, false); !errors.Is(err, ErrDecodeFailed) {
		t.Fatalf("expected ErrDecodeFailed, got %v", err)
	}

	// Invalid / non-canonical / out-of-range key IDs.
	for _, prefix := range []string{"0:", "+2:", "02:", "4:", ":"} {
		if err := Verify(pubHandle, data, prefix+validB64, -1, false); !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("prefix %q: expected ErrInvalidSignature, got %v", prefix, err)
		}
	}

	// Key ID mismatch.
	if err := Verify(pubHandle, data, validHeader, 1, false); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature on key ID mismatch, got %v", err)
	}

	// Modified data.
	modified := append([]byte(nil), data...)
	modified[0] ^= 0x01
	if err := Verify(pubHandle, modified, validHeader, 2, false); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature on modified data, got %v", err)
	}
}

func TestOfficialIETFTinkMLDSA44ECDSAP256Vector(t *testing.T) {
	// Official test vector from IETF draft-ietf-lamps-pq-composite-sigs-14
	// (Appendix E) / tink-go internal/signature/compositemldsa/testing.
	msg, err := hex.DecodeString("54686520717569636b2062726f776e20666f78206a756d7073206f76657220746865206c617a7920646f672e")
	if err != nil {
		t.Fatal(err)
	}
	mldsaSeed, err := hex.DecodeString("c73679c3fe307c7aa1ea2fbd47e401434005b2d35a5a2734cf641ea2a9cbdec5")
	if err != nil {
		t.Fatal(err)
	}
	ecdsaPrivBytes, err := hex.DecodeString("b94e7609a7176abafbd4a34fabae42b091e44d9e46e67fca566c2a188a63c65f")
	if err != nil {
		t.Fatal(err)
	}
	expectedSig, err := hex.DecodeString(
		"2c534dc369f19e41517d27c823a364072029e066699b978029d37ff85d53b568" +
			"03adea45c95272fd6b1572cb455c88b62ee1e5f0734bcce62af1732ba9a34652" +
			"9b6c7352f9dd025677a0fb168de0726a51a6d511e616a574f3209398bfffea8d" +
			"383dfd3964f6127c4ef62230c2fd2652ec3575ede4b472553623449b4ef0f249" +
			"91cc9d6c6a61566d359a0871ee10a477a7259f721c911eae4751cdb399c91887" +
			"b7f3ecef43938264d11eec21c29189074f2a300ed8c930d0372fb71d85e69ebb" +
			"f888ee4a582c190af72379888919ef4110fcc4666b4ffbf0690ee65f8b754059" +
			"b3d03b96f4d881464c98f039ffbf5061b56e2ed2de05ae70c4003d181445b680" +
			"81939b4de8ae330471db408f33a1210d7168b88badcf0a36f964556b5abd8762" +
			"9af35aefc81147b4ffa4b2fad7dc129c429184a28f150674d84c79531c4f8156" +
			"8cd362c30b6f746aa16b0acfe97cbf4bf5f6adf011463680861409f9894dfc62" +
			"375375d321df3ea40b71ce9123311bfa6149124fbaef1ff09d4bdbe3c270c69f" +
			"134a5ff0e5aea04774b912b3744a0d15736f649b5af5083fa0b0de40789779f2" +
			"cc49d1e30ab829d13974e7e5c23aa84a7e78bde394925b770f8ec31e9e0116ad" +
			"43f00dab37db2d3b4da3e11188ef88c000031772efe2cc70552f9849d552b3e7" +
			"31465a6a5cb2db1942b7b8b114f0d268bc9963274fb9f8f00742f12658d9e18c" +
			"bb992a14565dbf4a084263585214f2129a41ce9a625ab174e4fbd6a8f9cdeaa3" +
			"4a2929290115d163f7ab511aa0b2f065ea89e89b37df6a53639a078a2e9eeff1" +
			"fa4261ab3a1e48ea4b8c01f6bec5d8dfad3fdbaf9d1b04cfae26fd32bbb2441e" +
			"c8095781739568ded72c2ce1f6fd482a68a6e469db3254213160f0f428655478" +
			"60d9c33748b1de750c04c54ea32bd83f62f9acf1739bb8056c0494c1e7089952" +
			"60769249e23793db5f5c535d9bb38d88ab66d383631d4bb4fd785bc19fdbb17c" +
			"f3d5210713ebe7a5a2d898dbcf77b9d94bd41437c18c1a0178af4a8383ecebef" +
			"1d489d6a9de188475b0c62457ebe111b3b7ae772fe6d2973671fe7b94caf1da9" +
			"867447910e05c0386a3b034d20c6fb9db00a47dc6eac4f089b3e2e52d4d2ca44" +
			"99171cc7b0f7b7dceaf19b470c1d6751490baeb2bb787a28d94379b5d4e8ac9e" +
			"0b690d61af55cd6d4fd08d23909ec5e197baa7de4b30aabf6019a205e6be44c6" +
			"206f2b075370a621118ffedbea01818b2841d81bf13b54035cabdc55660abdad" +
			"881587a2b8f0c90b491dd10b5ce5f3671dd56594ac7dd490df3def46f4a240dd" +
			"643bad9e85375337d90f73bec72c6faf745ce66ad5f1f649b537054103ca8832" +
			"7737b46a76cfbbe342366360ed5718c71f83dac2919d11917bc93d927342f6c1" +
			"1851b6a1efba3db9bfcf5bf57137c17fdce3afdadc8cae2efb13dc782e7d0862" +
			"4d32fb7b5fb0a07a7186493b41afe60980420b2035b9646a0af01658d5c0c707" +
			"4484d765b01f31c9ec57e20e0baf97f86cb979e6e4f8ef7f581fcee18b3a4bbc" +
			"8286f243be70dc11d7e45651b8d9b8f1794b0c91c98d5c40375178b7de871234" +
			"031a89747b5b234f2d054400f219061ab9e39361ad13f52b9ac23cc2e073724e" +
			"139219a341b59705d4901e4bcb34dfdf79be1258b313f25a2a7ceeca95b0af00" +
			"b9868603ea39285d5629b9b99453c8919c9349d833f283ee6ab4e4d2632c2a38" +
			"8d3409c1c42edac6f774231dc4cde7e80d0bb555c8b32f3eb179acf03ac8c200" +
			"3893401218cdfa0ec6c407bd531f91c4ae9fa4d5009d2f0ed858dd7f07ad00d0" +
			"94595563080eb75081c9c8f1176a4d8a7a76996bb235177029c2229f47052244" +
			"109c09c8deb079fde5fb5cc76ebe99913b9163c892e16a3a4db809240ce25fa5" +
			"52e8e17d1e87052da76bb62151f1dfc59fb6e1827a597dd40a19847157a0299f" +
			"560ed945ca8f63cc3565997303c505b58aac6f14c09de9e943f55f2b5b112812" +
			"7e8bfdeb1862386b26a6fe8f513b6dfab610665f7863920380a1111553cb9d16" +
			"09facf819833051fa022328b08988521cb06c14b1c4bd30b13a321077139de82" +
			"6e71ae3571187f05cbd89ba7b57ae7671447d0b2bb9492713b29e4852dd06e8d" +
			"86a78b0a48c66e2070662b7e8f1690a6c4a527b937b8a3d1801e7627341a7b17" +
			"ba770eb3df21537ad37796da6dc175b48ab98c6ee195678caa10e24843e13cc2" +
			"008c7479f05ff867843c9a008f844d0f06ac6f8a8b3636df746369246484e4a3" +
			"b7d75ba888f7f38d76a3c218b66bbc95d86791adec70ade91d32e3bf71a76d4a" +
			"46bd2bd3778b9989becafdf0b78ecdc6ff3a8fe5cc2940ee3c72c1221fc9845b" +
			"82968b82768f6183679f69968cfb765d2a5b3f1f16e426c1a456611fe3a5301d" +
			"a75457b3dda22f0b003d9221e8d7bbcfae43a91187a13ae60882ac9890da0bc2" +
			"755f15067e5d5f00ad1c17a20149a483b60c990717635d1dc3c49ad3d03ce604" +
			"79ada86f253811c6c01501dc54b603d2063efabe0c1971c045718b56bbbbfebf" +
			"ae978af7468690eb57ea73643d2e711afea96ef44e8b22472b07b25c3ef6b753" +
			"b1ee8c5d88b0dc99dbb01d33dfc1e898b904090cb5c4c878e6f51720c5cf5bc1" +
			"50065af2d11e7b17023165e2e185c3ae44c6d045a04dafd69505ad7c3dea74f4" +
			"7257afa46b397de93197f6169cb82a7aba3507f6567f469e1459ede302d8733b" +
			"5fc42337226bc320aead6b32f71b0ba36f5a4f403ac19e2e4c172b0086107e36" +
			"d1b747c16b17eec4e6560487c2084cb7c0d7992817865a621b1181532ec4af69" +
			"0bdb048608fb737e38942d71b406e5e660d63470b7f8f65db6b4b932e83bc217" +
			"6a1d89112b3352e787715f2d53a3ef94311216001d5f21770598982deeca5c66" +
			"640045f81302630a0d6b62ebe77fbc1ab3fa11e854f526ba32806b31755ec757" +
			"0481c1cf36be1f67e0542631966f94aa4f9fd6020b5e6887f83af29e65adee6b" +
			"5fbb22c7e35a5219fcb83004ed113b2edd20345f3ab4a414db200aaa8519f6cc" +
			"d2be9fbae91c1a56d5a0823ca2b1d7d593a31f85c6946372b9cd65eb340d5630" +
			"00011d9aa4210fdd41714b96897517d345d3621f697148714617ae8c278376f7" +
			"e65acc3275614015982e4472c1e37e3a4eeed0388af04f363cf0696ec4a870b5" +
			"1033f0527e2cf4b9c7943588c2931af4b59614b8df8c0196b4d52823d8e895af" +
			"dc06ae20bfbe90f1c1c7e515d9d7370346384da8f6394700f8dc7989c797abf2" +
			"6a7254eb760369313aca43e9115d52e3a6ac6f13f29ef27e6bf8dc8a1fc124e1" +
			"0a282c333c5a797aaddff2f41c222c3b45464a6d6f8e919399b1c0f1f4ff1e25" +
			"3464789095a0acbbbee6f43c435c5d788892a2b0c6c8c9f2f3fa000000000000" +
			"000000000000000000000000000000000c1e2b3a3044022060de1e100e0ae327" +
			"75bc6715895a2904aa959a043c03340da1817f844e6505c1022034d567287afb" +
			"29f16311919fa48a57c3c7558a4ec542104c69ec35afd79bbf58",
	)
	if err != nil {
		t.Fatal(err)
	}

	mldsaParams, err := mldsa.NewParameters(mldsa.MLDSA44, mldsa.VariantNoPrefix)
	if err != nil {
		t.Fatal(err)
	}
	mldsaPriv, err := mldsa.NewPrivateKey(
		secretdata.NewBytesFromData(mldsaSeed, insecuresecretdataaccess.Token{}),
		0,
		mldsaParams,
	)
	if err != nil {
		t.Fatal(err)
	}

	ecdsaParams, err := newECDSAP256Parameters()
	if err != nil {
		t.Fatal(err)
	}
	ecdsaPriv, err := tinkecdsa.NewPrivateKey(
		secretdata.NewBytesFromData(ecdsaPrivBytes, insecuresecretdataaccess.Token{}),
		0,
		ecdsaParams,
	)
	if err != nil {
		t.Fatal(err)
	}

	compParams, err := newMLDSA44ECDSAP256Parameters()
	if err != nil {
		t.Fatal(err)
	}
	compPriv, err := compositemldsa.NewPrivateKey(mldsaPriv, ecdsaPriv, 0, compParams)
	if err != nil {
		t.Fatal(err)
	}
	privHandle, err := handleFromSingleKey(compPriv)
	if err != nil {
		t.Fatal(err)
	}
	pubHandle, err := privHandle.Public()
	if err != nil {
		t.Fatal(err)
	}

	header := "1:" + base64.StdEncoding.EncodeToString(expectedSig)
	if err := Verify(pubHandle, msg, header, 1, true); err != nil {
		t.Fatalf("official IETF/Tink vector verification failed: %v", err)
	}
}
