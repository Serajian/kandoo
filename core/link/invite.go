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

// Invite is all somebody needs to open a channel with one role. It travels
// inside the link, because there is no server that could keep it.
type Invite struct {
	Code      string      `json:"c"`
	Node      string      `json:"n"`
	Person    string      `json:"p"`
	Name      string      `json:"w"`
	Avatar    string      `json:"-"`
	Role      core.Remote `json:"r"`
	FileCapMB int         `json:"f"`
	Share     string      `json:"s,omitempty"` // Tailscale link that makes the node reachable
	Test      bool        `json:"t,omitempty"`
	Expires   time.Time   `json:"e"`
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
	if i.Code == "" || i.Node == "" || i.Role.RoleID == "" || i.FileCapMB <= 0 {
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
	channel string
	side    core.Side
	takenBy string // the person who used it; only they may repeat it
}

// NewInvite lets one person open a channel with a role. side is what this end
// decided for itself.
func (h *Hub) NewInvite(ctx context.Context, side core.Side, fileCapMB int, share string, test bool) (Invite, error) {
	me, err := h.core.Profile(ctx)
	if err != nil {
		return Invite{}, err
	}
	role, err := h.core.Introduce(ctx, side.RoleID)
	if err != nil {
		return Invite{}, err
	}
	if h.net.Node() == "" {
		return Invite{}, ErrOffline
	}
	o := &offer{channel: uuid.NewV7().String(), side: side, Invite: Invite{Code: rand.Text(), Node: h.net.Node(), Person: me.ID, Name: me.Name,
		Role: role, FileCapMB: fileCapMB, Share: share, Test: test, Expires: time.Now().Add(inviteFor)}}
	h.mu.Lock()
	defer h.mu.Unlock()
	for code, old := range h.offers {
		if time.Now().After(old.Expires) {
			delete(h.offers, code)
		}
	}
	h.offers[o.Code] = o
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

// introduction is what each end tells about itself when a channel opens.
type introduction struct {
	Code    string       `json:"code,omitempty"`
	Channel string       `json:"channel,omitempty"`
	Profile core.Profile `json:"profile"`
	Role    core.Remote  `json:"role"`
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
	role, err := h.core.Introduce(ctx, o.side.RoleID)
	if err != nil {
		return introduction{}, err
	}
	_, err = h.core.OpenExternal(ctx, core.NewExternal{ID: o.channel, Peer: peerOf(person, in.Profile), Device: device, Remote: in.Role,
		Side: o.side, FileCapMB: o.FileCapMB, Test: o.Test || in.Test})
	return introduction{Channel: o.channel, Profile: me, Role: role}, err
}

// peerOf trusts the key the connection has proved, not the one in the profile.
func peerOf(person string, p core.Profile) core.Peer {
	return core.Peer{ID: person, BoxKey: p.BoxKey, Name: p.Name, Email: p.Email, Avatar: p.Avatar}
}
