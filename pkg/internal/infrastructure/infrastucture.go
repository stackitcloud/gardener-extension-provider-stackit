// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Gardener contributors
//
// SPDX-License-Identifier: Apache-2.0

package infrastructure

import (
	"context"
	"fmt"
	"net"

	extensionsv1alpha1 "github.com/gardener/gardener/pkg/apis/extensions/v1alpha1"
	"github.com/gophercloud/gophercloud/v2/openstack/networking/v2/extensions/layer3/routers"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	stackitv1alpha1 "github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/apis/stackit/v1alpha1"
	openstackclient "github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/openstack/client"
)

// StatusTypeMeta is the TypeMeta of the InfrastructureStatus
var StatusTypeMeta = metav1.TypeMeta{
	APIVersion: stackitv1alpha1.SchemeGroupVersion.String(),
	Kind:       "InfrastructureStatus",
}

// CleanupKubernetesRoutes deletes all routes from the router which have a nextHop in the subnet.
func CleanupKubernetesRoutes(ctx context.Context, client openstackclient.Networking, routerID, workers string) error {
	router, err := client.GetRouterByID(ctx, routerID)
	if err != nil {
		return err
	}

	if router == nil {
		return nil
	}

	routes := []routers.Route{}
	_, workersNet, err := net.ParseCIDR(workers)
	if err != nil {
		return err
	}

	for _, route := range router.Routes {
		ipNode, _, err := net.ParseCIDR(route.NextHop + "/32")
		if err != nil {
			return err
		}
		if !workersNet.Contains(ipNode) {
			routes = append(routes, route)
		}
	}

	// return early if no changes were made
	if len(router.Routes) == len(routes) {
		return nil
	}

	if _, err := client.UpdateRoutesForRouter(ctx, routes, routerID); err != nil {
		return err
	}
	return nil
}

// WorkersCIDR determines the Workers CIDR from the given InfrastructureConfig.
func WorkersCIDR(config *stackitv1alpha1.InfrastructureConfig) string {
	if config == nil {
		return ""
	}

	workersCIDR := config.Networks.Workers
	// Backwards compatibility - remove this code in a future version.
	if workersCIDR == "" {
		//nolint:staticcheck // SA1019: deprecated will be removed later
		workersCIDR = config.Networks.Worker
	}

	return workersCIDR
}

// PatchProviderStatusAndState patches the infrastructure status with the given provider specific status and state.
func PatchProviderStatusAndState(
	ctx context.Context,
	runtimeClient client.Client,
	infra *extensionsv1alpha1.Infrastructure,
	status *stackitv1alpha1.InfrastructureStatus,
	nodesCIDR *string,
	egressCIDRs []string,
	state *runtime.RawExtension,
) error {
	patch := client.MergeFrom(infra.DeepCopy())
	if status != nil {
		infra.Status.ProviderStatus = &runtime.RawExtension{Object: status}
		infra.Status.NodesCIDR = nodesCIDR
		infra.Status.EgressCIDRs = egressCIDRs
	}

	if state != nil {
		infra.Status.State = state
	}

	// do not make a patch request if nothing has changed.
	if data, err := patch.Data(infra); err != nil {
		return fmt.Errorf("failed getting patch data for infra %s: %w", infra.Name, err)
	} else if string(data) == `{}` {
		return nil
	}

	return runtimeClient.Status().Patch(ctx, infra, patch)
}
