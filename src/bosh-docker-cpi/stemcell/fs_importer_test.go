package stemcell_test

import (
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	"github.com/cloudfoundry/bosh-cpi-go/apiv1"
	boshlog "github.com/cloudfoundry/bosh-utils/logger"
	boshsys "github.com/cloudfoundry/bosh-utils/system"
	dkrclient "github.com/docker/docker/client"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	bstem "bosh-docker-cpi/stemcell"
)

type stubUUIDGen struct{}

func (stubUUIDGen) Generate() (string, error) { return "uuid", nil }

var _ = Describe("FSImporter", func() {
	var platforms chan string // of each image import the fake Docker API received

	importWith := func(cloudProps string) error {
		docker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			platforms <- r.URL.Query().Get("platform")
		}))
		DeferCleanup(docker.Close)

		dkrClient, err := dkrclient.NewClientWithOpts(
			dkrclient.WithHost("tcp://"+strings.TrimPrefix(docker.URL, "http://")),
			dkrclient.WithVersion("1.44"),
		)
		Expect(err).NotTo(HaveOccurred())

		imagePath := filepath.Join(GinkgoT().TempDir(), "image")
		image, err := os.Create(imagePath)
		Expect(err).NotTo(HaveOccurred())
		Expect(gzip.NewWriter(image).Close()).To(Succeed())
		Expect(image.Close()).To(Succeed())

		logger := boshlog.NewLogger(boshlog.LevelNone)
		importer := bstem.NewFSImporter(dkrClient, boshsys.NewOsFileSystem(logger), stubUUIDGen{}, logger)
		_, err = importer.ImportFromPath(imagePath, apiv1.CloudPropsImpl{RawMessage: json.RawMessage(cloudProps)})
		return err
	}

	BeforeEach(func() {
		platforms = make(chan string, 1)
	})

	DescribeTable("imports the image for the stemcell's architecture",
		func(cloudProps string, platform string) {
			Expect(importWith(cloudProps)).To(Succeed())
			Expect(platforms).To(Receive(Equal(platform)))
		},
		Entry("aarch64", `{"architecture": "aarch64"}`, "linux/arm64"),
		Entry("x86_64", `{"architecture": "x86_64"}`, "linux/amd64"),
		Entry("none, as amd64", `{}`, "linux/amd64"),
	)

	It("rejects an unknown architecture without importing anything", func() {
		Expect(importWith(`{"architecture": "ppc64le"}`)).To(
			MatchError(ContainSubstring("Unsupported stemcell architecture 'ppc64le'")))
		Expect(platforms).NotTo(Receive())
	})
})
