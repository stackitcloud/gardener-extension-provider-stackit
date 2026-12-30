// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Gardener contributors
//
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"context"

	"github.com/gophercloud/gophercloud/v2/openstack/compute/v2/keypairs"
)

// CreateKeyPair creates an SSH key pair
func (c *ComputeClient) CreateKeyPair(ctx context.Context, name, publicKey string) (*keypairs.KeyPair, error) {
	opts := keypairs.CreateOpts{
		Name:      name,
		PublicKey: publicKey,
	}
	return keypairs.Create(ctx, c.client, opts).Extract()
}

// GetKeyPair gets an SSH key pair by name
func (c *ComputeClient) GetKeyPair(ctx context.Context, name string) (*keypairs.KeyPair, error) {
	keypair, err := keypairs.Get(ctx, c.client, name, nil).Extract()
	return keypair, IgnoreNotFoundError(err)
}

// DeleteKeyPair deletes an SSH key pair by name
func (c *ComputeClient) DeleteKeyPair(ctx context.Context, name string) error {
	return keypairs.Delete(ctx, c.client, name, nil).ExtractErr()
}
