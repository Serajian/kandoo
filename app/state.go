package app

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/Serajian/kandoo/app/changes"
	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
	"github.com/Serajian/kandoo/core/discover"
	"github.com/Serajian/kandoo/core/repo"
	"github.com/Serajian/kandoo/core/speech"
	"github.com/Serajian/kandoo/core/tailnet"
)

// State is everything the interface shows. It is made anew for each change.
// shortcut: all messages are in it each time, send only what changed if that
// gets slow with many thousand messages.
type State struct {
	Version   string
	Test      bool
	Lang      string          // the language to show, fa or en
	Syncing   bool            // what came while Kandoo was closed is still being fetched
	Problem   string          // why agents cannot reach this Kandoo
	SignedOut map[login]bool  // agents the user has to sign in to
	Homes     []discover.Home // config folders of the agents next to the usual ones
	Link      string          // a kandoo:// link that waits for the user
	Update    Update
	Changes   *changes.Version // what came with the version that runs
	Speech    []speech.Pack    // the models that turn speech into text
	HearsMac  bool             // a shared screen can have its sound

	Me         core.Profile
	DeviceID   string
	DeviceName string
	Net        NetView
	Settings   map[string]string // only the ones the user can set
	Git        map[string]bool   // services with a token

	Workspaces []core.Workspace
	Projects   []core.Project
	Links      []core.ProjectLink
	Roles      []RoleView
	Channels   []ChannelView
	Shares     []ShareView
	Invites    []core.Invite
	OldPeers   []string // whose Kandoo knows invites only as links
	Messages   []core.Message
	Jobs       []core.Job     // the board, without what ended long ago, and what sessions without a task ask
	Archived   map[string]int // how many tasks of each project are in the archive
	Sessions   []core.Session
	Late       []agent.Run    // sessions opened from the phone that do not start
	Screens    []agent.Screen // terminals that wait for a key of the user
	Events     []EventView
	Devices    []DeviceView // the user's own others
	Peers      []core.Peer
	Stores     []core.Store
	Kept       []core.Kept
	Snoozes    map[string]time.Time
	Commands   []core.Command // decisions that wait for another device
	Chats      []core.ChatRoom
	Call       *CallView // nil most of the time
	CallOver   CallOver
	Phone      PhoneView
}

type NetView struct {
	Running  bool
	Login    bool // the user has to log in
	Approval bool
	Error    string
	Name     string // the account
	Tailnet  string
	Node     string
	Expiry   time.Time
	Token    bool
	TokenEnd time.Time // zero when Tailscale did not say
}

type RoleView struct {
	core.Role
	Skill     bool // a newer skill waits for a yes
	Repo      *RepoView
	Writing   bool // Claude writes the card
	CardError string
	Logoless  bool // its agent can be asked for a logo
	InClaude  bool // it has a session in the Claude app, which may be asleep
	Deaf      bool // its session is open and hears nothing before the user writes in it
}

type RepoView struct {
	repoSetting
	Service  string
	OwnToken bool
	Trouble  string
	Last     time.Time
}

type ChannelView struct {
	core.Channel
	Online   bool
	LastSeen time.Time
	Problem  string // the two versions do not fit
}

type ShareView struct {
	core.Share
	Online   bool
	OldFiles bool // their Kandoo knows nothing of the files of tasks
	OldLines bool // or of people who write without a role
	LastSeen time.Time
	Problem  string
}

type EventView struct {
	core.Event
	Text string
	URL  string
}

type DeviceView struct {
	core.Device
	Online bool
}

// publicSettings are what the interface may read and set.
var publicSettings = []string{"theme", "language", "badge", "notify_mac", "notify_agents", "notify_devices", "notify_repo", "notify_channels", "chat_notify", core.SettingChatSeen,
	"auto_update", settingLogin, core.SettingAutoDelete, core.SettingJobCheck, "device_name", "welcomed", "zoom", settingSpeech, "speech_told", "side", "list", "people", "drawer", "noise", "maps", "board", "open", "logos_shut", "boards_seen", settingAside, settingPhone, settingCommands}

const settingLogin = "open_at_login"

// settingSpeech is the language the user speaks when they write by voice.
const settingSpeech = "speech_lang"

// settingAside holds the projects the user wants to hear nothing of, as a JSON list of ids.
const settingAside = "aside"

func asideOf(settings map[string]string) map[string]bool {
	var ids []string
	_ = json.Unmarshal([]byte(settings[settingAside]), &ids) // empty until something is set aside
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

func (a *App) lang(settings map[string]string) string {
	return cmp.Or(settings["language"], a.Lang, "en")
}

func (a *App) State(ctx context.Context) (State, error) {
	l := loader{ctx: ctx}
	c := a.core
	settings := load(&l, c.Settings)
	s := State{Version: a.Version, Changes: changes.Of(a.Version), HearsMac: a.HearsMac, Test: a.test, Lang: a.lang(settings), DeviceID: c.DeviceID(), DeviceName: c.DeviceName(ctx),
		Me: load(&l, c.Profile), Workspaces: load(&l, c.Workspaces), Projects: load(&l, c.Projects), Links: load(&l, c.ProjectLinks), Messages: load(&l, c.Messages),
		Sessions: load(&l, c.Sessions), Peers: load(&l, c.Peers), Invites: load(&l, c.Invites), Stores: load(&l, c.Stores), Kept: load(&l, c.Kept),
		Snoozes: load(&l, c.Snoozes), Commands: load(&l, c.Commands), Chats: load(&l, c.ChatRooms), Settings: map[string]string{}, Git: map[string]bool{}, Archived: map[string]int{}, Late: a.server.Late(), Screens: load(&l, a.server.Screens)}
	jobs, asks := load(&l, c.Jobs), load(&l, c.Asks)
	for _, j := range jobs {
		if j.Archived(time.Now()) {
			s.Archived[j.ProjectID]++
		}
	}
	s.Jobs = slices.DeleteFunc(jobs, func(j core.Job) bool { return j.Over() && time.Since(j.DoneAt) > core.BoardKeeps })
	s.Jobs = append(s.Jobs, asks...)
	roles, channels, devices, shares := load(&l, c.Roles), load(&l, c.Channels), load(&l, c.Devices), load(&l, c.Shares)
	logoless := load(&l, c.Logoless)
	events := load(&l, func(ctx context.Context) ([]core.Event, error) { return c.Events(ctx, 500) })
	if l.err != nil {
		return State{}, l.err
	}
	a.mu.Lock()
	s.Syncing, s.Problem, s.SignedOut, s.Homes = a.syncing, a.problem, maps.Clone(a.signedOut), slices.Clone(a.homes)
	cards, cardErrors := slices.Clone(a.cards), maps.Clone(a.cardErrors)
	s.Call, s.CallOver = a.calling.view(), a.callOver
	a.mu.Unlock()
	n := a.net.State()
	s.Net = netView(n)
	if s.Phone, l.err = a.phones.view(settings, n); l.err != nil {
		return State{}, l.err
	}
	s.Net.Node, s.Net.Token = a.net.Node(), a.secret(core.SecretTailscale) != ""
	s.Net.TokenEnd = endOf(settings)
	for _, k := range publicSettings {
		s.Settings[k] = settings[k]
	}
	for _, k := range core.GitServices {
		s.Git[k] = a.secret(core.SecretGit(k)) != ""
	}
	inApp := a.claude.Sessions()
	for _, r := range roles {
		v := RoleView{Role: r, Writing: slices.Contains(cards, r.ID), CardError: cardErrors[r.ID], Logoless: slices.Contains(logoless, r.ID)}
		if !r.Removed && r.DeviceID == "" {
			v.Repo = a.repoView(settings, r.ID)
			_, _, changed, err := a.agents.SkillChange(r)
			v.Skill = err == nil && changed
			open := slices.DeleteFunc(slices.Clone(s.Sessions), func(x core.Session) bool { return x.RoleID != r.ID })
			v.InClaude, v.Deaf = appSession(inApp, r, open) != "", a.deaf(r, open)
		}
		s.Roles = append(s.Roles, v)
	}
	for _, d := range devices {
		if d.PeerID == "" {
			s.Devices = append(s.Devices, DeviceView{Device: d, Online: a.hub.Online(d.ID)})
		}
	}
	seen := func(id string) (at time.Time, problem string) {
		if i := slices.IndexFunc(devices, func(d core.Device) bool { return d.ID == id }); i >= 0 {
			return devices[i].LastSeen, devices[i].Problem
		}
		return at, ""
	}
	old := func(id string, needs int) bool {
		return slices.ContainsFunc(devices, func(d core.Device) bool { return d.ID == id && !d.LastSeen.IsZero() && d.Protocol < needs })
	}
	for _, ch := range channels {
		v := ChannelView{Channel: ch, Online: ch.PeerID == "" || a.hub.Online(ch.RemoteDevice)}
		v.LastSeen, v.Problem = seen(ch.RemoteDevice)
		if ch.Line() && old(ch.RemoteDevice, core.ProtocolLines) {
			v.Problem = cmp.Or(v.Problem, core.ProblemUpdateThere)
		}
		s.Channels = append(s.Channels, v)
	}
	for _, x := range shares {
		v := ShareView{Share: x, Online: a.hub.Online(x.DeviceID)}
		v.LastSeen, v.Problem = seen(x.DeviceID)
		v.OldFiles, v.OldLines = old(x.DeviceID, core.ProtocolFiles), old(x.DeviceID, core.ProtocolLines)
		s.Shares = append(s.Shares, v)
	}
	for _, p := range s.Peers {
		if !slices.ContainsFunc(devices, func(d core.Device) bool { return d.PeerID == p.ID && d.Protocol >= core.ProtocolInvites }) {
			s.OldPeers = append(s.OldPeers, p.ID)
		}
	}
	words := namesOf(s.Lang, roles, channels, s.Peers)
	for _, e := range events {
		v := EventView{Event: e, Text: words.sentence(e)}
		if e.Topic == core.RepoTopic && len(e.Args) == 5 {
			v.URL = e.Args[4]
		}
		s.Events = append(s.Events, v)
	}
	return s, nil
}

func netView(s tailnet.State) NetView {
	return NetView{Running: s.Running, Login: s.LoginURL != "", Approval: s.Approval, Error: s.Error, Name: s.Login, Tailnet: s.Tailnet, Expiry: s.KeyExpiry}
}

func (a *App) repoView(settings map[string]string, roleID string) *RepoView {
	v := &RepoView{repoSetting: repoOf(settings, roleID)}
	if r, err := repo.Parse(v.URL); err == nil {
		v.Service = r.Service
	}
	v.OwnToken = v.Own && a.secret(core.SecretGitRole(roleID)) != ""
	a.mu.Lock()
	defer a.mu.Unlock()
	if w := a.repos[roleID]; w != nil && v.On {
		v.Trouble, v.Last = w.Trouble, w.Last
	}
	return v
}

// loader keeps the first error of many questions to the core.
type loader struct {
	ctx context.Context
	err error
}

func load[T any](l *loader, ask func(context.Context) (T, error)) T {
	var v T
	if l.err == nil {
		v, l.err = ask(l.ctx)
	}
	return v
}
