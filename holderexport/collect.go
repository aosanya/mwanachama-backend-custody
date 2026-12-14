package holderexport

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"
)

func landedDate(r catmodels.Record) string {
	var doc struct {
		Landed struct {
			At string `json:"at"`
		} `json:"landed"`
	}
	_ = json.Unmarshal([]byte(r.Doc), &doc)
	at := doc.Landed.At
	if at == "" {
		at = r.CreatedAt
	}
	if len(at) < len("2006-01-02") {
		return ""
	}
	return at[:len("2006-01-02")]
}

func withinUntil(records []catmodels.Record, until string) []catmodels.Record {
	if until == "" {
		return records
	}
	var out []catmodels.Record
	for _, r := range records {
		if landedDate(r) <= until {
			out = append(out, r)
		}
	}
	return out
}

func FileIDsAt(doc map[string]any, paths []string) []string {
	var ids []string
	seen := map[string]bool{}
	for _, path := range paths {
		for _, id := range stringsIn(valueAt(doc, strings.Split(path, "."))) {
			if id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	sort.Strings(ids)
	return ids
}

func valueAt(v any, segments []string) any {
	for _, s := range segments {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[s]
	}
	return v
}

func stringsIn(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, e := range t {
			out = append(out, stringsIn(e)...)
		}
		return out
	}
	return nil
}

func (d Deps) plan(ctx context.Context, holderID, until string) (plan, error) {
	all, err := d.Records.ListRecords(ctx, holderID)
	if err != nil {
		return plan{}, err
	}
	p := plan{records: withinUntil(all, until)}
	for _, r := range p.records {
		var doc map[string]any
		_ = json.Unmarshal([]byte(r.Doc), &doc)
		removed, _ := doc["files_removed_at"].(string)
		for _, id := range FileIDsAt(doc, d.Config.PhotoPaths) {
			d.place(ctx, &p, r, photoRef{FileID: id, Kind: r.SubjectID, Scope: r.ScopeID}, removed != "")
		}
	}
	p.oversize = p.bytes > d.Config.LargestPhotosBytes
	return p, nil
}

func (d Deps) place(ctx context.Context, p *plan, record catmodels.Record, ref photoRef, removed bool) {
	if removed {
		ref.Reason = ReasonRemoved
		p.leftOut = append(p.leftOut, ref)
		return
	}
	photo, err := d.Photos.Find(ctx, ref.FileID)
	if err != nil {
		ref.Reason = ReasonUnavailable
		p.leftOut = append(p.leftOut, ref)
		return
	}
	p.bytes += photo.Size
	p.kept = append(p.kept, resolved{record: record, ref: ref, photo: photo})
}
