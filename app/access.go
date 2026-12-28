package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/link"
	"github.com/Serajian/kandoo/core/tailnet"
)

// ErrStillShared means that Tailscale took the order but kept the share.
var ErrStillShared = errors.New("Tailscale still shares this device with them")

// Guest is somebody outside who can reach this device through Tailscale. That
// outlives the last channel with them.
type Guest struct {
	Login  string // the Tailscale account
	PeerID string // empty when Kandoo does not know them
	Name   string
	Open   bool // a channel or something shared still needs it
	Away   bool // not connected now, so the end of a channel may not have reached them
}

// tailscale is for what a device may not do for itself.
func (a *App) tailscale() (tailnet.API, error) {
	token := a.secret(core.SecretTailscale)
	if token == "" {
		return tailnet.API{}, ErrNeedToken
	}
	return a.api(token), nil
}

func (a *App) api(token string) tailnet.API {
	if a.API != nil {
		return a.API(token)
	}
	return tailnet.NewAPI(token)
}

// shares asks Tailscale who took an invite for this device.
func (a *App) shares(ctx context.Context) (tailnet.API, []tailnet.Guest, error) {
	s := a.net.State()
	if !s.Running {
		return tailnet.API{}, nil, link.ErrOffline
	}
	api, err := a.tailscale()
	if err != nil {
		return api, nil, err
	}
	all, err := api.Guests(ctx, s.DeviceID)
	return api, all, err
}

func (a *App) guests(ctx context.Context) ([]Guest, error) {
	_, all, err := a.shares(ctx)
	if err != nil {
		return nil, err
	}
	l := loader{ctx: ctx}
	peers, channels, shares, devices := load(&l, a.core.Peers), load(&l, a.core.Channels), load(&l, a.core.Shares), load(&l, a.core.Devices)
	if l.err != nil {
		return nil, l.err
	}
	out := []Guest{}
	for _, g := range all {
		if slices.ContainsFunc(out, func(o Guest) bool { return strings.EqualFold(o.Login, g.Login) }) {
			continue // took two invites
		}
		v := Guest{Login: g.Login, Name: g.Login}
		for _, p := range peers {
			if !strings.EqualFold(p.Email, g.Login) {
				continue
			}
			v.PeerID, v.Name = p.ID, p.Name
			v.Open = v.Open || slices.ContainsFunc(channels, func(c core.Channel) bool { return c.Open && c.DeviceID == "" && c.PeerID == p.ID }) ||
				slices.ContainsFunc(shares, func(s core.Share) bool { return !s.Ended && s.PeerID == p.ID })
			v.Away = v.Away || slices.ContainsFunc(devices, func(d core.Device) bool { return d.PeerID == p.ID && !a.hub.Online(d.ID) })
		}
		out = append(out, v)
	}
	return out, nil
}

// revoke takes the device away from somebody who has nothing open here.
func (a *App) revoke(ctx context.Context, in struct{ Login string }) error {
	now, err := a.guests(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(now, func(g Guest) bool { return strings.EqualFold(g.Login, in.Login) })
	if i < 0 {
		return nil // gone already
	}
	if now[i].Open {
		return fmt.Errorf("a channel with %s is open: %w", in.Login, core.ErrNotAllowed)
	}
	api, all, err := a.shares(ctx)
	if err != nil {
		return err
	}
	theirs := func(g tailnet.Guest) bool { return strings.EqualFold(g.Login, in.Login) }
	for _, g := range all {
		if theirs(g) {
			if err := api.Revoke(ctx, g.InviteID); err != nil {
				return err
			}
		}
	}
	// The documentation does not say what this does to an invite somebody took.
	if _, all, err = a.shares(ctx); err != nil {
		return err
	}
	if slices.ContainsFunc(all, theirs) {
		return ErrStillShared
	}
	return nil
}

const (
	settingTokenEnds = "tailscale_token_ends"
	remindBefore     = 7 * 24 * time.Hour
)

func endOf(settings map[string]string) time.Time {
	t, _ := time.Parse(time.RFC3339, settings[settingTokenEnds]) // zero when nobody knows
	return t
}

// learnTokenEnd asks once in a run when a token ends that was saved before
// Kandoo looked at that.
func (a *App) learnTokenEnd(ctx context.Context) error {
	if a.askedEnd || !a.net.State().Running {
		return nil
	}
	settings, err := a.core.Settings(ctx)
	if err != nil || settings[settingTokenEnds] != "" {
		return err
	}
	api, err := a.tailscale()
	if errors.Is(err, ErrNeedToken) {
		return nil
	}
	a.askedEnd = true
	return a.saveTokenEnd(ctx, api)
}

func (a *App) saveTokenEnd(ctx context.Context, api tailnet.API) error {
	end, err := api.Ends(ctx)
	if err != nil || end.IsZero() {
		a.Log.InfoContext(ctx, "Tailscale does not say when the token ends", "error", err)
		return a.core.SetSetting(ctx, settingTokenEnds, "")
	}
	return a.core.SetSetting(ctx, settingTokenEnds, end.UTC().Format(time.RFC3339))
}

// remind tells once, a week ahead, that the token or the sign-in ends.
func (a *App) remind(ctx context.Context) error {
	l := loader{ctx: ctx}
	settings, held := load(&l, a.core.Settings), load(&l, a.core.Snoozes)
	if l.err != nil {
		return l.err
	}
	if _, quiet := held[core.SnoozeAll]; quiet {
		return nil // it comes after the snooze
	}
	n := names{fa: a.lang(settings) == "fa"}
	for _, x := range []struct {
		id, title, body string
		end             time.Time
	}{
		{"token", n.say("توکن Tailscale به‌زودی تمام می‌شود", "The Tailscale token ends soon"),
			n.say("یکی تازه بساز و در تنظیمات، اتصال‌ها بگذار. کانال‌های باز کار می‌کنند", "Make a new one and put it in Settings, Connections. Open channels keep working"), endOf(settings)},
		{"login", n.say("ورود کندو به Tailscale به‌زودی تمام می‌شود", "The Tailscale sign-in of Kandoo ends soon"),
			n.say("بعد از آن کانال‌ها قطع می‌شوند تا دوباره وارد شوی", "After that the channels are cut off until you sign in again"), a.net.State().KeyExpiry},
	} {
		key, stamp := "reminded_"+x.id, x.end.UTC().Format(time.RFC3339)
		left := time.Until(x.end)
		if x.end.IsZero() || left > remindBefore || left <= 0 || settings[key] == stamp {
			continue
		}
		if err := a.core.SetSetting(ctx, key, stamp); err != nil {
			return err
		}
		days := int(math.Ceil(left.Hours() / 24))
		a.Shell.Notify(Note{ID: "ends:" + x.id, Title: x.title, Subtitle: n.say("تا %d روز دیگر", "Within %d days", days), Body: x.body})
	}
	return nil
}
