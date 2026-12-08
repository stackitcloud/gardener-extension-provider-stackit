// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Gardener contributors
//
// SPDX-License-Identifier: Apache-2.0

package infrastructure

import (
	"context"
	"time"

	extensionscontroller "github.com/gardener/gardener/extensions/pkg/controller"
	"github.com/gardener/gardener/extensions/pkg/controller/infrastructure"
	extensionsv1alpha1 "github.com/gardener/gardener/pkg/apis/extensions/v1alpha1"
	"github.com/gardener/gardener/pkg/controllerutils/reconciler"
	"github.com/go-logr/logr"
	"k8s.io/client-go/util/workqueue"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/controller/infrastructure/openstack"
	"github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/controller/infrastructure/stackit"
	"github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/feature"
)

type actuator struct {
	stackitActuator   infrastructure.Actuator
	openstackActuator infrastructure.Actuator
	rateLimiter       workqueue.TypedRateLimiter[client.ObjectKey]
}

// NewActuator creates a new Actuator that updates the status of the handled Infrastructure resources.
func NewActuator(mgr manager.Manager, customLabelDomain string) infrastructure.Actuator {
	return &actuator{
		stackitActuator:   stackit.NewActuator(mgr, customLabelDomain),
		openstackActuator: openstack.NewActuator(mgr),
		// rateLimiter is needed because we want to wait at least 1 minute on failures: timed-out resources have time to finish creating in
		// the backend so the next reconcile finds them by name, and broken APIs get time to recover.
		// We cant use the normal `options.Controller.RateLimiter` because the AddFinalizer often results in errors which then would unnecessarily increase
		// the creation time. See https://github.com/gardener/gardener/issues/16511
		rateLimiter: workqueue.NewTypedItemExponentialFailureRateLimiter[client.ObjectKey](1*time.Minute, 15*time.Minute),
	}
}

// Reconcile the Infrastructure config.
func (a *actuator) Reconcile(ctx context.Context, log logr.Logger, infra *extensionsv1alpha1.Infrastructure, cluster *extensionscontroller.Cluster) error {
	if feature.UseStackitAPIInfrastructureController(cluster) {
		return a.requeueWithBackOff(a.stackitActuator.Reconcile(ctx, log, infra, cluster), infra)
	}
	return a.requeueWithBackOff(a.openstackActuator.Reconcile(ctx, log, infra, cluster), infra)
}

// Delete the Infrastructure config.
func (a *actuator) Delete(ctx context.Context, log logr.Logger, infra *extensionsv1alpha1.Infrastructure, cluster *extensionscontroller.Cluster) error {
	if feature.UseStackitAPIInfrastructureController(cluster) {
		return a.requeueWithBackOff(a.stackitActuator.Delete(ctx, log, infra, cluster), infra)
	}
	return a.requeueWithBackOff(a.openstackActuator.Delete(ctx, log, infra, cluster), infra)
}

// ForceDelete forcefully deletes the Infrastructure.
func (a *actuator) ForceDelete(ctx context.Context, log logr.Logger, infra *extensionsv1alpha1.Infrastructure, cluster *extensionscontroller.Cluster) error {
	if feature.UseStackitAPIInfrastructureController(cluster) {
		return a.requeueWithBackOff(a.stackitActuator.ForceDelete(ctx, log, infra, cluster), infra)
	}
	return a.requeueWithBackOff(a.openstackActuator.ForceDelete(ctx, log, infra, cluster), infra)
}

// Migrate deletes the k8s infrastructure resources without deleting the corresponding resources in the IaaS provider.
func (a *actuator) Migrate(ctx context.Context, log logr.Logger, infra *extensionsv1alpha1.Infrastructure, cluster *extensionscontroller.Cluster) error {
	if feature.UseStackitAPIInfrastructureController(cluster) {
		return a.requeueWithBackOff(a.stackitActuator.Migrate(ctx, log, infra, cluster), infra)
	}
	return a.requeueWithBackOff(a.openstackActuator.Migrate(ctx, log, infra, cluster), infra)
}

// Restore implements infrastructure.Actuator.
func (a *actuator) Restore(ctx context.Context, log logr.Logger, infra *extensionsv1alpha1.Infrastructure, cluster *extensionscontroller.Cluster) error {
	if feature.UseStackitAPIInfrastructureController(cluster) {
		return a.requeueWithBackOff(a.stackitActuator.Restore(ctx, log, infra, cluster), infra)
	}
	return a.requeueWithBackOff(a.openstackActuator.Restore(ctx, log, infra, cluster), infra)
}

func (a *actuator) requeueWithBackOff(err error, infra *extensionsv1alpha1.Infrastructure) error {
	if err != nil {
		return &reconciler.RequeueAfterError{
			Cause:        err,
			RequeueAfter: a.rateLimiter.When(client.ObjectKeyFromObject(infra)),
		}
	}

	a.rateLimiter.Forget(client.ObjectKeyFromObject(infra))
	return nil
}
