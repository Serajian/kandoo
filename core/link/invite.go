package link

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/Serajian/kandoo/core"
)

const inviteFor = 10 * time.Minute

var (
	ErrOffline = errors.New("this Kandoo is not connected to Tailscale")
	ErrInvite  = errors.New("the invite is used up or too old")
)

// Invite is all somebody needs to open a channel with one role, or to join a
// workspace or a project. It travels inside the link, because there is no server
// that could keep it.
type Invite struct {
	Code      string      `json:"c"`
	Node      string      `json:"n"`
	Person    string      `json:"p"`
	Name      string      `json:"w"`
	Avatar    string      `json:"-"`
	Role      core.Remote `json:"r,omitzero"`
	Space     *Space      `json:"o,omitempty"` // instead of a role
	FileCapMB int         `json:"f,omitempty"`
	Share     string      `json:"s,omitempty"` // Tailscale link that makes the node reachable
	Test      bool        `json:"t,omitempty"`
	Expires   time.Time   `json:"e"`
}

// Space is a workspace, or one project, that somebody shares.
type Space struct {
	WorkspaceID string   `json:"w,omitempty"`
	ProjectID   string   `json:"p,omitempty"`
	Name        string   `json:"n,omitempty"` // of the workspace
	Projects    []string `json:"l"`           // their names
}

const invitePrefix = "kandoo://invite/"

func (i Invite) Link() string { return invitePrefix + encodeLink(i) }

func ParseInvite(link string) (Invite, error) {
	var i Invite
	if err := decodeLink(link, invitePrefix, &i); err != nil {
		return i, err
	}
	if _, err := core.PublicKey(i.Person); err != nil {
		return i, err
	}
	// The app opens this link in the browser, so it has to be what it claims.
	if i.Share != "" && !strings.HasPrefix(i.Share, "https://login.tailscale.com/") {
		return i, fmt.Errorf("the invite carries a foreign link: %w", core.ErrInvalid)
	}
	if i.Code == "" || i.Node == "" || i.Space == nil && (i.Role.RoleID == "" || i.FileCapMB <= 0) {
		return i, fmt.Errorf("the invite is incomplete: %w", core.ErrInvalid)
	}
	return i, nil
}

func encodeLink(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only our own plain structs come here
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeLink(link, prefix string, v any) error {
	raw, ok := strings.CutPrefix(strings.TrimSpace(link), prefix)
	if !ok {
		return fmt.Errorf("this is no such Kandoo link: %w", core.ErrInvalid)
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	if err != nil {
		return fmt.Errorf("the link is damaged: %w", core.ErrInvalid)
	}
	return nil
}

// offer is an invite this Kandoo gave out.
type offer struct {
	Invite
	id      string // of the channel or share it leads to
	side    core.Side
	takenBy string // the person who used it; only they may repeat it
}

// NewInvite lets one person open a channel with a role. side is what this end
// decided for itself.
func (h *Hub) NewInvite(ctx context.Context, side core.Side, fileCapMB int, share string, test bool) (Invite, error) {
	role, err := h.core.Introduce(ctx, side.RoleID)
	if err != nil {
		return Invite{}, err
	}
	return h.offer(ctx, offer{side: side, Invite: Invite{Role: role, FileCapMB: fileCapMB, Share: share, Test: test}})
}

// NewShare lets one person join a workspace or a project.
func (h *Hub) NewShare(ctx context.Context, workspaceID, projectID, share string, test bool) (Invite, error) {
	part, err := h.core.PartOf(ctx, workspaceID, projectID)
	if err != nil {
		return Invite{}, err
	}
	s := &Space{WorkspaceID: workspaceID, ProjectID: projectID, Name: part.Name, Projects: []string{}}
	for _, p := range part.Projects {
		s.Projects = append(s.Projects, p.Name)
	}
	return h.offer(ctx, offer{Invite: Invite{Space: s, Share: share, Test: test}})
}

func (h *Hub) offer(ctx context.Context, o offer) (Invite, error) {
	me, err := h.core.Profile(ctx)
	if err != nil {
		return Invite{}, err
	}
	if h.net.Node() == "" {
		return Invite{}, ErrOffline
	}
	o.id, o.Code, o.Node, o.Person, o.Name, o.Expires = uuid.NewV7().String(), rand.Text(), h.net.Node(), me.ID, me.Name, time.Now().Add(inviteFor)
	h.mu.Lock()
	defer h.mu.Unlock()
	for code, old := range h.offers {
		if time.Now().After(old.Expires) {
			delete(h.offers, code)
		}
	}
	h.offers[o.Code] = &o
	return o.Invite, nil
}

// take uses an invite up for one person.
func (h *Hub) take(code, person string) (offer, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	o := h.offers[code]
	if o == nil || time.Now().After(o.Expires) || (o.takenBy != "" && o.takenBy != person) {
		return offer{}, ErrInvite
	}
	o.takenBy = person
	return *o, nil
}

// introduction is what each end tells about itself when a channel or a share
// opens.
type introduction struct {
	Code    string       `json:"code,omitempty"`
	Channel string       `json:"channel,omitempty"` // or the share
	Profile core.Profile `json:"profile"`
	Role    core.Remote  `json:"role"`
	Part    core.Part    `json:"part,omitzero"`
	Test    bool         `json:"test,omitempty"`
}

// Accept opens the channel of an invite with one of the own roles. It keeps
// dialing until ctx ends: the other Kandoo gets reachable only some seconds
// after the user has accepted the share of Tailscale.
func (h *Hub) Accept(ctx context.Context, i Invite, side core.Side) (core.Channel, error) {
	if time.Now().After(i.Expires) {
		return core.Channel{}, ErrInvite
	}
	me, err := h.core.Profile(ctx)
	if err != nil {
		return core.Channel{}, err
	}
	if i.Person == me.ID {
		o, err := h.take(i.Code, me.ID)
		if err != nil {
			return core.Channel{}, err
		}
		return h.core.OpenOwnInvite(ctx, o.side.RoleID, side.RoleID)
	}
	if p, err := h.core.Peer(ctx, i.Person); err == nil && p.Blocked {
		return core.Channel{}, core.ErrBlocked
	}
	role, err := h.core.Introduce(ctx, side.RoleID)
	if err != nil {
		return core.Channel{}, err
	}
	var got introduction
	device, err := h.ask(ctx, i.Node, i.Person, "redeem", introduction{Code: i.Code, Profile: me, Role: role, Test: i.Test}, &got)
	if err != nil {
		return core.Channel{}, err
	}
	device.Node = i.Node
	return h.core.OpenExternal(ctx, core.NewExternal{ID: got.Channel, Peer: peerOf(i.Person, got.Profile), Device: device, Remote: got.Role,
		Side: side, FileCapMB: i.FileCapMB, Test: i.Test})
}

// AcceptShare joins what an invite shares, dialing as long as Accept does.
func (h *Hub) AcceptShare(ctx context.Context, i Invite) (core.Share, error) {
	if i.Space == nil || time.Now().After(i.Expires) {
		return core.Share{}, ErrInvite
	}
	me, err := h.core.Profile(ctx)
	if err != nil {
		return core.Share{}, err
	}
	if i.Person == me.ID {
		return core.Share{}, fmt.Errorf("this invite is your own: %w", core.ErrInvalid)
	}
	if p, err := h.core.Peer(ctx, i.Person); err == nil && p.Blocked {
		return core.Share{}, core.ErrBlocked
	}
	var got introduction
	device, err := h.ask(ctx, i.Node, i.Person, "redeem", introduction{Code: i.Code, Profile: me, Test: i.Test}, &got)
	if err != nil {
		return core.Share{}, err
	}
	device.Node = i.Node
	return h.core.OpenShare(ctx, core.NewShare{ID: got.Channel, Peer: peerOf(i.Person, got.Profile), Device: device,
		WorkspaceID: i.Space.WorkspaceID, ProjectID: i.Space.ProjectID, Theirs: got.Part, Test: i.Test})
}

// redeem answers somebody who accepted an invite of this Kandoo.
func (h *Hub) redeem(ctx context.Context, person string, device core.Device, in introduction) (introduction, error) {
	if p, err := h.core.Peer(ctx, person); err == nil && p.Blocked {
		return introduction{}, core.ErrBlocked
	}
	o, err := h.take(in.Code, person)
	if err != nil {
		return introduction{}, err
	}
	me, err := h.core.Profile(ctx)
	if err != nil {
		return introduction{}, err
	}
	if o.Space != nil {
		part, err := h.core.PartOf(ctx, o.Space.WorkspaceID, o.Space.ProjectID)
		if err != nil {
			return introduction{}, err
		}
		_, err = h.core.OpenShare(ctx, core.NewShare{ID: o.id, Peer: peerOf(person, in.Profile), Device: device,
			WorkspaceID: o.Space.WorkspaceID, ProjectID: o.Space.ProjectID, Own: true, Test: o.Test || in.Test})
		return introduction{Channel: o.id, Profile: me, Part: part}, err
	}
	role, err := h.core.Introduce(ctx, o.side.RoleID)
	if err != nil {
		return introduction{}, err
	}
	_, err = h.core.OpenExternal(ctx, core.NewExternal{ID: o.id, Peer: peerOf(person, in.Profile), Device: device, Remote: in.Role,
		Side: o.side, FileCapMB: o.FileCapMB, Test: o.Test || in.Test})
	return introduction{Channel: o.id, Profile: me, Role: role}, err
}

// peerOf trusts the key the connection has proved, not the one in the profile.
func peerOf(person string, p core.Profile) core.Peer {
	return core.Peer{ID: person, BoxKey: p.BoxKey, Name: p.Name, Email: p.Email, Avatar: p.Avatar}
}
