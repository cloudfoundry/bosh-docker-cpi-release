package vm

import (
	"github.com/cloudfoundry/bosh-cpi-go/apiv1"
	boshlog "github.com/cloudfoundry/bosh-utils/logger"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Container.restartByRecreating", func() {
	var docker *fakeDockerAPI

	BeforeEach(func() {
		docker = newFakeDockerAPI()
		DeferCleanup(docker.server.Close)
		DeferCleanup(func() { Expect(docker.err()).NotTo(HaveOccurred()) })
	})

	It("leaves the platform to the stemcell image", func() {
		container := NewContainer(apiv1.NewVMCID("container-id"), docker.client(), nil,
			boshlog.NewLogger(boshlog.LevelNone))

		// As for attaching a disk. Fails at ContainerStart by design of the fake.
		err := container.restartByRecreating(apiv1.NewDiskCID("disk-id"), "/warden-cpi-dev/disk-id")
		Expect(err).To(MatchError(ContainSubstring("Starting container")))

		Expect(docker.containerCreate).NotTo(BeEmpty())
		Expect(docker.containerCreatePlatform).To(BeEmpty())
	})
})
