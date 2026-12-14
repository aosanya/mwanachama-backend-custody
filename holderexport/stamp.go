package holderexport

import (
	"context"
	"encoding/json"
	"time"
)

const (
	ExportedAtField = "exported_at"
	stampLayout     = "2006-01-02T15:04:05Z"
)

func stampedDoc(doc string, at time.Time) (string, error) {
	root := map[string]any{}
	if doc != "" {
		if err := json.Unmarshal([]byte(doc), &root); err != nil {
			return "", err
		}
	}
	root[ExportedAtField] = at.UTC().Format(stampLayout)
	out, err := json.Marshal(root)
	return string(out), err
}

func (d Deps) stampExported(ctx context.Context, delivered []resolved, at time.Time) {
	stamped := map[string]bool{}
	for _, r := range delivered {
		if stamped[r.record.ID] {
			continue
		}
		stamped[r.record.ID] = true
		doc, err := stampedDoc(r.record.Doc, at)
		if err != nil {
			continue
		}
		r.record.Doc = doc
		_, _ = d.Writer.PutRecord(ctx, r.record)
	}
}
