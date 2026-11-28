// Package repos keeps the module repositories of spec 11: kicker's own (the running version's
// release) and the ones admins added – GitHub repositories or HTTPS addresses with signed
// releases, their key pinned when they were added. Other services ask it who describes a module
// (the first repository that claims its mf wins, F1) and which schema a capability has.
package repos

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Humbarrt/kicker/server/internal/bus"
	"github.com/Humbarrt/kicker/server/internal/jsonschema"
	"github.com/Humbarrt/kicker/server/internal/release"
	"github.com/Humbarrt/kicker/server/internal/store"
)

const (
	// Setting holds the added repositories with their last verified release.
	Setting = "repositories"
	// Topic is published (admins) when a repository or its release changes.
	Topic = "repositories"
	// BuiltinID is kicker's own repository.
	BuiltinID = "kicker"
	// MaxRepositories that can be added.
	MaxRepositories = 20

	maxIndex    = 64 << 10
	maxManifest = 2 << 20
	maxSig      = 4 << 10
)

// Errors.
var (
	ErrNotFound    = errors.New("no such repository")
	ErrExists      = errors.New("this repository has already been added")
	ErrBuiltin     = errors.New("kicker's own repository is built in")
	ErrTooMany     = fmt.Errorf("at most %d repositories can be added", MaxRepositories)
	ErrKeyMismatch = errors.New("the repository's key changed since the preview – check it again")
	ErrNoKeyChange = errors.New("the repository's key hasn't changed")
)

// Builtin is kicker's own repository: the running version's release (the update service).
type Builtin interface {
	CurrentRelease(ctx context.Context) (*release.Manifest, error)
	LoadCurrentRelease(ctx context.Context, force bool) error
}

// Options configure the service.
type Options struct {
	Store   *store.Store
	Bus     *bus.Bus
	Logger  *slog.Logger
	Builtin Builtin // nil: none (tests)
	// BuiltinSource and BuiltinKey describe kicker's own repository ("" in builds without updates).
	BuiltinSource string
	BuiltinKey    string
	Version       string // running server version (min_server)
	HTTP          *http.Client
	Hosts         Hosts
	Now           func() time.Time
	// AutoRefresh: refresh daily (the update check setting); Ready: the server has started.
	AutoRefresh func(ctx context.Context) bool
	Ready       func() bool
	// OnChange runs after a repository or its release changed (the firmware offers change too).
	OnChange func()
}

// Service keeps the repositories.
type Service struct {
	o  Options
	mu sync.Mutex // add, refresh, remove, accept: one at a time

	snapMu sync.Mutex
	snap   *Snapshot
	snapAt time.Time
}

// New makes the service.
func New(o Options) *Service {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.HTTP == nil {
		o.HTTP = &http.Client{Timeout: 30 * time.Second}
	}
	if o.Hosts == (Hosts{}) {
		o.Hosts = DefaultHosts
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.AutoRefresh == nil {
		o.AutoRefresh = func(context.Context) bool { return false }
	}
	if o.Ready == nil {
		o.Ready = func() bool { return true }
	}
	return &Service{o: o}
}

// stored is one added repository in the setting.
type stored struct {
	ID          string    `json:"id"`
	Kind        Kind      `json:"kind"`
	Source      string    `json:"source"`
	Name        string    `json:"name"`
	Author      string    `json:"author"`
	Description string    `json:"description,omitempty"`
	Homepage    string    `json:"homepage,omitempty"`
	PublicKey   string    `json:"public_key"` // pinned
	AddedBy     string    `json:"added_by"`
	AddedAt     time.Time `json:"added_at"`
	// the last verified release (verified again on every read)
	Manifest  string `json:"manifest,omitempty"`
	Signature string `json:"signature,omitempty"`
	// refresh state
	LastRefresh time.Time `json:"last_refresh,omitzero"` // last successful
	LastTry     time.Time `json:"last_try,omitzero"`
	Error       string    `json:"error,omitempty"`
	NewKey      string    `json:"new_key,omitempty"`      // a key change waiting for an admin
	NeedsServer string    `json:"needs_server,omitempty"` // the newest release needs this server
	NeedsFor    string    `json:"needs_for,omitempty"`    // … for this release version
}

func (r stored) source() Source { return Source{Kind: r.Kind, Source: r.Source} }

func (s *Service) load(ctx context.Context) ([]stored, error) {
	var list []stored
	if _, err := s.o.Store.GetSetting(ctx, Setting, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) save(ctx context.Context, list []stored) error {
	if list == nil {
		list = []stored{}
	}
	if err := s.o.Store.SetSetting(ctx, Setting, list); err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *Service) changed() {
	s.snapMu.Lock()
	s.snap = nil
	s.snapMu.Unlock()
	if s.o.Bus != nil {
		s.o.Bus.Publish(Topic, nil)
	}
	if s.o.OnChange != nil {
		s.o.OnChange()
	}
}

// --- views ---------------------------------------------------------------------------------

// Repo is a repository as Settings → Repositories shows it.
type Repo struct {
	ID          string    `json:"id"`
	Builtin     bool      `json:"builtin"`
	Kind        Kind      `json:"kind"`
	Source      string    `json:"source"`
	Name        string    `json:"name"`
	Author      string    `json:"author"`
	Description string    `json:"description,omitempty"`
	Homepage    string    `json:"homepage,omitempty"`
	Fingerprint string    `json:"fingerprint"`
	AddedBy     string    `json:"added_by,omitempty"`
	AddedAt     time.Time `json:"added_at,omitzero"`
	// the release in use
	Version string               `json:"version,omitempty"`
	Date    time.Time            `json:"date,omitzero"`
	Modules []release.ModuleInfo `json:"modules"`
	Caps    []string             `json:"capabilities"`
	// state
	LastRefresh time.Time `json:"last_refresh,omitzero"`
	Error       string    `json:"error,omitempty"`
	// State of kicker's own repository without a release: no_update_repo (a build without
	// updates) or not_loaded (the running version's release hasn't been read yet).
	State          string `json:"state,omitempty"`
	KeyChanged     bool   `json:"key_changed"`
	NewFingerprint string `json:"new_fingerprint,omitempty"`
	NeedsServer    string `json:"needs_server,omitempty"` // "release 0.4.0 needs kicker 0.8.0"
	NeedsFor       string `json:"needs_for,omitempty"`
	// Conflicts: what this repository claims that an earlier one already does (ignored here).
	Conflicts []Conflict `json:"conflicts"`
}

// Conflict is a module or capability that an earlier repository claims (F1).
type Conflict struct {
	What  string `json:"what"`  // kicker/goal-sensor or acme.led/strip@1
	Owner string `json:"owner"` // the repository that has it
}

// List returns kicker's own repository first, then the added ones in the order they were added.
func (s *Service) List(ctx context.Context) ([]Repo, error) {
	snap, err := s.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Repo, 0, len(snap.Entries))
	for _, e := range snap.Entries {
		out = append(out, e.view)
	}
	return out, nil
}

// Get returns one repository.
func (s *Service) Get(ctx context.Context, id string) (Repo, error) {
	list, err := s.List(ctx)
	if err != nil {
		return Repo{}, err
	}
	for _, r := range list {
		if r.ID == id {
			return r, nil
		}
	}
	return Repo{}, ErrNotFound
}

// --- the snapshot other services read ---------------------------------------------------------

// Entry is a repository with its verified release, in claim order.
type Entry struct {
	ID       string
	Name     string
	Builtin  bool
	Manifest *release.Manifest // nil: no usable release
	// Trusted: firmware may be offered from it (false while a key change waits).
	Trusted bool
	Caps    map[string]*jsonschema.Capability
	view    Repo
}

// Snapshot is the repositories at one moment, with the claims resolved (F1).
type Snapshot struct {
	Entries []*Entry
	modules map[string]*Entry // mf → owner
	caps    map[string]*Entry // capability key → owner
}

// OwnPrefix: modules named kicker/… belong to kicker's own repository, even before its release
// is loaded; no other repository can claim them.
const OwnPrefix = "kicker/"

// Module returns the repository that describes a module (by mf) and its description.
func (sn *Snapshot) Module(mf string) (*Entry, release.ModuleInfo, bool) {
	e := sn.modules[mf]
	if e == nil && strings.HasPrefix(mf, OwnPrefix) && len(sn.Entries) > 0 {
		e = sn.Entries[0] // kicker's own
	}
	if e == nil {
		return nil, release.ModuleInfo{}, false
	}
	var info release.ModuleInfo
	if e.Manifest != nil {
		info, _ = e.Manifest.ModuleFor(mf)
	}
	return e, info, true
}

// Capability returns the schema of a capability (by key, e.g. acme.led/strip@1) and its owner.
func (sn *Snapshot) Capability(key string) (*jsonschema.Capability, *Entry, bool) {
	e := sn.caps[key]
	if e == nil {
		return nil, nil, false
	}
	return e.Caps[key], e, true
}

// snapshotTTL: kicker's own release can be loaded by the update service in the background.
const snapshotTTL = 10 * time.Second

// Snapshot returns the current repositories with their verified releases.
func (s *Service) Snapshot(ctx context.Context) (*Snapshot, error) {
	s.snapMu.Lock()
	defer s.snapMu.Unlock()
	if s.snap != nil && s.o.Now().Sub(s.snapAt) < snapshotTTL {
		return s.snap, nil
	}
	snap, err := s.build(ctx)
	if err != nil {
		return nil, err
	}
	s.snap, s.snapAt = snap, s.o.Now()
	return snap, nil
}

func (s *Service) build(ctx context.Context) (*Snapshot, error) {
	list, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	snap := &Snapshot{modules: map[string]*Entry{}, caps: map[string]*Entry{}}

	// kicker's own
	b := &Entry{ID: BuiltinID, Name: "Kicker", Builtin: true, Trusted: true}
	b.view = Repo{ID: BuiltinID, Builtin: true, Kind: KindGitHub, Source: s.o.BuiltinSource, Name: "Kicker",
		Author: "The kicker project", Homepage: "https://github.com/Humbarrt/kicker"}
	if fp, err := release.KeyID(s.o.BuiltinKey); err == nil {
		b.view.Fingerprint = fp
	}
	if s.o.Builtin != nil {
		m, err := s.o.Builtin.CurrentRelease(ctx)
		switch {
		case err != nil:
			b.view.Error = err.Error()
		case m != nil:
			b.Manifest = m
		case s.o.BuiltinSource == "":
			b.view.State = "no_update_repo"
		default:
			b.view.State = "not_loaded"
		}
	}
	snap.Entries = append(snap.Entries, b)

	for _, r := range list {
		e := &Entry{ID: r.ID, Name: r.Name, Trusted: r.NewKey == ""}
		e.view = Repo{ID: r.ID, Kind: r.Kind, Source: r.Source, Name: r.Name, Author: r.Author,
			Description: r.Description, Homepage: r.Homepage, AddedBy: r.AddedBy, AddedAt: r.AddedAt,
			LastRefresh: r.LastRefresh, Error: r.Error, KeyChanged: r.NewKey != "", NeedsServer: r.NeedsServer, NeedsFor: r.NeedsFor}
		e.view.Fingerprint, _ = release.KeyID(r.PublicKey)
		if r.NewKey != "" {
			e.view.NewFingerprint, _ = release.KeyID(r.NewKey)
		}
		if r.Manifest != "" {
			m, err := s.verify([]byte(r.Manifest), []byte(r.Signature), r.PublicKey)
			if err != nil {
				e.view.Error = "the stored release doesn't verify any more: " + err.Error()
			} else {
				e.Manifest = &m
			}
		}
		snap.Entries = append(snap.Entries, e)
	}

	for _, e := range snap.Entries {
		e.view.Modules, e.view.Caps, e.view.Conflicts = []release.ModuleInfo{}, []string{}, []Conflict{}
		if e.Manifest == nil {
			continue
		}
		e.view.Version, e.view.Date = e.Manifest.Version, e.Manifest.Date
		e.view.Modules = append(e.view.Modules, e.Manifest.Modules...)
		caps, err := e.Manifest.CompiledCapabilities()
		if err != nil { // Verify validated it, so this doesn't happen
			e.view.Error = err.Error()
			e.Manifest = nil
			continue
		}
		e.Caps = caps
		for _, key := range sortedKeys(caps) {
			e.view.Caps = append(e.view.Caps, key)
			if owner := snap.caps[key]; owner != nil {
				e.view.Conflicts = append(e.view.Conflicts, Conflict{What: key, Owner: owner.Name})
				continue
			}
			snap.caps[key] = e
		}
		for _, mf := range claimedModules(e.Manifest) {
			if owner := snap.modules[mf]; owner != nil {
				e.view.Conflicts = append(e.view.Conflicts, Conflict{What: mf, Owner: owner.Name})
				continue
			}
			snap.modules[mf] = e
		}
	}
	return snap, nil
}

// claimedModules: the mf of every module the release describes or has firmware for.
func claimedModules(m *release.Manifest) []string {
	var out []string
	for _, mod := range m.Modules {
		out = append(out, mod.MF)
	}
	for _, f := range m.Firmware {
		out = append(out, f.MF)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// --- fetching ------------------------------------------------------------------------------

// Preview is what the add dialog shows before the admin confirms (spec 11 §4).
type Preview struct {
	Source
	Name        string               `json:"name"`
	Author      string               `json:"author"`
	Description string               `json:"description,omitempty"`
	Homepage    string               `json:"homepage,omitempty"`
	Fingerprint string               `json:"fingerprint"`
	Version     string               `json:"version"`
	Date        time.Time            `json:"date"`
	Modules     []release.ModuleInfo `json:"modules"`
	NeedsServer string               `json:"needs_server,omitempty"`
	Conflicts   []Conflict           `json:"conflicts"`
}

type fetched struct {
	index     Index
	manifest  []byte
	signature []byte
	m         release.Manifest
}

func (s *Service) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "kicker/"+s.o.Version)
	resp, err := s.o.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach %s: %w", url, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%s: not found", url)
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("%s: the server is busy (%s), try again later", url, resp.Status)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s: larger than %d bytes", url, limit)
	}
	return data, nil
}

func (s *Service) index(ctx context.Context, src Source) (Index, error) {
	data, err := s.get(ctx, src.IndexURL(s.o.Hosts), maxIndex)
	if err != nil {
		if strings.HasSuffix(err.Error(), "not found") {
			return Index{}, fmt.Errorf("no %s found – is this a kicker repository? (%w)", IndexFile, err)
		}
		return Index{}, err
	}
	var ix Index
	if err := json.Unmarshal(data, &ix); err != nil {
		return Index{}, fmt.Errorf("%s: %w", IndexFile, err)
	}
	return ix, ix.validate()
}

// latest fetches and verifies the newest release with key.
func (s *Service) latest(ctx context.Context, src Source, key string) ([]byte, []byte, release.Manifest, error) {
	man, err := s.get(ctx, src.ReleaseURL(s.o.Hosts, release.ManifestFile), maxManifest)
	if err != nil {
		if strings.HasSuffix(err.Error(), "not found") {
			return nil, nil, release.Manifest{}, fmt.Errorf("the repository has no release with a release.json yet (%w)", err)
		}
		return nil, nil, release.Manifest{}, err
	}
	sig, err := s.get(ctx, src.ReleaseURL(s.o.Hosts, release.SignatureFile), maxSig)
	if err != nil {
		return nil, nil, release.Manifest{}, err
	}
	m, err := s.verify(man, sig, key)
	return man, sig, m, err
}

// verify checks a repository release: the signature, and that it doesn't redefine catalog
// capabilities (spec 11 §2).
func (s *Service) verify(man, sig []byte, key string) (release.Manifest, error) {
	m, err := release.Verify(man, sig, key)
	if err != nil {
		if errors.Is(err, release.ErrBadSignature) {
			return release.Manifest{}, errors.New("release.json isn't signed with the repository's key")
		}
		return release.Manifest{}, err
	}
	for key := range m.Capabilities {
		if _, _, third, _ := jsonschema.ParseKey(key); !third {
			return release.Manifest{}, fmt.Errorf("release.json redefines the catalog capability %s", key)
		}
	}
	for _, mf := range claimedModules(&m) {
		if strings.HasPrefix(mf, OwnPrefix) {
			return release.Manifest{}, fmt.Errorf("release.json claims %s – modules named %s… belong to the kicker project", mf, OwnPrefix)
		}
	}
	return m, nil
}

func (s *Service) needs(m release.Manifest) string {
	if m.MinServer != "" && release.Newer(m.MinServer, s.o.Version) {
		return m.MinServer
	}
	return ""
}

// Preview reads a repository without adding it: what the confirmation shows.
func (s *Service) Preview(ctx context.Context, source string) (Preview, error) {
	src, err := ParseSource(source)
	if err != nil {
		return Preview{}, err
	}
	if err := s.checkNew(ctx, src); err != nil {
		return Preview{}, err
	}
	ix, err := s.index(ctx, src)
	if err != nil {
		return Preview{}, err
	}
	_, _, m, err := s.latest(ctx, src, ix.PublicKey)
	if err != nil {
		return Preview{}, err
	}
	fp, _ := release.KeyID(ix.PublicKey)
	p := Preview{Source: src, Name: ix.Name, Author: ix.Author, Description: ix.Description, Homepage: ix.Homepage,
		Fingerprint: fp, Version: m.Version, Date: m.Date, Modules: m.Modules, NeedsServer: s.needs(m), Conflicts: []Conflict{}}
	if p.Modules == nil {
		p.Modules = []release.ModuleInfo{}
	}
	if snap, err := s.Snapshot(ctx); err == nil {
		for _, key := range sortedKeys(m.Capabilities) {
			if _, owner, ok := snap.Capability(key); ok {
				p.Conflicts = append(p.Conflicts, Conflict{What: key, Owner: owner.Name})
			}
		}
		for _, mf := range claimedModules(&m) {
			if owner, _, ok := snap.Module(mf); ok {
				p.Conflicts = append(p.Conflicts, Conflict{What: mf, Owner: owner.Name})
			}
		}
	}
	return p, nil
}

func (s *Service) checkNew(ctx context.Context, src Source) error {
	if s.o.BuiltinSource != "" && strings.EqualFold(src.Source, s.o.BuiltinSource) && src.Kind == KindGitHub {
		return ErrBuiltin
	}
	list, err := s.load(ctx)
	if err != nil {
		return err
	}
	for _, r := range list {
		if r.source().key() == src.key() {
			return ErrExists
		}
	}
	if len(list) >= MaxRepositories {
		return ErrTooMany
	}
	return nil
}

// Add adds a repository and pins its key. fingerprint is the one the admin confirmed in the
// preview ("" = don't check); by is the admin's name.
func (s *Service) Add(ctx context.Context, source, fingerprint, by string) (Repo, error) {
	src, err := ParseSource(source)
	if err != nil {
		return Repo{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkNew(ctx, src); err != nil {
		return Repo{}, err
	}
	ix, err := s.index(ctx, src)
	if err != nil {
		return Repo{}, err
	}
	fp, _ := release.KeyID(ix.PublicKey)
	if fingerprint != "" && !strings.EqualFold(fingerprint, fp) {
		return Repo{}, ErrKeyMismatch
	}
	man, sig, m, err := s.latest(ctx, src, ix.PublicKey)
	if err != nil {
		return Repo{}, err
	}
	now := s.o.Now()
	r := stored{ID: newID(), Kind: src.Kind, Source: src.Source, Name: ix.Name, Author: ix.Author,
		Description: ix.Description, Homepage: ix.Homepage, PublicKey: ix.PublicKey, AddedBy: by, AddedAt: now,
		LastRefresh: now, LastTry: now}
	if need := s.needs(m); need != "" {
		r.NeedsServer, r.NeedsFor = need, m.Version
	} else {
		r.Manifest, r.Signature = string(man), string(sig)
	}
	list, err := s.load(ctx)
	if err != nil {
		return Repo{}, err
	}
	if err := s.save(ctx, append(list, r)); err != nil {
		return Repo{}, err
	}
	s.o.Logger.Info("repository added", "source", src.Source, "key", fp, "by", by)
	return s.Get(ctx, r.ID)
}

// Remove removes an added repository (the firmware on the modules stays).
func (s *Service) Remove(ctx context.Context, id string) (Repo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == BuiltinID {
		return Repo{}, ErrBuiltin
	}
	view, err := s.Get(ctx, id)
	if err != nil {
		return Repo{}, err
	}
	list, err := s.load(ctx)
	if err != nil {
		return Repo{}, err
	}
	list = slices.DeleteFunc(list, func(r stored) bool { return r.ID == id })
	return view, s.save(ctx, list)
}

// Refresh reads a repository's description and newest release again.
func (s *Service) Refresh(ctx context.Context, id string) (Repo, error) {
	if id == BuiltinID {
		if s.o.Builtin != nil {
			err := s.o.Builtin.LoadCurrentRelease(ctx, true)
			s.changed()
			if err != nil {
				return Repo{}, err
			}
		}
		return s.Get(ctx, id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(ctx, id); err != nil {
		return Repo{}, err
	}
	return s.Get(ctx, id)
}

// refresh updates one repository; the outcome (also an error) is stored with it.
func (s *Service) refresh(ctx context.Context, id string) error {
	list, err := s.load(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(r stored) bool { return r.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	r := &list[i]
	now := s.o.Now()
	r.LastTry = now
	err = s.refreshOne(ctx, r)
	if err != nil {
		r.Error = err.Error()
		s.o.Logger.Warn("repository refresh", "source", r.Source, "err", err)
	} else {
		r.Error, r.LastRefresh = "", now
	}
	return s.save(ctx, list)
}

func (s *Service) refreshOne(ctx context.Context, r *stored) error {
	ix, err := s.index(ctx, r.source())
	if err != nil {
		return err
	}
	if ix.PublicKey != r.PublicKey {
		if r.NewKey != ix.PublicKey {
			old, _ := release.KeyID(r.PublicKey)
			nw, _ := release.KeyID(ix.PublicKey)
			s.o.Logger.Warn("repository key changed – not used until an admin accepts it", "source", r.Source, "old", old, "new", nw)
		}
		r.NewKey = ix.PublicKey
		return nil // nothing new is read from it until an admin accepts the key
	}
	r.NewKey = ""
	r.Name, r.Author, r.Description, r.Homepage = ix.Name, ix.Author, ix.Description, ix.Homepage
	man, sig, m, err := s.latest(ctx, r.source(), r.PublicKey)
	if err != nil {
		return err
	}
	if r.Manifest != "" {
		if cur, err := release.Verify([]byte(r.Manifest), []byte(r.Signature), r.PublicKey); err == nil && release.Newer(cur.Version, m.Version) {
			return fmt.Errorf("the newest release (%s) is older than the one in use (%s) – refused", m.Version, cur.Version)
		}
	}
	r.NeedsServer, r.NeedsFor = "", ""
	if need := s.needs(m); need != "" {
		r.NeedsServer, r.NeedsFor = need, m.Version // the release in use stays
		return nil
	}
	r.Manifest, r.Signature = string(man), string(sig)
	return nil
}

// AcceptKey pins the repository's new key and reads its release with it. It returns the old
// and the new fingerprint (for the audit log).
func (s *Service) AcceptKey(ctx context.Context, id string) (Repo, string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == BuiltinID {
		return Repo{}, "", "", ErrBuiltin
	}
	list, err := s.load(ctx)
	if err != nil {
		return Repo{}, "", "", err
	}
	i := slices.IndexFunc(list, func(r stored) bool { return r.ID == id })
	if i < 0 {
		return Repo{}, "", "", ErrNotFound
	}
	r := &list[i]
	if r.NewKey == "" {
		return Repo{}, "", "", ErrNoKeyChange
	}
	old, _ := release.KeyID(r.PublicKey)
	nw, _ := release.KeyID(r.NewKey)
	// the old release was signed with the old key: it can't stay
	r.PublicKey, r.NewKey, r.Manifest, r.Signature = r.NewKey, "", "", ""
	if err := s.save(ctx, list); err != nil {
		return Repo{}, "", "", err
	}
	if err := s.refresh(ctx, id); err != nil {
		return Repo{}, "", "", err
	}
	view, err := s.Get(ctx, id)
	return view, old, nw, err
}

// --- background refresh ------------------------------------------------------------------------

// Run refreshes every added repository daily while the update check is on.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.tick(ctx)
		}
	}
}

func (s *Service) tick(ctx context.Context) {
	if !s.o.Ready() || !s.o.AutoRefresh(ctx) {
		return
	}
	list, err := s.load(ctx)
	if err != nil {
		return
	}
	now := s.o.Now()
	for _, r := range list {
		if now.Sub(r.LastTry) < 24*time.Hour {
			continue
		}
		s.mu.Lock()
		_ = s.refresh(ctx, r.ID)
		s.mu.Unlock()
	}
}

// --- helpers -----------------------------------------------------------------------------------

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
