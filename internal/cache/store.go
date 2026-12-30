package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/util"
)

type Mode string

const (
	ModeOff       Mode = "off"
	ModeRead      Mode = "read"
	ModeReadWrite Mode = "read-write"
	ModeRefresh   Mode = "refresh"
	ModeRollout   Mode = "rollout"
)

type Scope string

const (
	ScopeAll     Scope = "all"
	ScopeRollout Scope = "rollout"
	ScopeScore   Scope = "score"
)

type Options struct {
	Dir     string
	Mode    Mode
	Scope   Scope
	TTL     time.Duration
	Salt    string
	Backend Backend
}

type Cache struct {
	backend Backend
	mode    Mode
	scope   Scope
	ttl     time.Duration
	salt    string
}

func Open(opts Options) (*Cache, error) {
	if opts.Mode == "" {
		opts.Mode = ModeReadWrite
	}
	switch opts.Mode {
	case ModeOff, ModeRead, ModeReadWrite, ModeRefresh, ModeRollout:
	default:
		return nil, fmt.Errorf("invalid cache mode %q (use off, read, read-write, refresh, or rollout)", opts.Mode)
	}
	if opts.Scope == "" {
		opts.Scope = ScopeAll
	}
	switch opts.Scope {
	case ScopeAll, ScopeRollout, ScopeScore:
	default:
		return nil, fmt.Errorf("invalid cache scope %q (use all, rollout, or score)", opts.Scope)
	}
	if opts.TTL < 0 {
		return nil, fmt.Errorf("cache ttl must be non-negative")
	}
	backend := opts.Backend
	if backend == nil {
		backend = NewLocalStore(opts.Dir)
	}
	return &Cache{backend: backend, mode: opts.Mode, scope: opts.Scope, ttl: opts.TTL, salt: opts.Salt}, nil
}

func (c *Cache) Backend() Backend   { return c.backend }
func (c *Cache) Salt() string       { return c.salt }
func (c *Cache) TTL() time.Duration { return c.ttl }
func (c *Cache) Mode() Mode         { return c.mode }
func (c *Cache) Scope() Scope       { return c.scope }

func (c *Cache) ReadEnabled() bool {
	return c != nil && (c.mode == ModeRead || c.mode == ModeReadWrite || c.mode == ModeRollout)
}
func (c *Cache) WriteEnabled() bool {
	return c != nil && (c.mode == ModeReadWrite || c.mode == ModeRefresh || c.mode == ModeRollout)
}
func (c *Cache) RolloutReadEnabled() bool {
	return c != nil && (c.mode == ModeRead || c.mode == ModeReadWrite || c.mode == ModeRollout)
}
func (c *Cache) ScoreReadEnabled() bool {
	return c != nil && (c.mode == ModeRead || c.mode == ModeReadWrite)
}
func (c *Cache) RolloutWriteEnabled() bool {
	return c != nil && (c.mode == ModeReadWrite || c.mode == ModeRefresh || c.mode == ModeRollout)
}
func (c *Cache) ScoreWriteEnabled() bool {
	return c != nil && (c.mode == ModeReadWrite || c.mode == ModeRefresh || c.mode == ModeRollout)
}
func (c *Cache) RolloutEnabled() bool {
	return c != nil && c.mode != ModeOff && (c.scope == ScopeAll || c.scope == ScopeRollout)
}
func (c *Cache) ScoreEnabled() bool {
	return c != nil && c.mode != ModeOff && (c.scope == ScopeAll || c.scope == ScopeScore)
}

func (c *Cache) readEntry(kind, key string, out any) (bool, error) {
	allowed := false
	if kind == KindRollout {
		allowed = c.RolloutReadEnabled()
	} else {
		allowed = c.ScoreReadEnabled()
	}
	if !allowed || key == "" {
		return false, nil
	}
	b, err := c.backend.GetEntry(kind, key)
	if err != nil {
		return false, nil
	}
	if c.ttl > 0 {
		// TTL is anchored on the record's immutable CreatedAt; entry mtime is
		// refreshed by LRU touches and must not extend the TTL window.
		var envelope struct {
			CreatedAt time.Time `json:"created_at"`
		}
		_ = json.Unmarshal(b, &envelope)
		if !envelope.CreatedAt.IsZero() {
			if time.Since(envelope.CreatedAt) > c.ttl {
				return false, nil
			}
		} else if st, ok := c.backend.(entryStatter); ok {
			mt, err := st.EntryModTime(kind, key)
			if err != nil {
				return false, nil
			}
			if time.Since(mt) > c.ttl {
				return false, nil
			}
		}
	}
	if err := json.Unmarshal(b, out); err != nil {
		return false, nil
	}
	return true, nil
}

func (c *Cache) touch(kind, key string) {
	if t, ok := c.backend.(entryToucher); ok {
		_ = t.TouchEntry(kind, key)
	}
}

type rolloutRecord struct {
	Schema    string              `json:"schema"`
	Key       string              `json:"key"`
	CreatedAt time.Time           `json:"created_at"`
	Final     string              `json:"final"`
	Usage     core.Usage          `json:"usage"`
	Session   rolloutSessionFiles `json:"session"`
	Manifest  session.Manifest    `json:"manifest"`
	Blobs     []string            `json:"blobs"`
}

type rolloutSessionFiles struct {
	Files map[string]string `json:"files"`
}

type RolloutData struct {
	Final      string
	Usage      core.Usage
	SessionDir string
}

type RolloutMatch struct {
	Final string
	Usage core.Usage
	key   string
	rec   rolloutRecord
}

func (c *Cache) SaveRollout(key string, data RolloutData) error {
	if !c.RolloutWriteEnabled() || !c.RolloutEnabled() || key == "" {
		return nil
	}
	if strings.TrimSpace(data.SessionDir) == "" {
		return fmt.Errorf("cache: session dir is required")
	}
	files := map[string]string{}
	blobSet := map[string]bool{}
	err := filepath.WalkDir(data.SessionDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(data.SessionDir, path)
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) == "manifest.json" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		hash, err := c.backend.PutBlob(b)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = hash
		blobSet[hash] = true
		return nil
	})
	if err != nil {
		return err
	}
	var blobs []string
	for hash := range blobSet {
		blobs = append(blobs, hash)
	}
	sort.Strings(blobs)
	var manifest session.Manifest
	if b, err := os.ReadFile(filepath.Join(data.SessionDir, "manifest.json")); err == nil {
		_ = json.Unmarshal(b, &manifest)
	}
	rec := rolloutRecord{
		Schema: SchemaRolloutEntry, Key: key, CreatedAt: time.Now().UTC(),
		Final: data.Final, Usage: data.Usage, Session: rolloutSessionFiles{Files: files},
		Manifest: manifest, Blobs: blobs,
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return c.backend.PutEntry(KindRollout, key, b)
}

func (c *Cache) LookupRollout(key string) (*RolloutMatch, bool) {
	if !c.RolloutEnabled() || !c.RolloutReadEnabled() || key == "" {
		return nil, false
	}
	var rec rolloutRecord
	ok, _ := c.readEntry(KindRollout, key, &rec)
	if !ok || rec.Schema != SchemaRolloutEntry || (rec.Key != "" && rec.Key != key) {
		return nil, false
	}
	if len(rec.Session.Files) == 0 {
		return nil, false
	}
	for _, hash := range rec.Session.Files {
		if validateHash(hash) != nil {
			return nil, false
		}
		has, err := c.backend.HasBlob(hash)
		if err != nil || !has {
			return nil, false
		}
	}
	c.touch(KindRollout, key)
	return &RolloutMatch{Final: rec.Final, Usage: rec.Usage, key: key, rec: rec}, true
}

func (c *Cache) MaterializeRollout(match *RolloutMatch, destDir string, manifest session.Manifest) error {
	if match == nil {
		return ErrMiss
	}
	if manifest.Schema == "" {
		manifest.Schema = session.Schema
	}
	if manifest.SessionID == "" {
		manifest.SessionID = util.NewID("ses")
	}
	if manifest.TraceID == "" {
		manifest.TraceID = util.NewID("tr")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	var rels []string
	for rel := range match.rec.Session.Files {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		clean := filepath.Clean(filepath.FromSlash(rel))
		if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("cache: unsafe session path %q", rel)
		}
		if filepath.ToSlash(clean) == "manifest.json" {
			continue
		}
		hash := match.rec.Session.Files[rel]
		target := filepath.Join(destDir, clean)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := c.materializeBlob(hash, target); err != nil {
			return err
		}
	}
	if err := util.WriteJSON(filepath.Join(destDir, "manifest.json"), manifest); err != nil {
		return err
	}
	sess, err := session.Read(destDir)
	if err != nil {
		return ErrMiss
	}
	if _, err := sess.Records(); err != nil {
		return ErrMiss
	}
	return nil
}

func (c *Cache) materializeBlob(hash, target string) error {
	if validateHash(hash) != nil {
		return ErrMiss
	}
	if locator, ok := c.backend.(blobLocator); ok {
		if src, ok := locator.BlobPath(hash); ok {
			if err := verifyBlobFile(src, hash); err != nil {
				return ErrMiss
			}
			if err := os.Link(src, target); err == nil {
				return nil
			}
			_ = os.Remove(target)
		}
	}
	b, err := c.backend.GetBlob(hash)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != hash {
		return ErrMiss
	}
	if err := os.WriteFile(target, b, 0o444); err != nil {
		return err
	}
	return nil
}

func verifyBlobFile(path, hash string) error {
	dir, base := filepath.Split(path)
	if base == "" || dir == "" {
		return ErrMiss
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(base)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrMiss
	}
	f, err := root.Open(base)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != hash {
		return ErrMiss
	}
	return nil
}

type scoreRecord struct {
	Schema    string     `json:"schema"`
	Key       string     `json:"key"`
	CreatedAt time.Time  `json:"created_at"`
	Score     core.Score `json:"score"`
}

func (c *Cache) SaveScore(key string, score core.Score) error {
	if !c.ScoreWriteEnabled() || !c.ScoreEnabled() || key == "" || score.Status != "scored" {
		return nil
	}
	rec := scoreRecord{Schema: SchemaScoreEntry, Key: key, CreatedAt: time.Now().UTC(), Score: score}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return c.backend.PutEntry(KindScore, key, b)
}

func (c *Cache) LookupScore(key string) (*core.Score, bool) {
	if !c.ScoreEnabled() || !c.ScoreReadEnabled() || key == "" {
		return nil, false
	}
	var rec scoreRecord
	ok, _ := c.readEntry(KindScore, key, &rec)
	if !ok || rec.Schema != SchemaScoreEntry || (rec.Key != "" && rec.Key != key) || rec.Score.Status != "scored" {
		return nil, false
	}
	c.touch(KindScore, key)
	score := rec.Score
	return &score, true
}

func Clear(store *LocalStore, scope string) error {
	switch scope {
	case "all", "rollout", "score":
	default:
		return fmt.Errorf("invalid cache clear scope %q (use rollout, score, or all)", scope)
	}
	if err := store.Clear(scope); err != nil {
		return err
	}
	if scope != "all" {
		if _, err := store.Prune(PruneOptions{DryRun: false}); err != nil {
			return err
		}
	}
	return nil
}
