package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Serajian/kandoo/core"
)

// Server answers the hooks and tools of the agents on this computer.
type Server struct {
	core *core.Core

	// SetAvatar lets the app also clean up the photo that was there before.
	SetAvatar func(ctx context.Context, id, avatar string) error
	// SetPhoto lets the app also keep the large picture in a space of the user.
	SetPhoto func(ctx context.Context, id, small, large string) error
	// AskDelay is how long the terminal has a question for itself.
	AskDelay time.Duration
	// StartDelay is how long a session that Kandoo opened may take until its first
	// hook. After that the user may try again: Claude Code can stand at a question
	// of its own on the Mac.
	StartDelay time.Duration
	// ScreenDelay is how long a terminal stands still before the user hears of it.
	ScreenDelay time.Duration
	// Changed is called when Late or Screens may give something else.
	Changed func()

	mu      sync.Mutex
	waiting map[string]*waiter // by session
	born    time.Time
	logos   map[string]time.Time // when an agent was asked for the logo of a role or project
	asks    []*pending
	shown   map[string][]core.Picture // by session, what its user saw in this turn
	runs    map[string]*Run
	screens map[string]*still    // by terminal
	pressed map[string]time.Time // when the user last gave a key to a terminal
}

type waiter struct{ stop context.CancelFunc }

func NewServer(c *core.Core) *Server {
	set := func(ctx context.Context, id, avatar string) error {
		_, err := c.SetAvatar(ctx, id, avatar, "")
		return err
	}
	return &Server{core: c, waiting: map[string]*waiter{}, born: time.Now(), logos: map[string]time.Time{}, shown: map[string][]core.Picture{}, runs: map[string]*Run{}, screens: map[string]*still{}, pressed: map[string]time.Time{}, AskDelay: 5 * time.Second, StartDelay: time.Minute, ScreenDelay: 15 * time.Second, Changed: func() {}, SetAvatar: set,
		SetPhoto: func(ctx context.Context, id, small, _ string) error { return set(ctx, id, small) }}
}

// Serve listens until ctx ends.
func (s *Server) Serve(ctx context.Context) error {
	path := SocketPath(s.core.Dir())
	// A socket file stays behind when Kandoo is killed.
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return fmt.Errorf("listen for agents: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return errors.Join(err, ln.Close())
	}
	// No write timeout: a waiting hook gets its answer hours later.
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	if err := s.core.EndAsks(ctx); err != nil { // their hooks went with the last Kandoo
		return errors.Join(err, ln.Close())
	}
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ops := map[string]func(context.Context, core.Role, Request) (string, error){
		"/hook": s.hook, "/wait": s.wait, "/ask": s.ask, "/screen": s.screen, "/channels": s.channels, "/send": s.send, "/check": s.check,
		"/read": s.read, "/remind": s.remind, "/card": s.card, "/role": s.look,
		"/tasks": s.tasks, "/task": s.task, "/task_new": s.newTask, "/task_edit": s.editTask, "/task_move": s.moveTask,
		"/task_finish": s.finishTask, "/task_review": s.reviewTask,
	}
	op, ok := ops[r.URL.Path]
	if !ok {
		reply(w, "", fmt.Errorf("unknown operation %s, Kandoo and its command have different versions", r.URL.Path))
		return
	}
	var req Request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&req); err != nil {
		reply(w, "", fmt.Errorf("request: %w", err))
		return
	}
	role, err := s.core.RoleByFolder(r.Context(), req.Folder)
	if errors.Is(err, core.ErrNotFound) {
		err = fmt.Errorf("the folder %s has no Kandoo mailbox", req.Folder)
	}
	if err != nil {
		reply(w, "", err)
		return
	}
	text, err := op(r.Context(), role, req)
	reply(w, text, err)
}

func reply(w http.ResponseWriter, text string, err error) {
	out := Reply{Text: text}
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		out.Error = err.Error()
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
	json.NewEncoder(w).Encode(out) // a client that left needs no answer
}

// hook takes the life signs of a session. Its text becomes context for the
// agent.
func (s *Server) hook(ctx context.Context, role core.Role, r Request) (string, error) {
	if r.Session == "" {
		return "", fmt.Errorf("the hook names no session: %w", core.ErrInvalid)
	}
	start := func() error {
		return s.core.StartSession(ctx, core.Session{ID: r.Session, RoleID: role.ID, Agent: core.Agent(r.Agent), Home: r.Home, Name: firstLine(r.Title), PID: r.PID})
	}
	switch r.Event {
	case "PostToolUse", "PostToolUseFailure":
		s.asksOver(r.Session, r.Tool, r.Input)
	default:
		s.asksOver(r.Session, "", nil)
		s.takeShown(r.Session) // the turn they belong to is over
	}
	switch r.Event {
	case "SessionStart":
		if err := start(); err != nil {
			return "", err
		}
		if r.Source == "compact" { // the cards may be gone from its memory
			if err := s.core.ForgetCards(ctx, r.Session); err != nil {
				return "", err
			}
		}
		run, err := s.arrive(ctx, role, r)
		if err != nil {
			return "", err
		}
		board, err := s.readyTasks(ctx, role)
		if err != nil {
			return "", err
		}
		logo, err := s.logoWord(ctx, role)
		if err != nil {
			return "", err
		}
		compare, err := s.compareWord(ctx, role)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("This folder has a Kandoo mailbox as the role %q. Your Kandoo session id is %q: give it as session in every Kandoo tool. The kandoo skill says how to work with messages and tasks.%s%s%s%s", role.Name, r.Session, board, compare, logo, run), nil
	case "UserPromptSubmit":
		if err := start(); err != nil { // Kandoo may have been started after the session
			return "", err
		}
		s.stopWaiting(r.Session)
		if strings.Contains(r.Prompt, messageTag) {
			return "", nil // our own delivery, the claim noted the work already
		}
		if err := s.core.SessionBusy(ctx, r.Session, firstLine(r.Prompt)); err != nil {
			return "", err
		}
		board, err := s.boardWord(ctx, r.Session)
		if err != nil {
			return "", err
		}
		compare, err := s.compareWord(ctx, role) // for a session that stays open for days
		if err != nil {
			return "", err
		}
		logo, err := s.logoWord(ctx, role) // for a session that was open before Kandoo knew this
		return board + compare + logo, err
	case "PostToolUse":
		// Only what is about the work itself may interrupt: later it would be too late.
		if r.Tool == askTool { // answered, in the window or here
			s.takeShown(r.Session)
		}
		s.keepShown(r.Session, r.task().Pictures)
		text, err := s.claim(ctx, r.Session, core.Cancel, core.FromNote)
		return strings.TrimSpace(drawnWord(r.Tool) + "\n\n" + text), err
	case "Stop":
		if err := start(); err != nil {
			return "", err
		}
		return "", errors.Join(s.core.SessionIdle(ctx, r.Session), s.core.WipeClosedThreads(ctx))
	case "SessionEnd":
		s.stopWaiting(r.Session)
		if err := s.core.EndSession(ctx, r.Session); !errors.Is(err, core.ErrNotFound) {
			return "", err
		}
	}
	return "", nil
}

// logoWord asks an agent for the logo of its role and project when they have no
// picture. Only one session gets it, and a day later the next one: the first may
// have had no time for it.
func (s *Server) logoWord(ctx context.Context, role core.Role) (string, error) {
	mine, project, err := s.core.WantsLogo(ctx, role.ID)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ask := func(wanted bool, id string) bool {
		if !wanted || time.Since(s.logos[id]) < 24*time.Hour {
			return false
		}
		s.logos[id] = time.Now()
		return true
	}
	mine, project = ask(mine, role.ID), ask(project, role.ProjectID)
	whose := ""
	switch {
	case mine && project:
		whose = "this role and its project have no picture. Set both, the project with project true; they may share one"
	case mine:
		whose = "this role has no picture"
	case project:
		whose = "the project of this role has no picture. Set it with project true"
	default:
		return "", nil
	}
	return "\n\nKandoo: " + whose + ". Your user wants every role and project to have its logo. Do what they ask you first, then see to it in the same turn, with set_role and photo. " +
		"Search all subfolders for files with logo, icon or favicon in their name, set the one of this project and tell your user in one line. Kandoo takes PNG and JPEG and cuts a square out of the middle, so make a square PNG of an SVG or a wide logo first. " +
		"If there is none, design a simple one that fits right away, show your user the picture and set it only after their yes. A file has to lie in this folder while you set it. Delete one you made for this afterwards, unless they want to keep it. " +
		"If they want no picture, set the avatar auto and nobody is asked again.", nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}

// claim returns "" when nothing is there for the session.
func (s *Server) claim(ctx context.Context, session string, kinds ...core.Kind) (string, error) {
	m, err := s.core.Claim(ctx, session, kinds...)
	if errors.Is(err, core.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	n, err := readNames(ctx, s.core)
	return n.deliver(s.core, m), err
}

// settle is how long a hook may take to wait again: after a turn, and after
// Kandoo was closed.
const settle = 30 * time.Second

// Deaf reports an open session that nothing can reach before its user writes in
// it: it is idle, and none of its hooks waits here.
func (s *Server) Deaf(x core.Session) bool {
	if x.Agent != core.Claude || x.Busy || time.Since(x.LastActive) < settle || time.Since(s.born) < settle {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.waiting[x.ID] == nil
}

func (s *Server) stopWaiting(session string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w := s.waiting[session]; w != nil {
		w.stop()
	}
}

// wait blocks until a message for an idle session is there. It ends with ""
// when the session gets other work or a newer wait takes over, and with an error
// when Kandoo closes: the hook then tries again until it is back.
func (s *Server) wait(call context.Context, _ core.Role, r Request) (string, error) {
	ctx, stop := context.WithCancel(call)
	defer stop()
	me := &waiter{stop}
	s.mu.Lock()
	if old := s.waiting[r.Session]; old != nil {
		old.stop()
	}
	s.waiting[r.Session] = me
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.waiting[r.Session] == me {
			delete(s.waiting, r.Session)
		}
	}()

	changed, done := s.core.Watch()
	defer done()
	tick := time.NewTicker(20 * time.Second) // a hold can run out without any change
	defer tick.Stop()
	for {
		m, err := s.core.Claim(ctx, r.Session)
		switch {
		case err == nil && ctx.Err() != nil: // claimed for a hook that has just left
			return "", errors.Join(s.core.Unclaim(context.WithoutCancel(ctx), m.ID), call.Err())
		case ctx.Err() != nil:
			return "", call.Err()
		case err == nil:
			n, err := readNames(ctx, s.core)
			return n.deliver(s.core, m), err
		case !errors.Is(err, core.ErrNotFound):
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", call.Err()
		case <-changed:
		case <-tick.C:
		}
	}
}

// session picks the one the agent named, or the last active one of the role.
func (s *Server) session(ctx context.Context, role core.Role, named string) (string, error) {
	open, err := s.core.RoleSessions(ctx, role.ID)
	if err != nil || len(open) == 0 {
		return "", err
	}
	if slices.ContainsFunc(open, func(x core.Session) bool { return x.ID == named }) {
		return named, nil
	}
	return open[0].ID, nil
}

func (s *Server) channels(ctx context.Context, role core.Role, r Request) (string, error) {
	session, err := s.session(ctx, role, r.Session)
	if err != nil {
		return "", err
	}
	n, err := readNames(ctx, s.core)
	if err != nil {
		return "", err
	}
	all, err := s.core.Channels(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, ch := range all {
		other, on := farEnd(ch, role.ID)
		if !ch.Open || !on || ch.Line() { // a person writes first
			continue
		}
		card, _, err := s.core.ReadCard(ctx, ch.ID, role.ID, session)
		if err != nil {
			return "", err
		}
		if card == "" {
			card = "(no role card yet)"
		}
		fmt.Fprintf(&b, "channel %s\n  with: %s\n  role card: %s\n  file cap: %d MB\n", ch.ID, n.role(ch, other), strings.ReplaceAll(card, "\n", "\n    "), ch.FileCapMB)
	}
	if b.Len() == 0 {
		return "This role has no channel yet. Only your user can open one, in the Kandoo app.", nil
	}
	return b.String(), nil
}

func farEnd(ch core.Channel, roleID string) (other string, on bool) {
	for _, s := range ch.Sides {
		if s.RoleID == roleID {
			on = true
		} else {
			other = s.RoleID
		}
	}
	if ch.PeerID != "" {
		other = ch.Remote.RoleID
	}
	return other, on
}

var statusText = map[core.Status]string{
	core.Held:      "waits until your user lets it go out",
	core.Sent:      "on its way, the other side has not received it yet",
	core.Waiting:   "arrived, waits until the user of the other side approves it",
	core.Approved:  "approved, waits for an open session on the other side",
	core.Rejected:  "rejected",
	core.Delivered: "handed to the agent of the other side",
	core.Done:      "done",
}

func (s *Server) send(ctx context.Context, role core.Role, r Request) (string, error) {
	session, err := s.session(ctx, role, r.Session)
	if err != nil {
		return "", err
	}
	if r.Channel == "" && r.Message != "" { // a reply goes where the message came from
		m, err := s.core.Message(ctx, r.Message)
		if err != nil {
			return "", err
		}
		r.Channel = m.ChannelID
	}
	card, unread, err := s.core.ReadCard(ctx, r.Channel, role.ID, session)
	if err != nil {
		return "", err
	}
	if unread {
		return "", fmt.Errorf("not sent yet: read the role card of the other side first. It says what they do and what can be asked of them:\n\n%s\n\n"+
			"If your message still fits, send it again. If not, change it or choose another channel", card)
	}
	m, err := s.core.Send(ctx, core.NewMessage{ChannelID: r.Channel, FromRole: role.ID, Kind: core.Kind(r.Kind), Urgent: r.Urgent,
		Title: r.Title, Body: r.Body, ReplyTo: r.Message, Session: session, Files: r.Files, Checks: r.Checks})
	if err != nil {
		return "", err
	}
	text := fmt.Sprintf("Message %s: %s.", m.ID, statusText[m.Status])
	if m.Kind == core.Task && m.Status == core.Approved {
		text = fmt.Sprintf("Message %s: it is a task on the board of the other role now, and starts when your user says so. The result comes to you for a check.", m.ID)
	}
	return text, nil
}

// check hands over what is ready and tells how things stand. It never shows
// the text of a message the user has not approved.
func (s *Server) check(ctx context.Context, role core.Role, r Request) (string, error) {
	session, err := s.session(ctx, role, r.Session)
	if err != nil {
		return "", err
	}
	n, err := readNames(ctx, s.core)
	if err != nil {
		return "", err
	}
	var parts []string
	for {
		var m core.Message
		if session == "" {
			m, err = s.core.ClaimAlone(ctx, role.ID)
		} else {
			m, err = s.core.Claim(ctx, session)
		}
		if errors.Is(err, core.ErrNotFound) {
			break
		}
		if err != nil {
			return "", err
		}
		parts = append(parts, n.deliver(s.core, m))
	}
	if len(parts) == 0 {
		parts = append(parts, "No new message.")
	}
	all, err := s.core.Messages(ctx)
	if err != nil {
		return "", err
	}
	open, onBoard, err := s.openTasks(ctx, role)
	if err != nil {
		return "", err
	}
	waiting := 0
	for _, m := range all {
		switch {
		case onBoard[m.ID] && m.Status != core.Waiting && m.Status != core.Held:
		case m.ToRole == role.ID && m.Status == core.Waiting:
			waiting++
		case m.ToRole == role.ID && m.Status == core.Delivered && (m.Kind == core.Question || m.Kind == core.Task):
			open = append(open, fmt.Sprintf("- received %s %s, %q: still wants your reply", m.Kind, m.ID, m.Title))
		case m.FromRole == role.ID && m.Status != core.Done && len(open) < 30:
			line := fmt.Sprintf("- sent %s %s, %q: %s", m.Kind, m.ID, m.Title, statusText[m.Status])
			if m.Reason != "" {
				line += ", reason: " + m.Reason
			}
			open = append(open, line)
		}
	}
	if waiting > 0 {
		parts = append(parts, fmt.Sprintf("%d messages wait until your user approves them in Kandoo.", waiting))
	}
	if len(open) > 0 {
		parts = append(parts, "Still open:\n"+strings.Join(open, "\n"))
	}
	return strings.Join(parts, "\n\n"), nil
}

func (s *Server) read(ctx context.Context, role core.Role, r Request) (string, error) {
	m, err := s.core.Message(ctx, r.Message)
	if err != nil {
		return "", err
	}
	thread, err := s.core.Thread(ctx, m.ThreadID)
	if err != nil {
		return "", err
	}
	n, err := readNames(ctx, s.core)
	if err != nil {
		return "", err
	}
	var parts []string
	for _, m := range thread {
		switch {
		case m.FromRole == role.ID:
		case m.ToRole == role.ID && (m.Status == core.Delivered || m.Status == core.Done):
		default:
			continue // of another role, or not approved
		}
		text := n.render(s.core, m) + "\nStatus: " + statusText[m.Status]
		if m.Reason != "" {
			text += ", reason: " + m.Reason
		}
		parts = append(parts, text)
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("message %s: %w", r.Message, core.ErrNotFound)
	}
	return strings.Join(parts, "\n\n"), nil
}

func (s *Server) remind(ctx context.Context, role core.Role, r Request) (string, error) {
	if err := s.core.Remind(ctx, r.Message, role.ID, false); err != nil {
		return "", err
	}
	return "The other side is reminded.", nil
}

// look renames the role, or changes its avatar or that of its project. "auto"
// is the one Kandoo gives by itself.
func (s *Server) look(ctx context.Context, role core.Role, r Request) (string, error) {
	switch {
	case r.Name == "" && r.Avatar == "" && r.Photo == "":
		return "", fmt.Errorf("give a name, an avatar or a photo: %w", core.ErrInvalid)
	case r.Avatar != "" && r.Photo != "":
		return "", fmt.Errorf("give an avatar or a photo, not both: %w", core.ErrInvalid)
	case r.Project && r.Name != "":
		return "", fmt.Errorf("only the avatar or photo of the project can be set here, not its name: %w", core.ErrInvalid)
	}
	if r.Avatar != "" && r.Avatar != "auto" && !slices.Contains(core.Marks, r.Avatar) {
		return "", fmt.Errorf("no avatar %q, choose auto, %s: %w", r.Avatar, strings.Join(core.Marks, ", "), core.ErrInvalid)
	}
	id, whose := role.ID, "This role"
	if r.Project {
		id, whose = role.ProjectID, "The project"
	}
	var done []string
	if r.Photo != "" { // before the name: this is what can go wrong
		small, large, err := s.core.AgentPicture(ctx, role.ID, r.Photo)
		if err != nil {
			return "", fmt.Errorf("photo %s: %w", filepath.Base(r.Photo), err)
		}
		if err := s.SetPhoto(ctx, id, small, large); err != nil {
			return "", fmt.Errorf("the photo is not set: %w", err)
		}
		done = append(done, whose+" has the photo now.")
	}
	if r.Name != "" {
		role.Name = r.Name
		if err := s.core.SetRole(ctx, role); err != nil {
			return "", err
		}
		done = append(done, fmt.Sprintf("This role is now called %q.", strings.TrimSpace(r.Name)))
	}
	if r.Avatar != "" {
		avatar := ""
		if r.Avatar != "auto" {
			avatar = "mark:" + r.Avatar
		}
		if err := s.SetAvatar(ctx, id, avatar); err != nil {
			return "", err
		}
		done = append(done, fmt.Sprintf("%s has the avatar %s now.", whose, r.Avatar))
	}
	return strings.Join(done, " "), nil
}

func (s *Server) card(ctx context.Context, role core.Role, r Request) (string, error) {
	if r.Card == "" {
		if role.Card == "" {
			return "This role has no card yet.", nil
		}
		return role.Card, nil
	}
	published, err := s.core.ProposeCard(ctx, role.ID, r.Card)
	if err != nil {
		return "", err
	}
	if published {
		return "The card is published.", nil
	}
	return "The card waits until your user approves it in Kandoo.", nil
}
