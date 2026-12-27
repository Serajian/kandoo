// Package repo asks GitHub, GitLab and Hamgit what happened in a repository.
// It only ever asks: nothing outside can reach Kandoo.
package repo

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Serajian/kandoo/core"
)

var (
	// ErrToken means that the service does not know the token.
	ErrToken = errors.New("the service does not accept the token")
	// ErrAccess means that the token, or its absence, does not open this repository.
	ErrAccess = errors.New("the token may not read this repository and its pipelines")
)

// RateError says that the service wants no more requests until then.
type RateError struct{ Until time.Time }

func (e RateError) Error() string {
	return "too many requests, next try at " + e.Until.Format(time.TimeOnly)
}

type Repo struct{ Service, Path string }

var services = map[string]string{"github.com": "github", "gitlab.com": "gitlab", "hamgit.ir": "hamgit"}

var bases = map[string]string{"github": "https://api.github.com", "gitlab": "https://gitlab.com/api/v4", "hamgit": "https://hamgit.ir/api/v4"}

// scpLike is the short form of an SSH address: git@github.com:owner/name.git
var scpLike = regexp.MustCompile(`^[\w.-]+@([\w.-]+):(.+)$`)

// Parse reads the address of a repository, as git or a browser shows it.
func Parse(address string) (Repo, error) {
	address = strings.TrimSpace(address)
	var host, path string
	if m := scpLike.FindStringSubmatch(address); m != nil {
		host, path = m[1], m[2]
	} else {
		if !strings.Contains(address, "://") {
			address = "https://" + address
		}
		u, err := url.Parse(address)
		if err != nil {
			return Repo{}, fmt.Errorf("repository address: %w", core.ErrInvalid)
		}
		host, path = u.Hostname(), u.Path
	}
	service := services[strings.TrimPrefix(strings.ToLower(host), "www.")]
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	parts := strings.Split(path, "/")
	if service == "" || len(parts) < 2 || (service == "github" && len(parts) != 2) || slices.Contains(parts, "") || slices.Contains(parts, "..") || slices.Contains(parts, ".") {
		return Repo{}, fmt.Errorf("no repository on GitHub, GitLab or Hamgit: %w", core.ErrInvalid)
	}
	return Repo{Service: service, Path: path}, nil
}

// Remote is the address of origin of a folder, "" when it has none. A password
// inside the address stays out of it.
func Remote(ctx context.Context, folder string) string {
	out, err := exec.CommandContext(ctx, "git", "-C", folder, "remote", "get-url", "origin").Output()
	if err != nil {
		return ""
	}
	address := strings.TrimSpace(string(out))
	if u, err := url.Parse(address); err == nil && u.User != nil && u.Scheme != "ssh" {
		u.User = nil
		return u.String()
	}
	return address
}

// Item is a push or a failed pipeline.
type Item struct {
	ID    string
	At    time.Time
	Ref   string // the branch
	By    string
	Title string
	URL   string
}

// Mark remembers how far a list was read.
type Mark struct {
	At  time.Time
	IDs []string // the ones of that very moment
	Tag string   // lets the service answer "nothing new"
}

// news returns what came after the mark, oldest first, and moves the mark. The
// first reading is no news: it only finds out where the list stands.
func (m *Mark) news(items []Item) []Item {
	first := m.At.IsZero()
	slices.SortStableFunc(items, func(a, b Item) int { return a.At.Compare(b.At) })
	var out []Item
	last := cmp.Or(m.At, time.Unix(0, 0))
	for _, i := range items {
		if i.At.After(last) || i.At.Equal(last) && !slices.Contains(m.IDs, i.ID) {
			out = append(out, i)
		}
	}
	for _, i := range out {
		if i.At.After(last) {
			last, m.IDs = i.At, nil
		}
		m.IDs = append(m.IDs, i.ID)
	}
	m.At = last
	if first {
		return nil
	}
	return out
}

// Client talks to one service.
type Client struct {
	Token   string
	BaseURL string
	HTTP    *http.Client
}

func NewClient(service, token string) Client {
	return Client{Token: token, BaseURL: bases[service], HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// Account checks a token without a repository.
func (c Client) Account(ctx context.Context) error {
	if c.Token == "" {
		return ErrToken
	}
	var got struct{ ID int64 }
	return c.get(ctx, "/user", new(string), &got)
}

// Seen is what a watcher keeps between two questions.
type Seen struct{ Pushes, Failures Mark }

// News asks once and returns the new pushes and the new failures.
// shortcut: only the last 50 of each are read, page through them if a computer
// is off for long in a busy repository.
func (c Client) News(ctx context.Context, r Repo, s *Seen) (pushes, failures []Item, err error) {
	all, err := c.pushes(ctx, r, &s.Pushes.Tag)
	if err != nil {
		return nil, nil, err
	}
	if all != nil {
		pushes = s.Pushes.news(all)
	}
	bad, err := c.failures(ctx, r, &s.Failures.Tag)
	if err != nil {
		return pushes, nil, err
	}
	if bad != nil {
		failures = s.Failures.news(bad)
	}
	return pushes, failures, nil
}

// Last finds the newest push, and makes sure that the pipelines can be read too.
func (c Client) Last(ctx context.Context, r Repo) (Item, error) {
	all, err := c.pushes(ctx, r, new(string))
	if err != nil {
		return Item{}, err
	}
	if _, err := c.failures(ctx, r, new(string)); err != nil {
		return Item{}, err
	}
	if len(all) == 0 {
		return Item{}, nil
	}
	return slices.MaxFunc(all, func(a, b Item) int { return a.At.Compare(b.At) }), nil
}

const page = "50"

func (c Client) pushes(ctx context.Context, r Repo, tag *string) ([]Item, error) {
	out := []Item{}
	if r.Service == "github" {
		var got []struct {
			ID    int64
			After string
			Ref   string
			Time  time.Time `json:"timestamp"`
			Type  string    `json:"activity_type"`
			Actor struct{ Login string }
		}
		if err := c.get(ctx, "/repos/"+r.Path+"/activity?per_page="+page, tag, &got); err != nil || got == nil {
			return nil, err
		}
		for _, x := range got {
			if !slices.Contains([]string{"push", "force_push", "pr_merge"}, x.Type) {
				continue
			}
			out = append(out, Item{ID: strconv.FormatInt(x.ID, 10), At: x.Time, Ref: strings.TrimPrefix(x.Ref, "refs/heads/"), By: x.Actor.Login,
				URL: "https://github.com/" + r.Path + "/commit/" + url.PathEscape(x.After)})
		}
		return out, nil
	}
	var got []struct {
		ID   int64
		Time time.Time `json:"created_at"`
		By   string    `json:"author_username"`
		Push struct {
			Action, Ref string
			To          string `json:"commit_to"`
			Title       string `json:"commit_title"`
		} `json:"push_data"`
	}
	if err := c.get(ctx, "/projects/"+url.PathEscape(r.Path)+"/events?action=pushed&per_page="+page, tag, &got); err != nil || got == nil {
		return nil, err
	}
	for _, x := range got {
		if x.Push.Action == "removed" {
			continue
		}
		out = append(out, Item{ID: strconv.FormatInt(x.ID, 10), At: x.Time, Ref: x.Push.Ref, By: x.By, Title: x.Push.Title,
			URL: r.page() + "/-/commit/" + url.PathEscape(x.Push.To)})
	}
	return out, nil
}

func (c Client) failures(ctx context.Context, r Repo, tag *string) ([]Item, error) {
	out := []Item{}
	if r.Service == "github" {
		var got *struct {
			Runs []struct {
				ID     int64
				Name   string
				Title  string    `json:"display_title"`
				Branch string    `json:"head_branch"`
				Time   time.Time `json:"updated_at"`
				Actor  struct{ Login string }
			} `json:"workflow_runs"`
		}
		if err := c.get(ctx, "/repos/"+r.Path+"/actions/runs?status=failure&per_page="+page, tag, &got); err != nil || got == nil {
			return nil, err
		}
		for _, x := range got.Runs {
			id := strconv.FormatInt(x.ID, 10)
			out = append(out, Item{ID: id, At: x.Time, Ref: x.Branch, By: x.Actor.Login, Title: x.Name + ": " + x.Title,
				URL: "https://github.com/" + r.Path + "/actions/runs/" + id})
		}
		return out, nil
	}
	var got []struct {
		ID   int64
		Ref  string
		Time time.Time `json:"updated_at"`
		Name string
	}
	if err := c.get(ctx, "/projects/"+url.PathEscape(r.Path)+"/pipelines?status=failed&order_by=updated_at&per_page="+page, tag, &got); err != nil || got == nil {
		return nil, err
	}
	for _, x := range got {
		id := strconv.FormatInt(x.ID, 10)
		out = append(out, Item{ID: id, At: x.Time, Ref: x.Ref, Title: x.Name, URL: r.page() + "/-/pipelines/" + id})
	}
	return out, nil
}

// page is the address of a GitLab project for a browser.
func (r Repo) page() string {
	return strings.TrimSuffix(bases[r.Service], "/api/v4") + "/" + r.Path
}

// get leaves out as it is when nothing changed since the tag.
func (c Client) get(ctx context.Context, path string, tag *string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if *tag != "" {
		req.Header.Set("If-None-Match", *tag)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	switch code := resp.StatusCode; {
	case code == http.StatusNotModified:
		return nil
	case code == http.StatusTooManyRequests || code == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0" || code == http.StatusForbidden && resp.Header.Get("Retry-After") != "":
		return RateError{Until: retryAt(resp.Header)}
	case code == http.StatusUnauthorized:
		return ErrToken
	case code == http.StatusForbidden || code == http.StatusNotFound:
		return ErrAccess
	case code != http.StatusOK:
		return fmt.Errorf("the service answered %s", resp.Status)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("the service answered something else than expected: %w", err)
	}
	*tag = resp.Header.Get("ETag")
	return nil
}

func retryAt(h http.Header) time.Time {
	at := time.Now().Add(time.Minute)
	if s, err := strconv.Atoi(h.Get("Retry-After")); err == nil && s > 0 {
		at = time.Now().Add(time.Duration(s) * time.Second)
	} else if s, err := strconv.ParseInt(cmp.Or(h.Get("X-RateLimit-Reset"), h.Get("RateLimit-Reset")), 10, 64); err == nil && time.Unix(s, 0).After(time.Now()) {
		at = time.Unix(s, 0)
	}
	if latest := time.Now().Add(time.Hour); at.After(latest) {
		return latest
	}
	return at
}
