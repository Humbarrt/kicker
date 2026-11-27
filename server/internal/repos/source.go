package repos

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"

	"github.com/Humbarrt/kicker/server/internal/release"
)

// Kind of a repository address (spec 11 §2).
type Kind string

const (
	KindGitHub Kind = "github" // owner/name
	KindURL    Kind = "url"    // https://example.org/kicker
)

// IndexFile is the repository's description: name, author and its public key.
const IndexFile = "kicker-repository.json"

// Source is a parsed repository address.
type Source struct {
	Kind   Kind   `json:"kind"`
	Source string `json:"source"` // owner/name, or the base URL without a trailing slash
}

// ErrBadSource: the address is neither owner/name nor an allowed URL.
var ErrBadSource = errors.New("enter a GitHub repository as owner/name, or the https:// address of a repository")

// ErrPlainHTTP: http:// to an address outside the local network.
var ErrPlainHTTP = errors.New("plain http:// is only allowed in the local network – use https://")

var (
	ghName    = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)
	ghWebPath = regexp.MustCompile(`^/([A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}?)(?:\.git)?/?$`)
)

// ParseSource reads what an admin typed: owner/name, a github.com link to the repository, or
// a base URL (https://…; http:// only for addresses in the local network).
func ParseSource(s string) (Source, error) {
	s = strings.TrimSpace(s)
	if ghName.MatchString(s) && !strings.Contains(s, "..") {
		return Source{Kind: KindGitHub, Source: s}, nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return Source{}, ErrBadSource
	}
	if strings.EqualFold(u.Host, "github.com") || strings.EqualFold(u.Host, "www.github.com") {
		m := ghWebPath.FindStringSubmatch(u.Path)
		if m == nil || u.Scheme != "https" {
			return Source{}, fmt.Errorf("%w (a github.com link must point to the repository itself)", ErrBadSource)
		}
		return Source{Kind: KindGitHub, Source: m[1]}, nil
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !LocalHost(u.Hostname()) {
			return Source{}, ErrPlainHTTP
		}
	default:
		return Source{}, ErrBadSource
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return Source{Kind: KindURL, Source: u.String()}, nil
}

// LocalHost: localhost, *.local, or a private, loopback or link-local address.
func LocalHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" || strings.HasSuffix(h, ".local") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
}

// key identifies a source for duplicates (GitHub names are case-insensitive).
func (s Source) key() string {
	if s.Kind == KindGitHub {
		return "github:" + strings.ToLower(s.Source)
	}
	return "url:" + s.Source
}

// Hosts are where GitHub repositories are read from (changed in tests).
type Hosts struct {
	Raw string // https://raw.githubusercontent.com
	Web string // https://github.com
}

// DefaultHosts are GitHub's.
var DefaultHosts = Hosts{Raw: "https://raw.githubusercontent.com", Web: "https://github.com"}

// IndexURL is where kicker-repository.json is read.
func (s Source) IndexURL(h Hosts) string {
	if s.Kind == KindGitHub {
		return strings.TrimRight(h.Raw, "/") + "/" + s.Source + "/HEAD/" + IndexFile
	}
	return s.Source + "/" + IndexFile
}

// ReleaseURL is where the newest release's file is read (release.json or its signature).
// GitHub's "latest" skips drafts and pre-releases; neither kind uses the GitHub API.
func (s Source) ReleaseURL(h Hosts, file string) string {
	if s.Kind == KindGitHub {
		return strings.TrimRight(h.Web, "/") + "/" + s.Source + "/releases/latest/download/" + file
	}
	return s.Source + "/latest/" + file
}

// Index is kicker-repository.json (unsigned: only what is needed to decide whether to trust
// the repository, plus its key).
type Index struct {
	Format      int    `json:"format"`
	Name        string `json:"name"`
	Author      string `json:"author"`
	Description string `json:"description,omitempty"`
	Homepage    string `json:"homepage,omitempty"`
	PublicKey   string `json:"public_key"`
}

func (ix *Index) validate() error {
	ix.Name, ix.Author, ix.PublicKey = strings.TrimSpace(ix.Name), strings.TrimSpace(ix.Author), strings.TrimSpace(ix.PublicKey)
	switch {
	case ix.Format != 1:
		return fmt.Errorf("%s: format %d, this kicker reads 1", IndexFile, ix.Format)
	case ix.Name == "" || len(ix.Name) > 80:
		return fmt.Errorf("%s: name is missing or longer than 80 characters", IndexFile)
	case ix.Author == "" || len(ix.Author) > 80:
		return fmt.Errorf("%s: author is missing or longer than 80 characters", IndexFile)
	case len(ix.Description) > 500:
		return fmt.Errorf("%s: description is longer than 500 characters", IndexFile)
	}
	if ix.Homepage != "" {
		if u, err := url.Parse(ix.Homepage); err != nil || u.Scheme != "https" || u.Host == "" {
			ix.Homepage = "" // only https links are shown
		}
	}
	if _, err := release.KeyID(ix.PublicKey); err != nil {
		return fmt.Errorf("%s: public_key is not a minisign public key", IndexFile)
	}
	return nil
}
