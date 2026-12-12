// Copyright (c) 2026 The Brave Authors. All rights reserved.
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package kms

import (
	"context"
	"flag"

	"github.com/tink-crypto/tink-go-awskms/v3/integration/awskms"
	"github.com/tink-crypto/tink-go/v2/tink"
)

type Flags struct {
	KeyURI         string
	AWSCredentials string
}

func (f *Flags) Register(fs *flag.FlagSet, uriUsage string) {
	fs.StringVar(&f.KeyURI, "kms_key_uri", "", uriUsage)
	fs.StringVar(&f.AWSCredentials, "aws_credentials", "", "optional AWS credentials file path")
}

// LoadAEAD returns an AWS KMS AEAD when KeyURI is non-empty, or nil otherwise.
func (f *Flags) LoadAEAD() (tink.AEAD, error) {
	if f.KeyURI == "" {
		return nil, nil
	}
	return NewAWSKMSAEAD(f.KeyURI, f.AWSCredentials)
}

// NewAWSKMSAEAD creates a Tink AEAD backed by AWS KMS for envelope-encrypting
// or decrypting Tink keysets.
func NewAWSKMSAEAD(kmsKeyURI, credentialsPath string) (tink.AEAD, error) {
	var opts []awskms.ClientOption
	if credentialsPath != "" {
		opts = append(opts, awskms.WithCredentialPath(credentialsPath))
	}
	client, err := awskms.NewClientWithOptions(context.Background(), kmsKeyURI, opts...)
	if err != nil {
		return nil, err
	}
	return client.GetAEAD(kmsKeyURI)
}
