// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Gardener contributors
//
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"

	"github.com/gophercloud/gophercloud/v2"
	"github.com/gophercloud/gophercloud/v2/openstack"
	"github.com/gophercloud/utils/v2/openstack/clientconfig"

	os "github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/openstack"
)

// NewOpenstackClientFromCredentials returns a Factory implementation that can be used to create clients for OpenStack services.
// TODO: respect CloudProfile's requestTimeout for the OpenStack client.
// see https://github.com/kubernetes/cloud-provider-openstack/blob/c44d941cdb5c7fe651f5cb9191d0af23e266c7cb/pkg/openstack/openstack.go#L257
func NewOpenstackClientFromCredentials(ctx context.Context, credentials *os.Credentials) (Factory, error) {
	opts := &clientconfig.ClientOpts{
		AuthInfo: &clientconfig.AuthInfo{
			AuthURL:                     credentials.AuthURL,
			Username:                    credentials.Username,
			Password:                    credentials.Password,
			ProjectName:                 credentials.TenantName,
			DomainName:                  credentials.DomainName,
			ApplicationCredentialID:     credentials.ApplicationCredentialID,
			ApplicationCredentialName:   credentials.ApplicationCredentialName,
			ApplicationCredentialSecret: credentials.ApplicationCredentialSecret,
		},
	}

	config := &tls.Config{
		//nolint:gosec // allow TLS verification. we use our own certificates
		InsecureSkipVerify: credentials.Insecure,
	}
	if len(credentials.CACert) > 0 {
		pool := x509.NewCertPool()
		ok := pool.AppendCertsFromPEM([]byte(credentials.CACert))
		if !ok {
			return nil, fmt.Errorf("failed to load CA Bundle for KeyStone")
		}
		config.RootCAs = pool
	}

	if opts.AuthInfo.ApplicationCredentialSecret != "" {
		opts.AuthType = clientconfig.AuthV3ApplicationCredential
	}

	transport := &http.Transport{Proxy: http.ProxyFromEnvironment, TLSClientConfig: config}
	opts.HTTPClient = &http.Client{
		Transport: transport,
	}

	authOpts, err := clientconfig.AuthOptions(opts)
	if err != nil {
		return nil, err
	}

	// AllowReauth should be set to true if you grant permission for Gophercloud to
	// cache your credentials in memory, and to allow Gophercloud to attempt to
	// re-authenticate automatically if/when your token expires.
	authOpts.AllowReauth = true

	provider, err := openstack.NewClient(authOpts.IdentityEndpoint)
	if err != nil {
		return nil, err
	}

	provider.HTTPClient = *opts.HTTPClient

	err = openstack.Authenticate(ctx, provider, *authOpts)
	if err != nil {
		return nil, err
	}

	provider.UserAgent.Prepend("Gardener Extension for STACKIT provider")

	return &OpenstackClientFactory{
		providerClient: provider,
	}, nil
}

// WithRegion returns an Option that can modify the region a client targets.
func WithRegion(region string) Option {
	return func(opts gophercloud.EndpointOpts) gophercloud.EndpointOpts {
		opts.Region = region
		return opts
	}
}

// Compute returns a Compute client. The client uses Nova v2 API for issuing calls.
func (oc *OpenstackClientFactory) Compute(options ...Option) (Compute, error) {
	eo := gophercloud.EndpointOpts{}
	for _, opt := range options {
		eo = opt(eo)
	}

	client, err := openstack.NewComputeV2(oc.providerClient, eo)
	if err != nil {
		return nil, err
	}

	return &ComputeClient{
		client: client,
	}, nil
}

// Networking returns a Networking client. The client uses Neutron v2 API for issuing calls.
func (oc *OpenstackClientFactory) Networking(options ...Option) (Networking, error) {
	eo := gophercloud.EndpointOpts{}
	for _, opt := range options {
		eo = opt(eo)
	}

	client, err := openstack.NewNetworkV2(oc.providerClient, eo)
	if err != nil {
		return nil, err
	}

	return &NetworkingClient{
		client: client,
	}, nil
}

// IsNotFoundError checks if an error returned by OpenStack is caused by HTTP 404 status code.
func IsNotFoundError(err error) bool {
	if err == nil {
		return false
	}

	if gophercloud.ResponseCodeIs(err, http.StatusNotFound) {
		return true
	}

	return false
}

// IsConflict checks if an error returned by OpenStack is caused by HTTP 409 status code.
func IsConflict(err error) bool {
	if err == nil {
		return false
	}

	if gophercloud.ResponseCodeIs(err, http.StatusConflict) {
		return true
	}

	return false
}

// IgnoreNotFoundError ignore not found error
func IgnoreNotFoundError(err error) error {
	if IsNotFoundError(err) {
		return nil
	}
	return err
}
