package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/discover"
	"github.com/Serajian/kandoo/core/link"
	"github.com/Serajian/kandoo/core/repo"
	"github.com/Serajian/kandoo/core/tailnet"
)

var (
	// ErrNeedToken means that this needs the token of Tailscale, and there is none.
	ErrNeedToken = errors.New("this needs a token of Tailscale")
	ErrNetwork   = errors.New("no answer from the other side")
)

// method is one thing the user can do.
type method struct {
	run func(a *App, ctx context.Context, args json.RawMessage) (any, error)
	// about names the argument with the id of what it changes. When that belongs
	// to another device of the user, the call goes there.
	about string
	late  bool // it may wait until that device is on
	any   bool // another device of the user may call it, although it is about nothing
}

func decode[A any](args json.RawMessage) (A, error) {
	var in A
	if len(args) == 0 {
		return in, nil
	}
	d := json.NewDecoder(bytes.NewReader(args))
	d.DisallowUnknownFields() // a typo in the interface shows at once
	if err := d.Decode(&in); err != nil {
		return in, fmt.Errorf("arguments: %w: %w", core.ErrInvalid, err)
	}
	return in, nil
}

func do[A any](f func(a *App, ctx context.Context, in A) (any, error)) func(*App, context.Context, json.RawMessage) (any, error) {
	return func(a *App, ctx context.Context, args json.RawMessage) (any, error) {
		in, err := decode[A](args)
		if err != nil {
			return nil, err
		}
		return f(a, ctx, in)
	}
}

type byID struct{ ID string }

// act is do for what returns nothing but an error.
func act[A any](f func(a *App, ctx context.Context, in A) error) func(*App, context.Context, json.RawMessage) (any, error) {
	return do(func(a *App, ctx context.Context, in A) (any, error) { return nil, f(a, ctx, in) })
}

var methods map[string]method

func init() {
	type A = App
	type C = context.Context
	methods = map[string]method{
		link.MethodAddDevice: {any: true, run: act(func(a *A, ctx C, d core.Device) error { return a.core.AddDevice(ctx, d) })},
		"device.forget":      {any: true, run: act((*App).forgetDevice)},

		"workspace.add":    {run: do((*App).addWorkspace)},
		"workspace.set":    {about: "ID", run: act(func(a *A, ctx C, w core.Workspace) error { return a.core.SetWorkspace(ctx, w) })},
		"workspace.remove": {about: "ID", run: act(func(a *A, ctx C, in byID) error { return a.core.RemoveWorkspace(ctx, in.ID) })},

		"project.add": {run: do(func(a *A, ctx C, in struct{ Name, WorkspaceID string }) (any, error) {
			return a.core.AddProject(ctx, in.Name, in.WorkspaceID)
		})},
		"project.set":    {about: "ID", run: act(func(a *A, ctx C, p core.Project) error { return a.core.SetProject(ctx, p) })},
		"project.lost":   {about: "ID", run: do((*App).lostChannels)},
		"project.move":   {about: "ID", run: act((*App).moveProject)},
		"project.remove": {about: "ID", run: act((*App).removeProject)},
		"project.link":   {about: "A", run: act(func(a *A, ctx C, in struct{ A, B string }) error { return a.core.LinkProjects(ctx, in.A, in.B) })},
		"project.unlink": {about: "A", run: act(func(a *A, ctx C, in struct{ A, B string }) error { return a.core.UnlinkProjects(ctx, in.A, in.B) })},

		"folders":           {run: do((*App).folders)},
		"roles.add":         {run: do((*App).addRoles)},
		"role.set":          {about: "ID", run: act((*App).setRole)},
		"role.card":         {about: "ID", run: act(func(a *A, ctx C, in struct{ ID, Card string }) error { return a.core.SetCard(ctx, in.ID, in.Card) })},
		"role.cardReject":   {about: "ID", run: act(func(a *A, ctx C, in byID) error { return a.core.RejectCard(ctx, in.ID) })},
		"role.install":      {about: "ID", run: act((*App).installAgain)},
		"role.skill":        {about: "ID", run: do((*App).skillChange)},
		"role.skillInstall": {about: "ID", run: act((*App).installSkill)},
		"role.open":         {run: do((*App).openRole)}, // only from this device: it opens a window
		"command.list":      {run: do((*App).commands)},
		"command.run":       {run: do((*App).runCommand)}, // like role.open, and never for another device
		"command.told":      {run: act(func(a *A, _ C, in byID) error { a.server.Told(in.ID); return nil })},
		"screen.press": {run: do(func(a *A, ctx C, in struct{ ID, Seen, Key string }) (any, error) {
			return a.server.Press(ctx, in.ID, in.Seen, in.Key)
		})},
		"screen.aside":     {run: act(func(a *A, _ C, in struct{ ID, Seen string }) error { a.server.Aside(in.ID, in.Seen); return nil })},
		"role.cardWrite":   {run: act((*App).askCard)},
		"agent.signIn":     {run: act((*App).signIn)},
		"role.undelivered": {about: "ID", run: do((*App).undelivered)},
		"role.remove":      {about: "ID", run: act((*App).removeRole)},

		"repo.set":    {about: "RoleID", run: act((*App).changeRepo)},
		"repo.find":   {about: "RoleID", run: do((*App).findRepo)},
		"repo.check":  {about: "RoleID", run: do((*App).checkRepo)},
		"repo.token":  {run: act((*App).setRepoToken)}, // a token stays on the device it was typed on
		"git.token":   {run: act((*App).setGitToken)},
		"git.check":   {run: act((*App).checkGit)},
		"net.token":   {run: act((*App).setNetToken)},
		"net.guests":  {run: func(a *A, ctx C, _ json.RawMessage) (any, error) { return a.guests(ctx) }},
		"net.revoke":  {run: act((*App).revoke)},
		"net.login":   {run: act(func(a *A, ctx C, _ none) error { return a.openHTTPS(a.net.State().LoginURL) })},
		"profile.set": {run: act((*App).setProfile)},
		"setting":     {run: act((*App).setSetting)},
		"snooze": {run: act(func(a *A, ctx C, in struct {
			Scope string
			Until time.Time
		}) error {
			return a.core.Snooze(ctx, in.Scope, in.Until)
		})},

		"channel.defaults": {about: "ID", run: do((*App).defaults)},
		"channel.open":     {about: "A", run: do(func(a *A, ctx C, in struct{ A, B string }) (any, error) { return a.core.OpenInternal(ctx, in.A, in.B) })},
		"channel.openOwn":  {about: "A", run: do(func(a *A, ctx C, in struct{ A, B string }) (any, error) { return a.core.OpenOwnInvite(ctx, in.A, in.B) })},
		"channel.side": {about: "ID", run: act(func(a *A, ctx C, in struct {
			ID   string
			Side core.Side
		}) error {
			return a.core.SetSide(ctx, in.ID, in.Side)
		})},
		"channel.cap": {about: "ID", run: act(func(a *A, ctx C, in struct {
			ID string
			MB int
		}) error {
			return a.core.AskFileCap(ctx, in.ID, in.MB)
		})},
		"channel.capAnswer":    {about: "ID", run: act(func(a *A, ctx C, in answer) error { return a.core.AnswerFileCap(ctx, in.ID, in.Yes) })},
		"channel.accessAnswer": {about: "ID", run: act(func(a *A, ctx C, in answer) error { return a.core.AnswerAccess(ctx, in.ID, in.Yes) })},
		"channel.close": {about: "ID", run: act(func(a *A, ctx C, in struct {
			ID   string
			Drop bool
		}) error {
			return a.core.CloseChannel(ctx, in.ID, in.Drop)
		})},
		"channel.store": {run: act((*App).setChannelStore)},
		"peer.block": {run: act(func(a *A, ctx C, in struct {
			ID      string
			Blocked bool
		}) error {
			return a.core.Block(ctx, in.ID, in.Blocked)
		})},

		"invite.new":    {run: do((*App).newInvite)},
		"invite.read":   {run: do((*App).readInvite)},
		"invite.accept": {run: do((*App).acceptInvite)},
		"share.new":     {run: do((*App).newShare)},
		"share.offer": {run: act(func(a *A, ctx C, in struct {
			WorkspaceID, ProjectID string
			Peers                  []string
		}) error {
			return a.core.OfferShare(ctx, in.Peers, in.WorkspaceID, in.ProjectID, a.test)
		})},
		"share.cancel": {run: act(func(a *A, ctx C, in byID) error { return a.core.CancelInvite(ctx, in.ID) })},
		"share.answer": {run: act(func(a *A, ctx C, in struct {
			ID  string
			Yes bool
		}) error {
			return a.core.AnswerInvite(ctx, in.ID, in.Yes)
		})},
		"share.board": {run: act(func(a *A, ctx C, in struct {
			ID string
			On bool
		}) error {
			return a.core.SetBoard(ctx, in.ID, in.On)
		})},
		"share.end": {run: act(func(a *A, ctx C, in byID) error { return a.core.EndShare(ctx, in.ID) })},
		"ask.new": {run: act(func(a *A, ctx C, in struct{ RoleID, RemoteID string }) error {
			return a.core.AskChannel(ctx, in.RoleID, in.RemoteID)
		})},
		"ask.cancel": {run: act(func(a *A, ctx C, in byID) error { return a.core.CancelAsk(ctx, in.ID) })},
		"ask.accept": {run: do(func(a *A, ctx C, in struct {
			ID   string
			Side core.Side
		}) (any, error) {
			return a.core.AcceptAsk(ctx, in.ID, in.Side)
		})},
		"ask.decline": {run: act(func(a *A, ctx C, in byID) error { return a.core.DeclineAsk(ctx, in.ID) })},
		"device.link": {run: do(func(a *A, _ C, _ none) (any, error) {
			address, err := a.hub.NewDeviceLink()
			if err != nil {
				return nil, err
			}
			return linkView(address), nil
		})},
		"device.join":   {run: act((*App).join)},
		"device.remove": {run: act((*App).removeDevice)},
		"phone.answer":  {run: act(func(a *A, ctx C, in answer) error { return a.phones.allow(ctx, in.ID, in.Yes) })},
		"phone.remove":  {run: act(func(a *A, ctx C, in byID) error { return a.phones.remove(ctx, in.ID) })},

		"message.send": {about: "FromRole", run: do((*App).send)},
		"message.write": {run: do(func(a *A, ctx C, in struct {
			RemoteID string
			core.NewMessage
		}) (any, error) {
			return a.core.WriteTo(ctx, in.RemoteID, in.NewMessage)
		})},
		"role.write": {about: "ID", run: do(func(a *A, ctx C, in struct {
			ID string
			core.NewMessage
		}) (any, error) {
			return a.core.WriteToOwn(ctx, in.ID, in.NewMessage)
		})},
		"message.approve": {about: "ID", late: true, run: act(func(a *A, ctx C, in struct {
			ID    string
			Later bool // a task that stays on the board for now
		}) error {
			approve := a.core.Approve
			if in.Later {
				approve = a.core.ApproveLater
			}
			_, err := approve(ctx, in.ID)
			return err
		})},
		"message.reject": {about: "ID", late: true, run: act(func(a *A, ctx C, in struct{ ID, Reason string }) error {
			_, err := a.core.Reject(ctx, in.ID, in.Reason)
			return err
		})},
		"message.reopen": {about: "ID", run: act(func(a *A, ctx C, in byID) error { _, err := a.core.Reopen(ctx, in.ID); return err })},
		"message.remind": {about: "ID", run: act(func(a *A, ctx C, in struct{ ID, Role string }) error { return a.core.Remind(ctx, in.ID, in.Role, true) })},
		"message.wipe":   {any: true, run: do((*App).wipe)},
		"file.show":      {run: act((*App).showFile)},
		"file.look":      {run: do((*App).lookAtFile)},
		"file.paste": {run: do(func(a *A, _ C, in struct {
			Name string
			Data []byte
		}) (any, error) {
			return a.core.PastedFile(in.Name, in.Data)
		})},

		"job.add": {about: "ProjectID", run: do(func(a *A, ctx C, in core.NewJob) (any, error) {
			in.FromRole = "" // what the user makes is never the work of an agent
			return a.core.AddJob(ctx, in)
		})},
		"job.logos": {run: act((*App).askLogos)},
		"job.edit": {about: "ID", run: act(func(a *A, ctx C, in struct {
			ID string
			core.JobEdit
		}) error {
			_, err := a.core.EditJob(ctx, in.ID, "", in.JobEdit)
			return err
		})},
		"job.note": {about: "ID", run: act(func(a *A, ctx C, in struct{ ID, Text string }) error {
			_, err := a.core.NoteJob(ctx, in.ID, "", in.Text)
			return err
		})},
		"job.ask":   {about: "ID", run: act(func(a *A, ctx C, in byID) error { _, err := a.core.AskJob(ctx, in.ID); return err })},
		"job.raise": {about: "ID", run: act(func(a *A, ctx C, in byID) error { _, err := a.core.RaiseJob(ctx, in.ID); return err })},
		"job.order": {run: act(func(a *A, ctx C, in struct {
			State core.JobState
			IDs   []string
		}) error {
			return a.core.OrderJobs(ctx, in.State, in.IDs)
		})},
		"job.stop": {run: act(func(a *A, ctx C, in struct{ IDs []string }) error { return a.core.StopLine(ctx, in.IDs) })},
		"job.move": {about: "ID", run: act(func(a *A, ctx C, in struct {
			ID, Note string
			To       core.JobState
		}) error {
			_, err := a.core.MoveJob(ctx, in.ID, "", in.To, in.Note)
			return err
		})},
		"job.answer": {about: "ID", run: act(func(a *A, ctx C, in struct {
			ID, Ask string
			core.AskAnswer
		}) error {
			_, err := a.core.AnswerJob(ctx, in.ID, in.Ask, in.AskAnswer)
			return err
		})},
		"job.review": {about: "ID", run: act(func(a *A, ctx C, in struct {
			ID, Note string
			OK       bool
		}) error {
			_, err := a.core.ReviewJob(ctx, in.ID, "", in.OK, in.Note, nil)
			return err
		})},
		"wish.answer": {run: act(func(a *A, ctx C, in struct {
			ID, Reason string
			OK         bool
		}) error {
			return a.core.AnswerWish(ctx, in.ID, in.OK, in.Reason)
		})},
		"job.archive": {run: do(func(a *A, ctx C, in core.ArchiveQuery) (any, error) { return a.core.Archive(ctx, in) })},
		"job.one":     {run: do(func(a *A, ctx C, in byID) (any, error) { return a.core.Job(ctx, in.ID) })},
		"job.see":     {run: act(func(a *A, ctx C, in byID) error { return a.core.SeeJob(ctx, in.ID) })},
		"wish.forget": {run: act(func(a *A, ctx C, in byID) error { return a.core.ForgetWish(ctx, in.ID) })},

		"chat.list":    {run: do(func(a *A, ctx C, in byID) (any, error) { return a.chatTalk(ctx, in.ID) })},
		"chat.topic":   {run: act(func(a *A, ctx C, in core.NewChatTopic) error { return a.core.StartTopic(ctx, in) })},
		"chat.end":     {run: act(func(a *A, ctx C, in struct{ ID, At string }) error { return a.core.EndTopic(ctx, in.ID, in.At) })},
		"chat.untopic": {run: act(func(a *A, ctx C, in byID) error { return a.core.DropTopic(ctx, in.ID) })},
		"chat.send":    {run: do(func(a *A, ctx C, in core.NewChat) (any, error) { return a.core.SendChat(ctx, in) })},
		"chat.look":    {run: act((*App).lookAtChat)},
		"chat.media":   {run: do((*App).chatMedia)},
		"chat.show":    {run: act((*App).showChatFile)},
		"chat.heard":   {run: act(func(a *A, ctx C, in struct{ ID, Text string }) error { return a.core.HearChat(ctx, in.ID, in.Text) })},
		"chat.wipe":    {run: do(func(a *A, ctx C, in core.ChatWipe) (any, error) { return a.core.WipeChats(ctx, in) })},
		"call.start":   {run: do((*App).startCall)},
		"call.answer":  {run: act((*App).answerCall)},
		"call.say":     {run: act((*App).sayInCall)},
		"call.end":     {run: act((*App).endCall)},
		"call.unheard": {run: act((*App).unheard)},
		"call.report":  {run: act((*App).reportCall)},
		"chat.hand": {run: act(func(a *A, ctx C, in struct {
			RoleID, Note string
			IDs          []string
			PeerID       string // the whole conversation instead of IDs
			New          bool   // of that only what came since the last time
			TopicID      string // or one topic
		}) error {
			switch {
			case in.TopicID != "":
				return a.core.HandOverTopic(ctx, in.RoleID, in.Note, in.TopicID)
			case in.PeerID != "":
				return a.core.HandOverAll(ctx, in.RoleID, in.Note, in.PeerID, in.New)
			}
			return a.core.HandOver(ctx, in.RoleID, in.Note, in.IDs)
		})},

		"store.put":    {run: do((*App).putStore)},
		"store.remove": {run: act(func(a *A, ctx C, in byID) error { return a.stores.Remove(ctx, in.ID) })},
		"store.move": {run: act(func(a *A, ctx C, in struct {
			From, To string
			Remove   bool
		}) error {
			// It can take long, and goes on when the window is closed.
			return a.stores.Move(context.WithoutCancel(ctx), in.From, in.To, in.Remove)
		})},

		"avatar.set":   {about: "ID", run: act((*App).setAvatar)},
		"avatar.photo": {run: act((*App).setPhoto)}, // only for what this device owns: the space is known here
		"avatar.large": {run: do(func(a *A, ctx C, in struct{ Photo string }) (any, error) { return a.stores.Picture(ctx, in.Photo) })},

		"backup.make": {run: do((*App).backup)},
		"report.make": {run: do((*App).report)},
		"pick.folder": {run: do(func(a *A, _ C, _ none) (any, error) { return a.Shell.PickFolder() })},
		"pick.files":  {run: do(func(a *A, _ C, _ none) (any, error) { return a.Shell.PickFiles() })},
		"copy":        {run: act(func(a *A, _ C, in struct{ Text string }) error { a.Shell.Copy(in.Text); return nil })},
		"url.open":    {run: act(func(a *A, _ C, in struct{ URL string }) error { return a.openHTTPS(in.URL) })},
	}
}

type answer struct {
	ID  string
	Yes bool
}

// Call runs what the user asked for, here or on the device it belongs to.
func (a *App) Call(ctx context.Context, name string, args json.RawMessage) (any, error) {
	m, ok := methods[name]
	if !ok {
		return nil, fmt.Errorf("method %q: %w", name, core.ErrInvalid)
	}
	id, device, err := a.owner(ctx, m, args)
	if err != nil {
		return nil, err
	}
	if device == "" {
		return m.run(a, ctx, args)
	}
	out, err := a.hub.Call(ctx, device, name, args)
	if errors.Is(err, link.ErrDeviceOff) && m.late {
		return nil, a.core.AddCommand(ctx, core.Command{DeviceID: device, Method: name, Args: string(args), About: id})
	}
	return out, err
}

func (a *App) owner(ctx context.Context, m method, args json.RawMessage) (id, device string, err error) {
	if m.about == "" {
		return "", "", nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(args, &fields); err != nil {
		return "", "", fmt.Errorf("arguments: %w", core.ErrInvalid)
	}
	if err := json.Unmarshal(fields[m.about], &id); err != nil {
		return "", "", fmt.Errorf("argument %s: %w", m.about, core.ErrInvalid)
	}
	device, err = a.core.OwnerOf(ctx, id)
	return id, device, err
}

// answer runs what another device of the user asks for.
func (a *App) answer(ctx context.Context, name string, args json.RawMessage) (any, error) {
	m := methods[name]
	if m.about == "" && !m.any {
		return nil, fmt.Errorf("method %q for another device: %w", name, core.ErrNotAllowed)
	}
	if _, device, err := a.owner(ctx, m, args); err != nil {
		return nil, err
	} else if device != "" {
		return nil, core.ErrElsewhere // it must not travel in circles
	}
	return m.run(a, ctx, args)
}

var codes = []struct {
	err  error
	code string
}{
	{core.ErrElsewhere, "elsewhere"}, {core.ErrClosed, "closed"}, {core.ErrBlocked, "blocked"}, {core.ErrTooBig, "too_big"},
	{core.ErrWrongStatus, "too_late"}, {core.ErrReminderCap, "reminders"}, {core.ErrPassword, "password"},
	{link.ErrOffline, "offline"}, {link.ErrInvite, "invite"}, {link.ErrDeviceOff, "device_off"}, {errInCall, "in_call"}, {errSignedOut, "signed_out"},
	{ErrNeedToken, "need_token"}, {tailnet.ErrToken, "ts_token"}, {ErrNetwork, "no_answer"}, {ErrStillShared, "still_shared"}, {ErrDownload, "download"},
	{repo.ErrToken, "token"}, {repo.ErrAccess, "access"},
	{core.ErrNotAllowed, "not_allowed"}, {core.ErrConflict, "exists"}, {core.ErrNotFound, "not_found"}, {core.ErrInvalid, "invalid"},
}

// codeOf is a word the interface has a sentence for. An error from another
// device comes as text only.
func codeOf(err error) string {
	for _, c := range codes {
		if errors.Is(err, c.err) || strings.Contains(err.Error(), c.err.Error()) {
			return c.code
		}
	}
	return ""
}

// Answer is what the interface gets for a call.
type Answer struct {
	Value any
	Code  string // a known kind of trouble
	Error string
}

func Reply(v any, err error) Answer {
	if err != nil {
		return Answer{Code: cmp.Or(codeOf(err), "other"), Error: err.Error()}
	}
	return Answer{Value: v}
}

func (a *App) openHTTPS(address string) error {
	if !strings.HasPrefix(address, "https://") {
		return fmt.Errorf("address: %w", core.ErrInvalid)
	}
	return a.Shell.OpenURL(address)
}

func (a *App) addWorkspace(ctx context.Context, in struct {
	Name, Note string
}) (any, error) {
	return a.core.AddWorkspace(ctx, in.Name, in.Note)
}

type move struct {
	ID          string
	With        []string // more projects of the same device that move along
	WorkspaceID string
	Keep        bool
}

func (m move) all() []string { return append([]string{m.ID}, m.With...) }

func (a *App) lostChannels(ctx context.Context, in move) (any, error) {
	return a.core.LostChannels(ctx, in.all(), in.WorkspaceID)
}

func (a *App) moveProject(ctx context.Context, in move) error {
	return a.core.MoveProjects(ctx, in.all(), in.WorkspaceID, in.Keep)
}

func (a *App) removeProject(ctx context.Context, in byID) error {
	roles, err := a.core.Roles(ctx)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if r.ProjectID == in.ID && !r.Removed {
			if err := a.removeRole(ctx, byID{r.ID}); err != nil {
				return err
			}
		}
	}
	return a.core.RemoveProject(ctx, in.ID)
}

// folders lists where the agents have worked and what has no mailbox yet.
func (a *App) folders(ctx context.Context, _ none) (any, error) {
	a.findHomes() // the interface names them
	all, err := discover.Folders(a.Home)
	if err != nil {
		return nil, err
	}
	roles, err := a.core.Roles(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(f discover.Folder) bool {
		return slices.ContainsFunc(roles, func(r core.Role) bool { return !r.Removed && r.DeviceID == "" && r.Folder == f.Path })
	}), nil
}

type newRoles struct {
	ProjectID string
	Card      bool // Claude writes the cards
	Folders   []struct {
		Path   string
		Agents []core.Agent
		Home   string // of the first agent
		Name   string
	}
}

func (a *App) addRoles(ctx context.Context, in newRoles) (any, error) {
	out := []core.Role{}
	for _, f := range in.Folders {
		if len(f.Agents) == 0 {
			return out, fmt.Errorf("a folder without an agent: %w", core.ErrInvalid)
		}
		r, err := a.core.AddRole(ctx, core.NewRole{ProjectID: in.ProjectID, Name: f.Name, Folder: f.Path, Agents: f.Agents, Home: f.Home})
		if err != nil {
			return out, err
		}
		out = append(out, r)
		if err := a.install(ctx, r); err != nil {
			return out, err
		}
		if address := repo.Remote(ctx, r.Folder); address != "" {
			if _, err := repo.Parse(address); err == nil {
				if err := a.setRepo(ctx, r.ID, repoSetting{URL: address, Poll: true, Every: 10}); err != nil {
					return out, err
				}
			}
		}
		if in.Card && wantsCard(r) && slices.Contains(r.Agents, core.Claude) {
			if err := a.askCard(ctx, byID{r.ID}); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

func (a *App) setRole(ctx context.Context, r core.Role) error {
	old, err := a.core.Role(ctx, r.ID)
	if err != nil {
		return err
	}
	if err := a.core.SetRole(ctx, r); err != nil || slices.Equal(old.Agents, r.Agents) {
		return err
	}
	now, err := a.core.Role(ctx, r.ID)
	if err != nil {
		return err
	}
	if err := a.agents.Uninstall(ctx, old); err != nil {
		return err
	}
	return a.install(ctx, now)
}

func (a *App) installAgain(ctx context.Context, in byID) error {
	r, err := a.core.Role(ctx, in.ID)
	if err != nil {
		return err
	}
	return a.install(ctx, r)
}

func (a *App) skillChange(ctx context.Context, in byID) (any, error) {
	r, err := a.core.Role(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	old, text, _, err := a.agents.SkillChange(r)
	return struct{ Old, New string }{old, text}, err
}

// mostLogos is how many tasks one press may put on the board.
const mostLogos = 10

func (a *App) askLogos(ctx context.Context, in struct{ Roles []string }) error {
	if len(in.Roles) > mostLogos {
		return fmt.Errorf("more than %d roles at once: %w", mostLogos, core.ErrInvalid)
	}
	settings, err := a.core.Settings(ctx)
	if err != nil {
		return err
	}
	n := names{fa: a.lang(settings) == "fa"}
	return a.core.AskLogos(ctx, in.Roles, n.say("لوگوی این نقش و پروژه‌اش", "A logo for this role and its project"),
		n.say("هر کدام از نقش و پروژه که عکس ندارد، لوگو بگیرد. راهش در اسکیل kandoo، بخش «Name and avatar» است: اول در پوشه بگرد. اگر لوگویی نبود، یکی طراحی کن، عکسش را همراه سؤال روی همین کار نشانم بده و فقط با تأیید من بگذار. اگر هر دو عکس دارند، کار تمام است.",
			"Whichever of the role and its project has no picture gets a logo. The kandoo skill says how, under “Name and avatar”: search the folder first. If there is none, design one, show me its picture with a question on this task, and set it only after my yes. If both have a picture, this is done."))
}

func (a *App) installSkill(ctx context.Context, in byID) error {
	r, err := a.core.Role(ctx, in.ID)
	if err != nil {
		return err
	}
	defer a.changed()
	return a.agents.InstallSkill(r)
}

func (a *App) undelivered(ctx context.Context, in byID) (any, error) {
	channels, messages, err := a.core.Undelivered(ctx, in.ID)
	return struct{ Channels, Messages int }{channels, messages}, err
}

func (a *App) removeRole(ctx context.Context, in byID) error {
	r, err := a.core.Role(ctx, in.ID)
	if err != nil {
		return err
	}
	if err := a.core.RemoveRole(ctx, in.ID); err != nil {
		return err
	}
	return errors.Join(a.agents.Uninstall(ctx, r), a.setSecret(core.SecretGitRole(in.ID), ""), a.core.SetSetting(ctx, repoKey+in.ID, ""))
}

func (a *App) changeRepo(ctx context.Context, in struct {
	RoleID string
	Repo   repoSetting
}) error {
	return a.setRepo(ctx, in.RoleID, in.Repo)
}

type ofRole struct{ RoleID string }

func (a *App) findRepo(ctx context.Context, in ofRole) (any, error) {
	r, err := a.core.Role(ctx, in.RoleID)
	if err != nil {
		return nil, err
	}
	return repo.Remote(ctx, r.Folder), nil
}

func (a *App) checkRepo(ctx context.Context, in ofRole) (any, error) {
	settings, err := a.core.Settings(ctx)
	if err != nil {
		return nil, err
	}
	s := repoOf(settings, in.RoleID)
	r, err := repo.Parse(s.URL)
	if err != nil {
		return nil, err
	}
	return repo.NewClient(r.Service, a.repoToken(in.RoleID, s, r)).Last(ctx, r)
}

func (a *App) setRepoToken(_ context.Context, in struct{ RoleID, Token string }) error {
	defer a.changed()
	return a.setSecret(core.SecretGitRole(in.RoleID), strings.TrimSpace(in.Token))
}

type gitToken struct{ Service, Token string }

func (a *App) setGitToken(ctx context.Context, in gitToken) error {
	if !slices.Contains(core.GitServices, in.Service) {
		return fmt.Errorf("git service: %w", core.ErrInvalid)
	}
	in.Token = strings.TrimSpace(in.Token)
	if in.Token != "" {
		if err := repo.NewClient(in.Service, in.Token).Account(ctx); err != nil {
			return err
		}
	}
	defer a.changed()
	return a.setSecret(core.SecretGit(in.Service), in.Token)
}

func (a *App) checkGit(ctx context.Context, in struct{ Service string }) error {
	if !slices.Contains(core.GitServices, in.Service) {
		return fmt.Errorf("git service: %w", core.ErrInvalid)
	}
	return repo.NewClient(in.Service, a.secret(core.SecretGit(in.Service))).Account(ctx)
}

func (a *App) setNetToken(ctx context.Context, in struct{ Token string }) error {
	in.Token = strings.TrimSpace(in.Token)
	defer a.changed()
	if in.Token == "" {
		return errors.Join(a.setSecret(core.SecretTailscale, ""), a.core.SetSetting(ctx, settingTokenEnds, ""))
	}
	s, api := a.net.State(), a.api(in.Token)
	if !s.Running {
		return link.ErrOffline
	}
	if err := api.Check(ctx, s.DeviceID); err != nil {
		return err
	}
	if err := a.setSecret(core.SecretTailscale, in.Token); err != nil {
		return err
	}
	return a.saveTokenEnd(ctx, api)
}

func (a *App) setProfile(ctx context.Context, in struct{ Name string }) error {
	p, err := a.core.Profile(ctx)
	if err != nil {
		return err
	}
	return a.core.SetProfile(ctx, strings.TrimSpace(in.Name), p.Email, p.Avatar)
}

func (a *App) setSetting(ctx context.Context, in struct{ Key, Value string }) error {
	if !slices.Contains(publicSettings, in.Key) {
		return fmt.Errorf("setting %q: %w", in.Key, core.ErrInvalid)
	}
	if in.Key == settingLogin {
		if err := a.Shell.OpenAtLogin(in.Value != "0"); err != nil {
			return err
		}
	}
	return a.core.SetSetting(ctx, in.Key, in.Value)
}

func (a *App) defaults(ctx context.Context, in byID) (any, error) {
	side, mb, err := a.core.Defaults(ctx, in.ID)
	return struct {
		Side      core.Side
		FileCapMB int
	}{side, mb}, err
}

func (a *App) setChannelStore(ctx context.Context, in struct{ ID, StoreID string }) error {
	if in.StoreID == "" {
		return a.stores.Stop(ctx, in.ID)
	}
	return a.stores.Use(ctx, in.StoreID, in.ID)
}

// LinkView is a link, and as a QR code when it is short enough for one.
type LinkView struct {
	Link, QR string // QR is a path for an SVG
	Size     int
}

func linkView(address string) LinkView {
	out := LinkView{Link: address}
	if q, err := qrcode.New(address, qrcode.Low); err == nil {
		dots := q.Bitmap()
		var path strings.Builder
		for y, row := range dots {
			for x, dark := range row {
				if dark {
					fmt.Fprintf(&path, "M%d %dh1v1h-1z", x, y)
				}
			}
		}
		out.QR, out.Size = path.String(), len(dots)
	}
	return out
}

// shareNode makes a Tailscale link for somebody who cannot reach this device yet.
func (a *App) shareNode(ctx context.Context, reachable bool) (string, error) {
	if reachable {
		return "", nil
	}
	api, err := a.tailscale()
	if err != nil {
		return "", err
	}
	s := a.net.State()
	if !s.Running {
		return "", link.ErrOffline
	}
	return api.Share(ctx, s.DeviceID)
}

func (a *App) newShare(ctx context.Context, in struct {
	WorkspaceID, ProjectID string
	Here                   bool
}) (any, error) {
	share, err := a.shareNode(ctx, in.Here)
	if err != nil {
		return nil, err
	}
	i, err := a.hub.NewShare(ctx, in.WorkspaceID, in.ProjectID, share, a.test)
	if err != nil {
		return nil, err
	}
	return linkView(i.Link()), nil
}

func (a *App) newInvite(ctx context.Context, in struct {
	Side      core.Side
	FileCapMB int
	Here      bool // the other one is in the same Tailscale network
}) (any, error) {
	share, err := a.shareNode(ctx, in.Here)
	if err != nil {
		return nil, err
	}
	i, err := a.hub.NewInvite(ctx, in.Side, in.FileCapMB, share, a.test)
	if err != nil {
		return nil, err
	}
	return linkView(i.Link()), nil
}

func (a *App) readInvite(ctx context.Context, in struct{ Link string }) (any, error) {
	i, err := link.ParseInvite(in.Link)
	if err != nil {
		return nil, err
	}
	p, err := a.core.Peer(ctx, i.Person)
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		return nil, err
	}
	return struct {
		Name      string
		Known     bool // there is a channel with this person already
		Blocked   bool
		Own       bool
		Role      core.Remote
		Space     *link.Space // instead of a role
		FileCapMB int
		Test      bool
		Expired   bool
	}{i.Name, p.ID != "", p.Blocked, i.Person == a.core.Identity().ID(), i.Role, i.Space, i.FileCapMB, i.Test, time.Now().After(i.Expires)}, nil
}

// acceptWait is long enough for the user to accept the share in the browser.
const acceptWait = 5 * time.Minute

func (a *App) acceptInvite(ctx context.Context, in struct {
	Link string
	Side core.Side
}) (any, error) {
	i, err := link.ParseInvite(in.Link)
	if err != nil {
		return nil, err
	}
	if i.Test != a.test {
		return nil, fmt.Errorf("the invite is for the other mode: %w", core.ErrNotAllowed)
	}
	reachable, err := a.reaches(ctx, i.Node)
	if err != nil {
		return nil, err
	}
	if i.Share != "" && !reachable {
		api, err := a.tailscale()
		if err != nil || api.AcceptShare(ctx, i.Share) != nil {
			if err := a.openHTTPS(i.Share); err != nil {
				return nil, err
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, acceptWait)
	defer cancel()
	var out any
	if i.Space != nil {
		out, err = a.hub.AcceptShare(ctx, i)
	} else {
		out, err = a.hub.Accept(ctx, i, in.Side)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, ErrNetwork
	}
	return out, err
}

// reaches says whether a device is connected with this one. That it once was is
// not enough, its owner may have taken the share back.
func (a *App) reaches(ctx context.Context, node string) (bool, error) {
	all, err := a.core.Devices(ctx)
	return slices.ContainsFunc(all, func(d core.Device) bool { return d.Node == node && a.hub.Online(d.ID) }), err
}

func (a *App) join(ctx context.Context, in struct{ Link string }) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	err := a.hub.Join(ctx, in.Link)
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrNetwork
	}
	return err
}

func (a *App) removeDevice(ctx context.Context, in byID) error {
	d, err := a.core.Device(ctx, in.ID)
	if err != nil {
		return err
	}
	if d.PeerID != "" {
		return core.ErrNotAllowed
	}
	api, err := a.tailscale()
	if err != nil {
		return err
	}
	// First out of the network: without that a stolen laptop could still call.
	if d.Node != "" {
		if err := api.Remove(ctx, tailnet.DeviceOf(d.Node)); err != nil {
			return err
		}
	}
	others, err := a.core.Devices(ctx)
	if err != nil {
		return err
	}
	if err := a.forgetDevice(ctx, forget{ID: d.ID}); err != nil {
		return err
	}
	args, err := json.Marshal(forget{ID: d.ID, Heir: a.core.DeviceID()})
	if err != nil {
		return err
	}
	for _, o := range others {
		if o.PeerID == "" && o.ID != d.ID {
			if err := a.core.AddCommand(ctx, core.Command{DeviceID: o.ID, Method: "device.forget", Args: string(args)}); err != nil {
				return err
			}
		}
	}
	return a.stores.Rotate(ctx)
}

type forget struct{ ID, Heir string }

func (a *App) forgetDevice(ctx context.Context, in forget) error {
	err := a.core.RemoveDevice(ctx, in.ID, in.Heir)
	if errors.Is(err, core.ErrNotFound) {
		return nil
	}
	a.hub.Drop(in.ID)
	return err
}

func (a *App) send(ctx context.Context, m core.NewMessage) (any, error) {
	if device, err := a.core.OwnerOf(ctx, m.FromRole); err != nil {
		return nil, err
	} else if device == "" {
		m.Manual, m.Session = true, ""
	}
	return a.core.Send(ctx, m)
}

// wipe clears messages wherever they are kept.
func (a *App) wipe(ctx context.Context, in struct{ IDs []string }) (any, error) {
	var here []string
	there := map[string][]string{}
	for _, id := range in.IDs {
		device, err := a.core.OwnerOf(ctx, id)
		if err != nil {
			return nil, err
		}
		if device != "" {
			there[device] = append(there[device], id)
			continue
		}
		here = append(here, id)
	}
	n, err := a.core.Wipe(ctx, here)
	if err != nil {
		return nil, err
	}
	var errs []error
	for device, ids := range there {
		args, err := json.Marshal(struct{ IDs []string }{ids})
		if err == nil {
			_, err = a.hub.Call(ctx, device, "message.wipe", args)
		}
		errs = append(errs, err)
	}
	return n, errors.Join(errs...)
}

// showFile shows an attachment in the Finder. Kandoo never opens one by itself:
// a file from somebody else may be a program.
func (a *App) showFile(ctx context.Context, in byID) error {
	f, err := a.attachment(ctx, in.ID)
	if err != nil {
		return err
	}
	path, err := a.core.NamedFile(f)
	if err != nil {
		return err
	}
	return a.Shell.Reveal(path)
}

// lookAtFile gives the page a picture: an attachment, or a file that the user is
// about to attach.
func (a *App) lookAtFile(ctx context.Context, in struct{ Key string }) (any, error) {
	path := in.Key
	if !filepath.IsAbs(path) {
		f, err := a.attachment(ctx, in.Key)
		if err != nil {
			return nil, err
		}
		path = a.core.FilePath(f.ID)
	}
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("not a file: %w", core.ErrInvalid)
	case info.Size() > chatPicture:
		return nil, core.ErrTooBig
	}
	m, err := media(path)
	if err != nil && !filepath.IsAbs(in.Key) {
		return a.drawing(ctx, in.Key)
	}
	return m, err
}

// drawing gives the page an SVG, but only one that an agent of this user showed
// with a question. A colleague cannot send one that is drawn.
func (a *App) drawing(ctx context.Context, id string) (any, error) {
	jobs, err := a.jobsAndAsks(ctx)
	if err != nil {
		return nil, err
	}
	for _, j := range jobs {
		for _, f := range j.Ask.Pictures() {
			if f.ID != id {
				continue
			}
			b, err := os.ReadFile(a.core.FilePath(id))
			if err == nil && !core.IsSVG(b) {
				err = core.ErrInvalid
			}
			return Media{Type: "image/svg+xml", Data: b}, err
		}
	}
	return nil, fmt.Errorf("no picture: %w", core.ErrInvalid)
}

// jobsAndAsks are all cards that can carry a picture.
func (a *App) jobsAndAsks(ctx context.Context) ([]core.Job, error) {
	jobs, err := a.core.Jobs(ctx)
	if err != nil {
		return nil, err
	}
	asks, err := a.core.Asks(ctx)
	return append(jobs, asks...), err
}

// attachment finds a file of a message or a task that is on this computer.
func (a *App) attachment(ctx context.Context, id string) (f core.File, err error) {
	all, err := a.core.Messages(ctx)
	if err != nil {
		return f, err
	}
	jobs, err := a.jobsAndAsks(ctx)
	if err != nil {
		return f, err
	}
	var files []core.File
	for _, m := range all {
		files = append(files, m.Files...)
	}
	for _, j := range jobs {
		files = append(files, j.Files...)
		for _, f := range j.Ask.Pictures() {
			files = append(files, *f)
		}
		for _, w := range j.Wishes {
			if w.Files != nil {
				files = append(files, *w.Files...)
			}
		}
	}
	i := slices.IndexFunc(files, func(f core.File) bool { return f.ID == id && f.Here })
	if i < 0 {
		return f, fmt.Errorf("attachment: %w", core.ErrNotFound)
	}
	return files[i], nil
}

func (a *App) putStore(ctx context.Context, in struct {
	Store  core.Store
	Secret string
}) (any, error) {
	in.Secret = strings.TrimSpace(in.Secret)
	if in.Store.ID != "" {
		old, secret, err := a.core.Store(ctx, in.Store.ID)
		if err != nil {
			return nil, err
		}
		in.Secret = cmp.Or(in.Secret, secret)
		if old.Kind != in.Store.Kind || old.Endpoint != in.Store.Endpoint || old.Admin != in.Store.Admin || old.Bucket != in.Store.Bucket {
			all, err := a.core.Channels(ctx)
			if err != nil {
				return nil, err
			}
			if slices.ContainsFunc(all, func(c core.Channel) bool { return c.StoreID == old.ID }) {
				return nil, fmt.Errorf("channels still use the old place: %w", core.ErrConflict)
			}
		}
	}
	if err := a.stores.Check(ctx, in.Store, in.Secret); err != nil {
		return nil, err
	}
	return a.core.PutStore(ctx, in.Store, in.Secret)
}

func (a *App) setAvatar(ctx context.Context, in struct{ ID, Avatar string }) error {
	return a.changeAvatar(ctx, in.ID, in.Avatar, "")
}

const maxPhoto = 4 << 20

// setPhoto keeps the large picture in a space of the user and the small one in
// the data, where it is seen without a connection.
func (a *App) setPhoto(ctx context.Context, in struct{ ID, StoreID, Small, Large string }) error {
	if !strings.HasPrefix(in.Large, "data:image/") || len(in.Large) > maxPhoto {
		return fmt.Errorf("the picture: %w", core.ErrInvalid)
	}
	at, err := a.stores.PutPicture(ctx, in.StoreID, in.Large)
	if err != nil {
		return err
	}
	if err := a.changeAvatar(ctx, in.ID, in.Small, at); err != nil {
		return errors.Join(err, a.stores.DropPicture(ctx, at))
	}
	return nil
}

// agentPhoto is setPhoto for an agent, which knows no spaces. Without one the
// small picture is all there is, and that is what Kandoo shows nearly everywhere.
//
// shortcut: it takes the first space, let the agent name one when somebody with
// several asks for it.
func (a *App) agentPhoto(ctx context.Context, id, small, large string) error {
	stores, err := a.core.Stores(ctx)
	if err != nil {
		return err
	}
	if len(stores) == 0 {
		return a.changeAvatar(ctx, id, small, "")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute) // the agent waits for it
	defer cancel()
	return a.setPhoto(ctx, struct{ ID, StoreID, Small, Large string }{id, stores[0].ID, small, large})
}

// changeAvatar deletes the picture that was there before, behind the scenes:
// the space may be slow or off.
//
// shortcut: that one try is all, and the picture of something that is removed
// stays in the space of the user; keep a list when that ever takes up room.
func (a *App) changeAvatar(ctx context.Context, id, avatar, photo string) error {
	old, err := a.core.SetAvatar(ctx, id, avatar, photo)
	if err != nil || old == "" {
		return err
	}
	a.wg.Go(func() {
		ctx, done := a.within(context.WithoutCancel(ctx))
		defer done()
		if err := a.stores.DropPicture(ctx, old); err != nil {
			a.Log.WarnContext(ctx, "delete an old picture", "error", err)
		}
	})
	return nil
}

func (a *App) backup(ctx context.Context, in struct{ Password string }) (any, error) {
	path, err := a.Shell.SaveAs("kandoo-" + time.Now().Format(time.DateOnly) + ".kandoo-backup")
	if err != nil || path == "" {
		return "", err
	}
	return filepath.Base(path), writeWhole(path, func(f *os.File) error { return a.core.Backup(ctx, f, in.Password) })
}

// writeWhole leaves either the whole file or none.
func writeWhole(path string, write func(*os.File) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".kandoo-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(write(f), f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// report writes down the state of all connections, without a word of a message
// or the name of a person.
func (a *App) report(ctx context.Context, _ none) (any, error) {
	s, err := a.State(ctx)
	if err != nil {
		return nil, err
	}
	short := func(id string) string {
		if len(id) > 8 {
			return id[len(id)-8:]
		}
		return cmp.Or(id, "-")
	}
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("Kandoo %s, %s, test mode %v", s.Version, time.Now().Format(time.RFC3339), s.Test)
	line("agents: %s", cmp.Or(s.Problem, "ok"))
	line("tailscale: running %v, login needed %v, approval needed %v, token %v, error %q", s.Net.Running, s.Net.Login, s.Net.Approval, s.Net.Token, s.Net.Error)
	line("\ndevices")
	for _, d := range s.Devices {
		line("  %s online %v, version %s, last seen %s, problem %q", short(d.ID), d.Online, d.Version, d.LastSeen.Format(time.RFC3339), d.Problem)
	}
	line("\nroles")
	for _, r := range s.Roles {
		if r.Removed {
			continue
		}
		line("  %s agents %v, device %s, install error %q", short(r.ID), r.Agents, short(r.DeviceID), r.InstallError)
		if r.Repo != nil && r.Repo.On {
			line("    repository on %s, every %d s, trouble %q", r.Repo.Service, r.Repo.Every, r.Repo.Trouble)
		}
	}
	line("\nchannels")
	for _, c := range s.Channels {
		line("  %s open %v, peer %v, online %v, last seen %s, own space %v, peer space %q, problem %q, error %q", short(c.ID), c.Open, c.PeerID != "", c.Online,
			c.LastSeen.Format(time.RFC3339), c.StoreID != "", c.AccessKind, c.Problem, c.Error)
	}
	line("\nshares")
	for _, x := range s.Shares {
		line("  %s online %v, last seen %s, problem %q, requests %d", short(x.ID), x.Online, x.LastSeen.Format(time.RFC3339), x.Problem, len(x.Asks))
	}
	line("\nstorage spaces")
	for _, x := range s.Stores {
		line("  %s %s, error %q", short(x.ID), x.Kind, x.Error)
	}
	line("\nmessages with trouble")
	for _, m := range s.Messages {
		if m.Error != "" {
			line("  %s %s %s, %s, error %q", short(m.ID), m.Kind, m.Status, m.UpdatedAt.Format(time.RFC3339), m.Error)
		}
	}
	line("\nevents")
	for _, e := range s.Events[:min(100, len(s.Events))] {
		line("  %s %s role %s", e.At.Format(time.RFC3339), e.Code, short(e.RoleID))
	}
	path, err := a.Shell.SaveAs("kandoo-report-" + time.Now().Format(time.DateOnly) + ".txt")
	if err != nil || path == "" {
		return "", err
	}
	return filepath.Base(path), writeWhole(path, func(f *os.File) error { _, err := f.WriteString(b.String()); return err })
}
