package infraflow

import (
	"context"
	"net/http"

	extensionsv1alpha1 "github.com/gardener/gardener/pkg/apis/extensions/v1alpha1"
	"github.com/go-logr/logr"
	"github.com/gophercloud/gophercloud/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/mock/gomock"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	stackitv1alpha1 "github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/apis/stackit/v1alpha1"
	"github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/controller/infrastructure/openstack/infraflow/access"
	"github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/controller/infrastructure/openstack/infraflow/shared"
	openstackclient "github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/openstack/client"
	mockclient "github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/openstack/client/mocks"
)

var _ = Describe("OpenStack infraflow delete", func() {
	var (
		ctx            context.Context
		ctrl           *gomock.Controller
		mockNetworking *mockclient.MockNetworking
		mockCompute    *mockclient.MockCompute
		fctx           *FlowContext
	)

	BeforeEach(func() {
		ctx = context.Background()
		ctrl = gomock.NewController(GinkgoT())
		mockNetworking = mockclient.NewMockNetworking(ctrl)
		mockCompute = mockclient.NewMockCompute(ctrl)

		scheme := runtime.NewScheme()
		Expect(extensionsv1alpha1.AddToScheme(scheme)).To(Succeed())
		Expect(stackitv1alpha1.AddToScheme(scheme)).To(Succeed())

		infra := &extensionsv1alpha1.Infrastructure{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "infra",
				Namespace: "default",
			},
		}
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(infra).WithStatusSubresource(infra).Build()

		netAccess, err := access.NewNetworkingAccess(ctx, mockNetworking, logr.Discard())
		Expect(err).ToNot(HaveOccurred())

		fctx = &FlowContext{
			log:         logr.Discard(),
			client:      fakeClient,
			infra:       infra,
			state:       shared.NewWhiteboard(),
			networking:  mockNetworking,
			access:      netAccess,
			compute:     mockCompute,
			technicalID: "shoot--foo--bar",
			config:      &stackitv1alpha1.InfrastructureConfig{},
		}
	})

	AfterEach(func() {
		ctrl.Finish()
	})

	It("returns a conflict error recognizable by openstackclient.IsConflict when subnet deletion is blocked by dependencies", func() {
		subnetID := "subnet-123"
		networkID := "net-123"
		fctx.state.Set(IdentifierSubnet, subnetID)
		fctx.state.Set(IdentifierNetwork, networkID)

		mockNetworking.EXPECT().DeleteSubnet(gomock.Any(), subnetID).Return(gophercloud.ErrUnexpectedResponseCode{
			Actual: http.StatusConflict,
		})
		mockNetworking.EXPECT().ListSecurityGroup(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
		mockNetworking.EXPECT().ListRouters(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
		mockNetworking.EXPECT().GetNetworkByName(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
		mockCompute.EXPECT().GetKeyPair(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()

		err := fctx.Delete(ctx)
		Expect(err).To(HaveOccurred())
		Expect(openstackclient.IsConflict(err)).To(BeTrue(), "expected error to be recognized as conflict by openstackclient.IsConflict")
	})
})
