package holderexport

import (
	"context"
	"io"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	filemodels "github.com/aosanya/mwanachama-backend-files/models"
)

type HolderLister interface {
	ListRecordsOfHolder(ctx context.Context, subjectID, holderID, scopeID string) ([]catmodels.Record, error)
}

type CatalogRecords struct {
	Catalog  HolderLister
	Subjects []string
}

func (c CatalogRecords) ListRecords(ctx context.Context, holderID string) ([]catmodels.Record, error) {
	var out []catmodels.Record
	for _, subject := range c.Subjects {
		records, err := c.Catalog.ListRecordsOfHolder(ctx, subject, holderID, "")
		if err != nil {
			return nil, err
		}
		out = append(out, records...)
	}
	return out, nil
}

type HolderAllLister interface {
	ListAllRecordsOfHolder(ctx context.Context, holderID string) ([]catmodels.Record, error)
}

type HeldRecords struct {
	Catalogues []HolderAllLister
}

func (h HeldRecords) ListRecords(ctx context.Context, holderID string) ([]catmodels.Record, error) {
	var out []catmodels.Record
	for _, catalogue := range h.Catalogues {
		records, err := catalogue.ListAllRecordsOfHolder(ctx, holderID)
		if err != nil {
			return nil, err
		}
		out = append(out, records...)
	}
	return out, nil
}

type FileReader interface {
	GetFile(ctx context.Context, fileID string) (filemodels.File, error)
	ListVersions(ctx context.Context, fileID string) ([]filemodels.Version, error)
}

type ByteReader interface {
	Get(ctx context.Context, key string) (io.ReadCloser, error)
}

type FilePhotos struct {
	Files FileReader
	Bytes ByteReader
}

func (f FilePhotos) Find(ctx context.Context, fileID string) (Photo, error) {
	file, err := f.Files.GetFile(ctx, fileID)
	if err != nil {
		return Photo{}, ErrPhotoUnavailable
	}
	versions, err := f.Files.ListVersions(ctx, fileID)
	if err != nil {
		return Photo{}, ErrPhotoUnavailable
	}
	for _, v := range versions {
		if v.Number == file.CurrentVersion {
			return f.photoOf(v), nil
		}
	}
	return Photo{}, ErrPhotoUnavailable
}

func (f FilePhotos) photoOf(v filemodels.Version) Photo {
	return Photo{
		FileID:      v.FileID,
		ContentType: v.ContentType,
		Size:        v.Size,
		Open:        func(ctx context.Context) (io.ReadCloser, error) { return f.Bytes.Get(ctx, v.StorageKey) },
	}
}
