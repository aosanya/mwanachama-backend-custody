package holderexport

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"mime"
	"time"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"
)

type recordOut struct {
	Scope       string          `json:"scope"`
	Doc         json.RawMessage `json:"doc"`
	CreatedAt   string          `json:"created_at"`
	LastUpdated string          `json:"last_updated"`
	Changes     string          `json:"changes"`
}

type manifest struct {
	Format     int            `json:"format"`
	HolderID   string         `json:"holder_id"`
	InstanceID string         `json:"instance_id"`
	StartedAt  string         `json:"started_at"`
	ExportedBy string         `json:"exported_by"`
	Counts     map[string]int `json:"counts"`
	Photos     []photoRef     `json:"photos"`
	Left       []photoRef     `json:"photos_left_out"`
	Until      string         `json:"until,omitempty"`
}

func rawDoc(doc string) json.RawMessage {
	if json.Valid([]byte(doc)) {
		return json.RawMessage(doc)
	}
	quoted, _ := json.Marshal(doc)
	return quoted
}

func recordsByKind(records []catmodels.Record) (map[string][]recordOut, map[string]int) {
	byKind := map[string][]recordOut{}
	counts := map[string]int{}
	for _, r := range records {
		byKind[r.SubjectID] = append(byKind[r.SubjectID], recordOut{r.ScopeID, rawDoc(r.Doc), r.CreatedAt, r.LastUpdated, r.Changes})
		counts[r.SubjectID]++
	}
	return byKind, counts
}

func extension(contentType string) string {
	media, _, _ := mime.ParseMediaType(contentType)
	if media == "image/jpeg" {
		return ".jpg"
	}
	exts, _ := mime.ExtensionsByType(media)
	if len(exts) > 0 {
		return exts[0]
	}
	return ".bin"
}

func writeJSON(z *zip.Writer, name string, v any) error {
	w, err := z.Create(name)
	if err != nil {
		return err
	}
	return json.NewEncoder(w).Encode(v)
}

func copyPhoto(ctx context.Context, z *zip.Writer, r resolved) error {
	rc, err := r.photo.Open(ctx)
	if err != nil {
		return err
	}
	defer rc.Close()
	w, err := z.Create("photos/" + r.ref.FileID + extension(r.photo.ContentType))
	if err != nil {
		return err
	}
	_, err = io.Copy(w, rc)
	return err
}

func (d Deps) write(ctx context.Context, out io.Writer, p plan, holderID, instanceID, caller, until string, started time.Time) ([]resolved, error) {
	z := zip.NewWriter(out)
	byKind, counts := recordsByKind(p.records)
	if err := writeJSON(z, "records.json", byKind); err != nil {
		return nil, err
	}
	m := manifest{Format: manifestFormat, HolderID: holderID, InstanceID: instanceID, StartedAt: started.UTC().Format(time.RFC3339), ExportedBy: caller, Counts: counts, Photos: []photoRef{}, Left: p.leftOut, Until: until}
	var delivered []resolved
	for _, r := range p.kept {
		if err := copyPhoto(ctx, z, r); err != nil {
			r.ref.Reason = ReasonUnavailable
			m.Left = append(m.Left, r.ref)
			continue
		}
		m.Photos = append(m.Photos, r.ref)
		delivered = append(delivered, r)
	}
	if m.Left == nil {
		m.Left = []photoRef{}
	}
	if err := writeJSON(z, "manifest.json", m); err != nil {
		return nil, err
	}
	return delivered, z.Close()
}
