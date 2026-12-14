package holderexport

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	mwanachamaaudit "github.com/aosanya/mwanachama-backend-audit"
	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"

	"github.com/aosanya/mwanachama-backend-actor/delegated"
)

const (
	AuditAction         = "holder.export"
	DefaultMinutesApart = 60
	ReasonRemoved       = "removed"
	ReasonUnavailable   = "unavailable"
	manifestFormat      = 1
)

var ErrPhotoUnavailable = errors.New("photo has no bytes")

type Config struct {
	PhotoPaths         []string
	LargestPhotosBytes int64
	MinutesBetween     int
}

type RecordSource interface {
	ListRecords(ctx context.Context, holderID string) ([]catmodels.Record, error)
}

type RecordWriter interface {
	PutRecord(ctx context.Context, r catmodels.Record) (catmodels.Record, error)
}

type Photo struct {
	FileID      string
	ContentType string
	Size        int64
	Open        func(ctx context.Context) (io.ReadCloser, error)
}

type PhotoSource interface {
	Find(ctx context.Context, fileID string) (Photo, error)
}

type AuditLog interface {
	Record(ctx context.Context, instanceID, actor, action, subject string) (mwanachamaaudit.Entry, error)
}

type Deps struct {
	Delegations  delegated.DelegationLister
	DelegateKind string
	Records      RecordSource
	Writer       RecordWriter
	Photos       PhotoSource
	Audit        AuditLog
	Config       Config
	Identify     func(r *http.Request) (callerID, instanceID string)
	Now          func() time.Time
}

type photoRef struct {
	FileID string `json:"file_id"`
	Kind   string `json:"kind"`
	Scope  string `json:"scope"`
	Reason string `json:"reason,omitempty"`
}

type plan struct {
	records  []catmodels.Record
	kept     []resolved
	leftOut  []photoRef
	bytes    int64
	oversize bool
}

type resolved struct {
	record catmodels.Record
	ref    photoRef
	photo  Photo
}
