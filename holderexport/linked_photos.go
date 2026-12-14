package holderexport

import (
	"context"
	"io"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
	filemodels "github.com/aosanya/mwanachama-backend-files/models"
)

const linkHolder = "holder-export"

type VersionLinks interface {
	Link(ctx context.Context, caller, fileID string, number int) (mwanachamafiles.DownloadLink, error)
	Open(ctx context.Context, token string) (filemodels.Version, io.ReadCloser, error)
}

type LinkedPhotos struct {
	Links VersionLinks
}

func (l LinkedPhotos) Find(ctx context.Context, fileID string) (Photo, error) {
	link, err := l.Links.Link(ctx, linkHolder, fileID, 0)
	if err != nil {
		return Photo{}, ErrPhotoUnavailable
	}
	return Photo{
		FileID:      link.Version.FileID,
		ContentType: link.Version.ContentType,
		Size:        link.Version.Size,
		Open: func(ctx context.Context) (io.ReadCloser, error) {
			_, body, err := l.Links.Open(ctx, link.Token)
			return body, err
		},
	}, nil
}
