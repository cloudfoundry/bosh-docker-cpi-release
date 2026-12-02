package stemcell

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/cloudfoundry/bosh-cpi-go/apiv1"
	bosherr "github.com/cloudfoundry/bosh-utils/errors"
	boshlog "github.com/cloudfoundry/bosh-utils/logger"
	boshsys "github.com/cloudfoundry/bosh-utils/system"
	boshuuid "github.com/cloudfoundry/bosh-utils/uuid"
	dkrimages "github.com/docker/docker/api/types/image"
	dkrclient "github.com/docker/docker/client"
)

type FSImporter struct {
	dkrClient *dkrclient.Client

	fs      boshsys.FileSystem
	uuidGen boshuuid.Generator

	logTag string
	logger boshlog.Logger
}

func NewFSImporter(
	dkrClient *dkrclient.Client,
	fs boshsys.FileSystem,
	uuidGen boshuuid.Generator,
	logger boshlog.Logger,
) FSImporter {
	return FSImporter{
		dkrClient: dkrClient,

		fs:      fs,
		uuidGen: uuidGen,

		logTag: "FSImporter",
		logger: logger,
	}
}

func (i FSImporter) ImportFromPath(imagePath string, cloudProps apiv1.StemcellCloudProps) (Stemcell, error) {
	i.logger.Debug(i.logTag, "Importing stemcell from path '%s'", imagePath)

	arch, err := dockerArchitecture(cloudProps)
	if err != nil {
		return nil, err
	}

	id, err := i.uuidGen.Generate()
	if err != nil {
		return nil, bosherr.WrapError(err, "Generating stemcell id")
	}

	id = "img-" + id

	file, err := i.fs.OpenFile(imagePath, os.O_RDONLY, os.ModeDir)
	if err != nil {
		return nil, bosherr.WrapErrorf(err, "Opening image archive '%s'", imagePath)
	}

	defer file.Close() //nolint:errcheck

	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return nil, bosherr.WrapErrorf(err, "Reading image archive '%s'", imagePath)
	}

	src := dkrimages.ImportSource{
		Source:     gzipReader,
		SourceName: "-",
	}

	opts := dkrimages.ImportOptions{
		Message:  "bosh",
		Tag:      id,
		Platform: "linux/" + arch,
	}

	repo := "bosh.io/stemcells"

	responseBody, err := i.dkrClient.ImageImport(context.TODO(), src, repo, opts)
	if err != nil {
		return nil, bosherr.WrapErrorf(err, "Starting image import")
	}

	defer responseBody.Close() //nolint:errcheck

	i.logger.Debug(i.logTag, "Waiting for import to finish")

	dec := json.NewDecoder(responseBody)

	for {
		var jm dockerJSONMessage

		err := dec.Decode(&jm)
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, bosherr.WrapErrorf(err, "Decoding event from importing")
		}

		if jm.Error != nil {
			return nil, bosherr.WrapErrorf(jm.Error.Error(), "Importing error event")
		}
	}

	i.logger.Debug(i.logTag, "Imported stemcell from path '%s'", imagePath)

	cid := repo + ":" + id

	return NewImage(apiv1.NewStemcellCID(cid), i.dkrClient, i.logger), nil
}

// dockerArchitecture maps the stemcell's cloud_properties.architecture to
// Docker's. Stemcells that do not declare one are amd64.
func dockerArchitecture(cloudProps apiv1.StemcellCloudProps) (string, error) {
	var props struct {
		Architecture string `json:"architecture"`
	}

	err := cloudProps.As(&props)
	if err != nil {
		return "", bosherr.WrapError(err, "Unmarshaling stemcell cloud properties")
	}

	switch props.Architecture {
	case "", "x86_64":
		return "amd64", nil
	case "aarch64":
		return "arm64", nil
	default:
		return "", bosherr.Errorf("Unsupported stemcell architecture '%s'", props.Architecture)
	}
}

// todo should be in docker client?
type dockerJSONMessage struct {
	Error *dockerJSONError `json:"errorDetail,omitempty"`
}

type dockerJSONError struct {
	Code    int    `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

func (e dockerJSONError) Error() error {
	return fmt.Errorf("%s (%d)", e.Message, e.Code)
}
