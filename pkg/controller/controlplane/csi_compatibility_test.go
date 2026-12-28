// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Gardener contributors
//
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	resourcesv1alpha1 "github.com/gardener/gardener/pkg/apis/resources/v1alpha1"
	"github.com/gardener/gardener/pkg/client/kubernetes"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/yaml"

	stackitv1alpha1 "github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/apis/stackit/v1alpha1"
	"github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/openstack"
)

type mockRoundTripper struct{}

func (m *mockRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	var body string
	switch req.URL.Path {
	case "/version":
		body = `{"major":"1","minor":"29","gitVersion":"v1.29.0"}`
	case "/api":
		body = `{"kind":"APIVersions","versions":["v1"]}`
	case "/apis":
		body = `{"kind":"APIGroupList","groups":[]}`
	default:
		body = `{"kind":"Status","status":"Failure","message":"Not Found","reason":"NotFound","code":404}`
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader([]byte(body))),
	}, nil
}

var _ = Describe("CompatCSICompatibilityHandler", func() {
	var (
		ctx                context.Context
		fakeClient         client.Client
		handler            *CompatCSICompatibilityHandler
		namespace          string
		config             *rest.Config
		shootVersion       string
		controlPlaneValues map[string]any
	)

	BeforeEach(func() {
		ctx = context.Background()
		namespace = "test-namespace"
		shootVersion = "1.33.5"

		fakeClient = fakeclient.NewClientBuilder().
			WithScheme(kubernetes.SeedScheme).
			Build()

		config = &rest.Config{
			Host:      "https://localhost",
			Transport: &mockRoundTripper{},
		}

		handler, _ = NewCompatCSICompatibilityHandler(fakeClient, config)

		controlPlaneValues = map[string]any{
			"global": map[string]any{
				"genericTokenKubeconfigSecretName": "generic-token-kubeconfig-92e9ae14",
			},
			openstack.CSISTACKITControllerName: map[string]any{
				"foo": "bar",
			},
		}
	})

	Describe("#HandleSeedCSICompatibility", func() {
		Context("when CSICompatibilityMode is DEFAULT", func() {
			It("should delete the managed resource", func() {
				cpConfig := &stackitv1alpha1.ControlPlaneConfig{
					Storage: &stackitv1alpha1.Storage{
						CSI: &stackitv1alpha1.CSI{
							CompatibilityMode: string(stackitv1alpha1.DEFAULT),
						},
					},
				}

				// Create the managed resource and secret beforehand to ensure deletion works
				mr := &resourcesv1alpha1.ManagedResource{
					Name:      csiCompatSeedChartName,
					Namespace: namespace,
				}
				secret := &corev1.Secret{
					Name:      "managedresource-" + csiCompatSeedChartName,
					Namespace: namespace,
				}
				Expect(fakeClient.Create(ctx, mr)).To(Succeed())
				Expect(fakeClient.Create(ctx, secret)).To(Succeed())

				err := handler.HandleSeedCSICompatibility(ctx, namespace, shootVersion, cpConfig, controlPlaneValues)
				Expect(err).NotTo(HaveOccurred())

				// Check deletion
				err = fakeClient.Get(ctx, types.NamespacedName{Name: csiCompatSeedChartName, Namespace: namespace}, mr)
				Expect(err).To(HaveOccurred())
				Expect(apierrors.IsNotFound(err)).To(BeTrue())
			})
		})

		Context("when CSICompatibilityMode is not set", func() {
			It("should delete the managed resource", func() {
				cpConfig := &stackitv1alpha1.ControlPlaneConfig{
					Storage: &stackitv1alpha1.Storage{
						CSI: &stackitv1alpha1.CSI{
							CompatibilityMode: "",
						},
					},
				}

				// Create the managed resource and secret beforehand to ensure deletion works
				mr := &resourcesv1alpha1.ManagedResource{
					Name:      csiCompatSeedChartName,
					Namespace: namespace,
				}
				secret := &corev1.Secret{
					Name:      "managedresource-" + csiCompatSeedChartName,
					Namespace: namespace,
				}
				Expect(fakeClient.Create(ctx, mr)).To(Succeed())
				Expect(fakeClient.Create(ctx, secret)).To(Succeed())

				err := handler.HandleSeedCSICompatibility(ctx, namespace, shootVersion, cpConfig, controlPlaneValues)
				Expect(err).NotTo(HaveOccurred())

				// Check deletion
				err = fakeClient.Get(ctx, types.NamespacedName{Name: csiCompatSeedChartName, Namespace: namespace}, mr)
				Expect(err).To(HaveOccurred())
				Expect(apierrors.IsNotFound(err)).To(BeTrue())
			})
		})

		Context("when CSICompatibilityMode is COMPAT", func() {
			It("should deploy the seed csi compatibility mode", func() {
				cpConfig := &stackitv1alpha1.ControlPlaneConfig{
					Storage: &stackitv1alpha1.Storage{
						CSI: &stackitv1alpha1.CSI{
							CompatibilityMode: string(stackitv1alpha1.COMPAT),
						},
					},
				}

				err := handler.HandleSeedCSICompatibility(ctx, namespace, shootVersion, cpConfig, controlPlaneValues)
				Expect(err).NotTo(HaveOccurred())

				mr := &resourcesv1alpha1.ManagedResource{}
				err = fakeClient.Get(ctx, types.NamespacedName{Name: "stackit-compatibility-chart", Namespace: namespace}, mr)
				Expect(err).NotTo(HaveOccurred())

				deployment := getDeploymentFromSecret(ctx, fakeClient, namespace, "managedresource-"+csiCompatSeedChartName, "stackit-compatibility-csi-driver-controller")
				csiContainer, found := findContainerInPod(&deployment.Spec.Template.Spec, "stackit-csi-driver")
				Expect(found).To(BeTrue(), "stackit-csi-driver container not found")
				Expect(csiContainer.Args).To(ContainElement("--legacy-storage-mode=true"))
				Expect(csiContainer.Args).NotTo(ContainElement("--legacy-volume-creation=false"))

				livenessContainer, found := findContainerInPod(&deployment.Spec.Template.Spec, "stackit-csi-liveness-probe")
				Expect(found).To(BeTrue(), "stackit-csi-liveness-probe container not found")
				Expect(livenessContainer.Args).To(ContainElement("--health-port=9809"))

				cm := getConfigMapFromSecret(ctx, fakeClient, namespace, "managedresource-"+csiCompatSeedChartName)
				Expect(cm.Name).To(Equal("stackit-compatibility-controller-cloud-provider-config"))
				Expect(findCloudProviderConfigMapVolumeName(&deployment.Spec.Template.Spec)).To(Equal("stackit-compatibility-controller-cloud-provider-config"))

				Expect(deploymentExistsInSecret(ctx, fakeClient, namespace, "managedresource-"+csiCompatSeedChartName, "stackit-compatibility-csi-snapshot-controller")).To(BeFalse())
			})
		})

		Context("when CSICompatibilityMode is COMPATBLOCK", func() {
			It("should deploy the seed csi compatibility mode", func() {
				cpConfig := &stackitv1alpha1.ControlPlaneConfig{
					Storage: &stackitv1alpha1.Storage{
						CSI: &stackitv1alpha1.CSI{
							CompatibilityMode: string(stackitv1alpha1.COMPATBLOCK),
						},
					},
				}

				err := handler.HandleSeedCSICompatibility(ctx, namespace, shootVersion, cpConfig, controlPlaneValues)
				Expect(err).NotTo(HaveOccurred())

				mr := &resourcesv1alpha1.ManagedResource{}
				err = fakeClient.Get(ctx, types.NamespacedName{Name: "stackit-compatibility-chart", Namespace: namespace}, mr)
				Expect(err).NotTo(HaveOccurred())

				deployment := getDeploymentFromSecret(ctx, fakeClient, namespace, "managedresource-"+csiCompatSeedChartName, "stackit-compatibility-csi-driver-controller")

				csiContainer, found := findContainerInPod(&deployment.Spec.Template.Spec, "stackit-csi-driver")
				Expect(found).To(BeTrue(), "stackit-csi-driver container not found")
				Expect(csiContainer.Args).To(ContainElement("--legacy-storage-mode=true"))
				Expect(csiContainer.Args).To(ContainElement("--legacy-volume-creation=false"))

				livenessContainer, found := findContainerInPod(&deployment.Spec.Template.Spec, "stackit-csi-liveness-probe")
				Expect(found).To(BeTrue(), "stackit-csi-liveness-probe container not found")
				Expect(livenessContainer.Args).To(ContainElement("--health-port=9809"))

				cm := getConfigMapFromSecret(ctx, fakeClient, namespace, "managedresource-"+csiCompatSeedChartName)
				Expect(cm.Name).To(Equal("stackit-compatibility-controller-cloud-provider-config"))
				Expect(findCloudProviderConfigMapVolumeName(&deployment.Spec.Template.Spec)).To(Equal("stackit-compatibility-controller-cloud-provider-config"))

				Expect(deploymentExistsInSecret(ctx, fakeClient, namespace, "managedresource-"+csiCompatSeedChartName, "stackit-compatibility-csi-snapshot-controller")).To(BeFalse())
			})
		})
	})

	Describe("#HandleShootCSICompatibility", func() {
		Context("when CSICompatibilityMode is DEFAULT", func() {
			It("should delete the managed resource", func() {
				cpConfig := &stackitv1alpha1.ControlPlaneConfig{
					Storage: &stackitv1alpha1.Storage{
						CSI: &stackitv1alpha1.CSI{
							CompatibilityMode: string(stackitv1alpha1.DEFAULT),
						},
					},
				}

				// Create the managed resource and secret beforehand to ensure deletion works
				mr := &resourcesv1alpha1.ManagedResource{
					Name:      csiCompatShootChartName,
					Namespace: namespace,
				}
				secret := &corev1.Secret{
					Name:      "managedresource-" + csiCompatShootChartName,
					Namespace: namespace,
				}
				Expect(fakeClient.Create(ctx, mr)).To(Succeed())
				Expect(fakeClient.Create(ctx, secret)).To(Succeed())

				err := handler.HandleShootCSICompatibility(ctx, namespace, shootVersion, cpConfig, controlPlaneValues)
				Expect(err).NotTo(HaveOccurred())

				// Check deletion
				err = fakeClient.Get(ctx, types.NamespacedName{Name: csiCompatShootChartName, Namespace: namespace}, mr)
				Expect(apierrors.IsNotFound(err)).To(BeTrue())
			})
		})

		Context("when CSICompatibilityMode is not set", func() {
			It("should delete the managed resource", func() {
				cpConfig := &stackitv1alpha1.ControlPlaneConfig{
					Storage: &stackitv1alpha1.Storage{
						CSI: &stackitv1alpha1.CSI{
							CompatibilityMode: "",
						},
					},
				}

				// Create the managed resource and secret beforehand to ensure deletion works
				mr := &resourcesv1alpha1.ManagedResource{
					Name:      csiCompatShootChartName,
					Namespace: namespace,
				}
				secret := &corev1.Secret{
					Name:      "managedresource-" + csiCompatShootChartName,
					Namespace: namespace,
				}
				Expect(fakeClient.Create(ctx, mr)).To(Succeed())
				Expect(fakeClient.Create(ctx, secret)).To(Succeed())

				err := handler.HandleShootCSICompatibility(ctx, namespace, shootVersion, cpConfig, controlPlaneValues)
				Expect(err).NotTo(HaveOccurred())

				// Check deletion
				err = fakeClient.Get(ctx, types.NamespacedName{Name: csiCompatShootChartName, Namespace: namespace}, mr)
				Expect(apierrors.IsNotFound(err)).To(BeTrue())
			})
		})

		Context("when CSICompatibilityMode is COMPAT", func() {
			It("should deploy the shoot csi compatibility mode with blockLegacyCreation = false", func() {
				cpConfig := &stackitv1alpha1.ControlPlaneConfig{
					Storage: &stackitv1alpha1.Storage{
						CSI: &stackitv1alpha1.CSI{
							CompatibilityMode: string(stackitv1alpha1.COMPAT),
						},
					},
				}

				err := handler.HandleShootCSICompatibility(ctx, namespace, shootVersion, cpConfig, controlPlaneValues)
				Expect(err).NotTo(HaveOccurred())

				mr := &resourcesv1alpha1.ManagedResource{}
				err = fakeClient.Get(ctx, types.NamespacedName{Name: csiCompatShootChartName, Namespace: namespace}, mr)
				Expect(err).NotTo(HaveOccurred())

				ds := getDaemonSetFromSecret(ctx, fakeClient, namespace, "managedresource-"+csiCompatShootChartName)

				csiContainer, found := findContainerInPod(&ds.Spec.Template.Spec, "csi-driver-stackit")
				Expect(found).To(BeTrue(), "csi-driver-stackit container not found")
				Expect(csiContainer.Args).To(ContainElement("--legacy-storage-mode=true"))
				Expect(csiContainer.Args).NotTo(ContainElement("--legacy-volume-creation=false"))

				livenessContainer, found := findContainerInPod(&ds.Spec.Template.Spec, "csi-liveness-probe")
				Expect(found).To(BeTrue(), "csi-liveness-probe container not found")
				Expect(livenessContainer.Args).To(ContainElement("--health-port=9909"))

				Expect(ds.Spec.Template.Annotations).To(HaveKeyWithValue("node.gardener.cloud/wait-for-csi-node-openstack", openstack.CSIStorageProvisioner))
				Expect(ds.Spec.Template.Annotations).NotTo(HaveKey("node.gardener.cloud/wait-for-csi-node-stackit"))

				cm := getConfigMapFromSecret(ctx, fakeClient, namespace, "managedresource-"+csiCompatShootChartName)
				Expect(cm.Name).To(Equal("stackit-compatibility-node-cloud-provider-config"))
				Expect(findCloudProviderConfigMapVolumeName(&ds.Spec.Template.Spec)).To(Equal("stackit-compatibility-node-cloud-provider-config"))
			})
		})

		Context("when CSICompatibilityMode is COMPATBLOCK", func() {
			It("should deploy the shoot csi compatibility mode with blockLegacyCreation = true", func() {
				cpConfig := &stackitv1alpha1.ControlPlaneConfig{
					Storage: &stackitv1alpha1.Storage{
						CSI: &stackitv1alpha1.CSI{
							CompatibilityMode: string(stackitv1alpha1.COMPATBLOCK),
						},
					},
				}

				values := map[string]any{
					"global": map[string]any{
						"genericTokenKubeconfigSecretName": "generic-token-kubeconfig-92e9ae14",
					},
					openstack.CSISTACKITControllerName: map[string]any{
						"foo": "bar",
					},
				}

				err := handler.HandleShootCSICompatibility(ctx, namespace, shootVersion, cpConfig, values)
				Expect(err).NotTo(HaveOccurred())

				mr := &resourcesv1alpha1.ManagedResource{}
				err = fakeClient.Get(ctx, types.NamespacedName{Name: csiCompatShootChartName, Namespace: namespace}, mr)
				Expect(err).NotTo(HaveOccurred())

				ds := getDaemonSetFromSecret(ctx, fakeClient, namespace, "managedresource-"+csiCompatShootChartName)

				csiContainer, found := findContainerInPod(&ds.Spec.Template.Spec, "csi-driver-stackit")
				Expect(found).To(BeTrue(), "csi-driver-stackit container not found")
				Expect(csiContainer.Args).To(ContainElement("--legacy-storage-mode=true"))

				livenessContainer, found := findContainerInPod(&ds.Spec.Template.Spec, "csi-liveness-probe")
				Expect(found).To(BeTrue(), "csi-liveness-probe container not found")
				Expect(livenessContainer.Args).To(ContainElement("--health-port=9909"))

				Expect(ds.Spec.Template.Annotations).To(HaveKeyWithValue("node.gardener.cloud/wait-for-csi-node-openstack", openstack.CSIStorageProvisioner))
				Expect(ds.Spec.Template.Annotations).NotTo(HaveKey("node.gardener.cloud/wait-for-csi-node-stackit"))

				cm := getConfigMapFromSecret(ctx, fakeClient, namespace, "managedresource-"+csiCompatShootChartName)
				Expect(cm.Name).To(Equal("stackit-compatibility-node-cloud-provider-config"))
				Expect(findCloudProviderConfigMapVolumeName(&ds.Spec.Template.Spec)).To(Equal("stackit-compatibility-node-cloud-provider-config"))
			})
		})
	})
})

func getDaemonSetFromSecret(ctx context.Context, fakeClient client.Client, namespace string, secretNamePrefix string) *appsv1.DaemonSet {
	GinkgoHelper()
	secretList := &corev1.SecretList{}
	Expect(fakeClient.List(ctx, secretList, client.InNamespace(namespace))).To(Succeed())
	var matchedSecret *corev1.Secret
	var names []string
	for _, s := range secretList.Items {
		names = append(names, s.Name)
		if strings.HasPrefix(s.Name, secretNamePrefix) {
			matchedSecret = &s
			break
		}
	}

	if matchedSecret == nil {
		Fail(fmt.Sprintf("Secret starting with prefix %s not found. Found secrets: %v", secretNamePrefix, names))
		return nil // will never be reached, but makes the linter very happy
	}

	for _, data := range matchedSecret.Data {
		docs := bytes.SplitSeq(data, []byte("\n---"))
		for doc := range docs {
			if bytes.Contains(doc, []byte("kind: DaemonSet")) {
				ds := &appsv1.DaemonSet{}
				Expect(yaml.Unmarshal(doc, ds)).To(Succeed())
				return ds
			}
		}
	}
	Fail("DaemonSet not found in secret " + matchedSecret.Name)
	return nil
}

func getDeploymentFromSecret(ctx context.Context, fakeClient client.Client, namespace string, secretName string, deploymentName string) *appsv1.Deployment {
	GinkgoHelper()
	secretList := &corev1.SecretList{}
	Expect(fakeClient.List(ctx, secretList, client.InNamespace(namespace))).To(Succeed())
	var matchedSecret *corev1.Secret
	var names []string
	for _, s := range secretList.Items {
		names = append(names, s.Name)
		if strings.HasPrefix(s.Name, secretName) {
			matchedSecret = &s
			break
		}
	}

	if matchedSecret == nil {
		Fail(fmt.Sprintf("Secret starting with prefix %s not found. Found secrets: %v", secretName, names))
		return nil // will never be reached, but makes the linter very happy
	}

	for _, data := range matchedSecret.Data {
		docs := bytes.SplitSeq(data, []byte("\n---"))
		for doc := range docs {
			if bytes.Contains(doc, []byte("kind: Deployment")) {
				deployment := &appsv1.Deployment{}
				Expect(yaml.Unmarshal(doc, deployment)).To(Succeed())
				if deployment.Name == deploymentName {
					return deployment
				}
			}
		}
	}
	Fail(fmt.Sprintf("Deployment %s not found in secret %s", deploymentName, matchedSecret.Name))
	return nil // will never be reached, but makes the linter very happy
}

func deploymentExistsInSecret(ctx context.Context, fakeClient client.Client, namespace string, secretNamePrefix string, deploymentName string) bool {
	GinkgoHelper()
	secretList := &corev1.SecretList{}
	Expect(fakeClient.List(ctx, secretList, client.InNamespace(namespace))).To(Succeed())
	for _, s := range secretList.Items {
		if !strings.HasPrefix(s.Name, secretNamePrefix) {
			continue
		}
		for _, data := range s.Data {
			for doc := range bytes.SplitSeq(data, []byte("\n---")) {
				if bytes.Contains(doc, []byte("kind: Deployment")) {
					deployment := &appsv1.Deployment{}
					Expect(yaml.Unmarshal(doc, deployment)).To(Succeed())
					if deployment.Name == deploymentName {
						return true
					}
				}
			}
		}
	}
	return false
}

func findContainerInPod(podSpec *corev1.PodSpec, name string) (*corev1.Container, bool) {
	for i := range podSpec.Containers {
		if podSpec.Containers[i].Name == name {
			return &podSpec.Containers[i], true
		}
	}
	return nil, false
}

func getConfigMapFromSecret(ctx context.Context, fakeClient client.Client, namespace string, secretNamePrefix string) *corev1.ConfigMap {
	GinkgoHelper()
	secretList := &corev1.SecretList{}
	Expect(fakeClient.List(ctx, secretList, client.InNamespace(namespace))).To(Succeed())
	for _, s := range secretList.Items {
		if !strings.HasPrefix(s.Name, secretNamePrefix) {
			continue
		}
		for _, data := range s.Data {
			for doc := range bytes.SplitSeq(data, []byte("\n---")) {
				if bytes.Contains(doc, []byte("kind: ConfigMap")) {
					cm := &corev1.ConfigMap{}
					Expect(yaml.Unmarshal(doc, cm)).To(Succeed())
					return cm
				}
			}
		}
	}
	Fail(fmt.Sprintf("ConfigMap not found in secret with prefix %s", secretNamePrefix))
	return nil
}

func findCloudProviderConfigMapVolumeName(podSpec *corev1.PodSpec) string {
	GinkgoHelper()
	for _, v := range podSpec.Volumes {
		if v.Name == "cloud-provider-config" && v.ConfigMap != nil {
			return v.ConfigMap.Name
		}
	}
	Fail(`ConfigMap volume "cloud-provider-config" not found in pod spec`)
	return ""
}
