package withdrawal

import (
	"context"
	"slices"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"

	"github.com/aosanya/mwanachama-backend-catalog/heldsweep"
)

type HeldCatalog interface {
	ListAllRecordsOfHolder(ctx context.Context, holderID string) ([]catmodels.Record, error)
	EraseRecordsOfHolder(ctx context.Context, holderID string, filePaths ...string) (catmodels.ErasedRecords, error)
}

type HeldCatalogue struct {
	Catalog  HeldCatalog
	FileKeys []string
}

type HeldRecords struct {
	Catalogues []HeldCatalogue
}

func (h HeldRecords) PhotoIDsOfHolder(ctx context.Context, holderID string) ([]string, error) {
	var ids []string
	for _, c := range h.Catalogues {
		records, err := c.Catalog.ListAllRecordsOfHolder(ctx, holderID)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			ids = append(ids, heldsweep.FileIDsIn(r.Doc, c.FileKeys)...)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func (h HeldRecords) EraseRecordsOfHolder(ctx context.Context, holderID string) ([]string, error) {
	var ids []string
	for _, c := range h.Catalogues {
		erased, err := c.Catalog.EraseRecordsOfHolder(ctx, holderID)
		if err != nil {
			return nil, err
		}
		for _, doc := range erased.Docs {
			ids = append(ids, heldsweep.FileIDsIn(doc, c.FileKeys)...)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}
