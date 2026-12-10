package infraflow

import (
	"context"
	"net/http"

	extensionscontroller "github.com/gardener/gardener/extensions/pkg/controller"
	extensionsv1alpha1 "github.com/gardener/gardener/pkg/apis/extensions/v1alpha1"
	"github.com/go-logr/logr"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stackitcloud/stackit-sdk-go/core/oapierror"
	"go.uber.org/mock/gomock"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	stackitv1alpha1 "github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/apis/stackit/v1alpha1"
	"github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/controller/infrastructure/openstack/infraflow/shared"
	stackitclient "github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/stackit/client"
	mockclient "github.com/stackitcloud/gardener-extension-provider-stackit/v2/pkg/stackit/client/mock"
)

var _ = Describe("STACKIT infraflow delete", func() {
	var (
		ctx      context.Context
		ctrl     *gomock.Controller
		mockIaaS *mockclient.MockIaaSClient
		fctx     *FlowContext
	)

	BeforeEach(func() {
		ctx = context.Background()
		ctrl = gomock.NewController(GinkgoT())
		mockIaaS = mockclient.NewMockIaaSClient(ctrl)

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

		cluster := &extensionscontroller.Cluster{
			ObjectMeta: metav1.ObjectMeta{
				Name: "shoot--foo--bar",
			},
		}

		fctx = &FlowContext{
			log:         logr.Discard(),
			client:      fakeClient,
			infra:       infra,
			cluster:     cluster,
			state:       shared.NewWhiteboard(),
			iaasClient:  mockIaaS,
			technicalID: "shoot--foo--bar",
			config:      &stackitv1alpha1.InfrastructureConfig{},
		}
	})

	AfterEach(func() {
		ctrl.Finish()
	})

	It("returns a conflict error recognizable by stackitclient.IsConflict when network deletion is blocked by dependencies", func() {
		networkID := "net-123"
		fctx.state.Set(IdentifierNetwork, networkID)

		mockIaaS.EXPECT().DeleteNetwork(gomock.Any(), networkID).Return(&oapierror.GenericOpenAPIError{
			StatusCode:   http.StatusConflict,
			ErrorMessage: "409 Conflict",
		})
		mockIaaS.EXPECT().GetSecurityGroupById(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
		mockIaaS.EXPECT().GetSecurityGroupByName(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
		mockIaaS.EXPECT().GetKeypair(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()

		err := fctx.Delete(ctx)
		Expect(err).To(HaveOccurred())
		Expect(stackitclient.IsConflict(err)).To(BeTrue(), "expected error to be recognized as conflict by stackitclient.IsConflict")
	})
})
