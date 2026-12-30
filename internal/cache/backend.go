package cache

import (
	"errors"
	"time"
)

const (
	KindRollout = "rollouts"
	KindScore   = "scores"

	SchemaRolloutKey   = "agore-eval.rollout-key/v1"
	SchemaScoreKey     = "agore-eval.score-key/v1"
	SchemaRolloutEntry = "agore-eval.rollout-cache/v1"
	SchemaScoreEntry   = "agore-eval.score-cache/v1"
)

// ErrMiss indicates a missing or unusable cache entry. Callers must treat it
// as a cache miss and fall back to normal execution.
var ErrMiss = errors.New("cache: miss")

// Backend is the minimal storage contract for content-addressed cache data.
// Phase 2 remote backends (S3, OCI) can implement the same interface.
type Backend interface {
	HasBlob(hash string) (bool, error)
	GetBlob(hash string) ([]byte, error)
	PutBlob(data []byte) (string, error)
	GetEntry(kind, key string) ([]byte, error)
	PutEntry(kind, key string, data []byte) error
	Stats() (Stats, error)
	Prune(opts PruneOptions) (PruneResult, error)
}

type Stats struct {
	Rollouts      int   `json:"rollouts"`
	Scores        int   `json:"scores"`
	Objects       int   `json:"objects"`
	OrphanObjects int   `json:"orphan_objects"`
	EntryBytes    int64 `json:"entry_bytes"`
	ObjectBytes   int64 `json:"object_bytes"`
	OrphanBytes   int64 `json:"orphan_bytes"`
	TotalBytes    int64 `json:"total_bytes"`
}

type PruneOptions struct {
	MaxSizeBytes int64
	MaxAge       time.Duration
	DryRun       bool
	Now          time.Time
	// OrphanGrace overrides the default grace period (5 minutes) before an
	// unreferenced blob is eligible for reclamation.
	OrphanGrace time.Duration
}

type PruneResult struct {
	RemovedRollouts int   `json:"removed_rollouts"`
	RemovedScores   int   `json:"removed_scores"`
	RemovedObjects  int   `json:"removed_objects"`
	KeptRollouts    int   `json:"kept_rollouts"`
	KeptScores      int   `json:"kept_scores"`
	FreedBytes      int64 `json:"freed_bytes"`
	RemainingBytes  int64 `json:"remaining_bytes"`
	DryRun          bool  `json:"dry_run"`
}

type entryStatter interface {
	EntryModTime(kind, key string) (time.Time, error)
}

type entryToucher interface {
	TouchEntry(kind, key string) error
}

type blobLocator interface {
	BlobPath(hash string) (string, bool)
}
