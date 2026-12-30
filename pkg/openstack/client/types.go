// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Gardener contributors
//
// SPDX-License-Identifier: Apache-2.0

//go:generate mockgen -destination=mocks/client_mocks.go -package=mocks . Factory,FactoryFactory,Compute,Networking
package client

import (
	"context"

	"github.com/gophercloud/gophercloud/v2"
	"github.com/gophercloud/gophercloud/v2/openstack/compute/v2/keypairs"
	"github.com/gophercloud/gophercloud/v2/openstack/networking/v2/extensions/layer3/routers"
	"github.com/gophercloud/gophercloud/v2/openstack/networking/v2/extensions/security/groups"
	"github.com/gophercloud/gophercloud/v2/openstack/networking/v2/extensions/security/rules"
	"github.com/gophercloud/gophercloud/v2/openstack/networking/v2/networks"
	"github.com/gophercloud/gophercloud/v2/openstack/networking/v2/ports"
	"github.com/gophercloud/gophercloud/v2/openstack/networking/v2/subnets"

	"github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/openstack"
)

// OpenstackClientFactory implements a factory that can construct clients for Openstack services.
type OpenstackClientFactory struct {
	providerClient *gophercloud.ProviderClient
}

// ComputeClient is a client for the Nova service.
type ComputeClient struct {
	client *gophercloud.ServiceClient
}

// NetworkingClient is a client for the Neutron service.
type NetworkingClient struct {
	client *gophercloud.ServiceClient
}

// Option can be passed to Factory implementations to modify the produced clients.
type Option func(opts gophercloud.EndpointOpts) gophercloud.EndpointOpts

// Factory is an interface for constructing OpenStack service clients.
type Factory interface {
	Compute(options ...Option) (Compute, error)
	Networking(options ...Option) (Networking, error)
}

// Compute describes the operations of a client interacting with OpenStack's Compute service.
type Compute interface {
	// KeyPairs
	CreateKeyPair(ctx context.Context, name, publicKey string) (*keypairs.KeyPair, error)
	GetKeyPair(ctx context.Context, name string) (*keypairs.KeyPair, error)
	DeleteKeyPair(ctx context.Context, name string) error
}

// Networking describes the operations of a client interacting with OpenStack's Networking service.
type Networking interface {
	// External Network
	GetExternalNetworkNames(ctx context.Context) ([]string, error)
	GetExternalNetworkByName(ctx context.Context, name string) (*networks.Network, error)
	// Network
	CreateNetwork(ctx context.Context, opts networks.CreateOpts) (*networks.Network, error)
	ListNetwork(ctx context.Context, listOpts networks.ListOpts) ([]networks.Network, error)
	UpdateNetwork(ctx context.Context, networkID string, opts networks.UpdateOpts) (*networks.Network, error)
	GetNetworkByName(ctx context.Context, name string) ([]networks.Network, error)
	GetNetworkByID(ctx context.Context, id string) (*networks.Network, error)
	DeleteNetwork(ctx context.Context, networkID string) error
	// Security Group
	CreateSecurityGroup(ctx context.Context, listOpts groups.CreateOpts) (*groups.SecGroup, error)
	DeleteSecurityGroup(ctx context.Context, groupID string) error
	ListSecurityGroup(ctx context.Context, listOpts groups.ListOpts) ([]groups.SecGroup, error)
	GetSecurityGroup(ctx context.Context, groupID string) (*groups.SecGroup, error)
	GetSecurityGroupByName(ctx context.Context, name string) ([]groups.SecGroup, error)
	// Security Group rules
	CreateRule(ctx context.Context, createOpts rules.CreateOpts) (*rules.SecGroupRule, error)
	DeleteRule(ctx context.Context, ruleID string) error
	// Routers
	GetRouterByID(ctx context.Context, id string) (*routers.Router, error)
	ListRouters(ctx context.Context, listOpts routers.ListOpts) ([]routers.Router, error)
	UpdateRoutesForRouter(ctx context.Context, routes []routers.Route, routerID string) (*routers.Router, error)
	UpdateRouter(ctx context.Context, routerID string, updateOpts routers.UpdateOpts) (*routers.Router, error)
	CreateRouter(ctx context.Context, createOpts routers.CreateOpts) (*routers.Router, error)
	DeleteRouter(ctx context.Context, routerID string) error
	AddRouterInterface(ctx context.Context, routerID string, addOpts routers.AddInterfaceOpts) (*routers.InterfaceInfo, error)
	RemoveRouterInterface(ctx context.Context, routerID string, removeOpts routers.RemoveInterfaceOpts) (*routers.InterfaceInfo, error)
	// Subnets
	CreateSubnet(ctx context.Context, createOpts subnets.CreateOpts) (*subnets.Subnet, error)
	GetSubnetByID(ctx context.Context, id string) (*subnets.Subnet, error)
	ListSubnets(ctx context.Context, listOpts subnets.ListOpts) ([]subnets.Subnet, error)
	UpdateSubnet(ctx context.Context, subnetID string, updateOpts subnets.UpdateOpts) (*subnets.Subnet, error)
	DeleteSubnet(ctx context.Context, subnetID string) error
	// Ports
	GetPort(ctx context.Context, portID string) (*ports.Port, error)
	GetRouterInterfacePort(ctx context.Context, routerID, subnetID string) (*ports.Port, error)
	GetRouterInterfacePortsByNetwork(ctx context.Context, networkID string) ([]ports.Port, error)
}

// FactoryFactory creates instances of Factory.
type FactoryFactory interface {
	// NewFactory creates a new instance of Factory for the given Openstack credentials.
	NewFactory(ctx context.Context, credentials *openstack.Credentials) (Factory, error)
}

// FactoryFactoryFunc is a function that implements FactoryFactory.
type FactoryFactoryFunc func(ctx context.Context, credentials *openstack.Credentials) (Factory, error)

// NewFactory creates a new instance of Factory for the given Openstack credentials.
func (f FactoryFactoryFunc) NewFactory(ctx context.Context, credentials *openstack.Credentials) (Factory, error) {
	return f(ctx, credentials)
}
