package app

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/Serajian/kandoo/core"
)

// names turns ids into what a person calls the thing. It writes the sentences
// that are not in the interface alone: the system log and the notifications.
type names struct {
	fa       bool
	roles    map[string]core.Role
	channels map[string]core.Channel
	peers    map[string]core.Peer
}

func namesOf(lang string, roles []core.Role, channels []core.Channel, peers []core.Peer) names {
	n := names{fa: lang == "fa", roles: map[string]core.Role{}, channels: map[string]core.Channel{}, peers: map[string]core.Peer{}}
	for _, r := range roles {
		n.roles[r.ID] = r
	}
	for _, c := range channels {
		n.channels[c.ID] = c
	}
	for _, p := range peers {
		n.peers[p.ID] = p
	}
	return n
}

func (n names) say(fa, en string, args ...any) string {
	if n.fa {
		return fmt.Sprintf(fa, args...)
	}
	return fmt.Sprintf(en, args...)
}

func (n names) role(id string) string {
	if r := n.roles[id]; !r.Person {
		return r.Name
	}
	return n.say("خودت", "You")
}

// channel names the other end of a channel.
func (n names) channel(id string) string {
	c := n.channels[id]
	if c.Remote.Person {
		return cmp.Or(n.peers[c.PeerID].Name, "?")
	}
	if c.PeerID != "" {
		return cmp.Or(n.peers[c.PeerID].Name, "?") + " · " + c.Remote.Role
	}
	var ends []string
	for _, s := range c.Sides {
		ends = append(ends, n.role(s.RoleID))
	}
	return strings.Join(ends, " · ")
}

// sender names who wrote a message.
func (n names) sender(m core.Message) string {
	if _, ok := n.roles[m.FromRole]; ok {
		return n.role(m.FromRole)
	}
	return n.channel(m.ChannelID)
}

// personal is what the user hears of a message on a line of theirs, and which
// end they are: no agent is there to tell them.
func (n names) personal(m core.Message, known bool, before core.Status) (title, me string) {
	own := func(id string) bool { return n.roles[id].Person && n.roles[id].DeviceID == "" }
	switch {
	case own(m.FromRole) && known && before != m.Status && m.Status == core.Rejected:
		return n.say("%s پیام تو را رد کرد", "%s rejected your message", n.channel(m.ChannelID)), m.FromRole
	case !own(m.ToRole) || known:
		return "", ""
	case m.Kind == core.Answer:
		title = n.say("%s جواب داد", "%s answered", n.sender(m))
	case m.Kind == core.Result:
		title = n.say("%s کارت را تمام کرد", "%s finished your task", n.sender(m))
	case m.Kind == core.Question:
		title = n.say("%s از تو سؤال دارد", "%s has a question for you", n.sender(m))
	default:
		title = n.say("پیام تازه از %s", "A new message from %s", n.sender(m))
	}
	return title, m.ToRole
}

var agentNames = map[string]string{"claude": "Claude Code", "codex": "Codex"}

func (n names) sentence(e core.Event) string {
	arg := func(i int) string {
		if i < len(e.Args) {
			return e.Args[i]
		}
		return ""
	}
	role, ch := n.role(e.RoleID), n.channel(arg(0))
	switch e.Code {
	case "session.started":
		return n.say("%[2]s در پوشهٔ «%[1]s» باز شد", "%[2]s opened in %[1]s", role, agentNames[arg(0)])
	case "session.ended":
		return n.say("%[2]s در پوشهٔ «%[1]s» بسته شد", "%[2]s closed in %[1]s", role, agentNames[arg(0)])
	case "session.done":
		if topic := arg(0); topic != "" {
			return n.say("«%s» کارش را تمام کرد: %s", "%s finished: %s", role, topic)
		}
		return n.say("«%s» کارش را تمام کرد", "%s finished", role)
	case "card.updated":
		return n.say("کارت نقش «%s» عوض شد", "The card of %s changed", role)
	case "card.updated.peer":
		return n.say("کارت نقش %s عوض شد", "The card of %s changed", ch)
	case "channel.opened":
		return n.say("کانال «%s» با %s ساخته شد", "The channel of %s with %s is open", role, ch)
	case "channel.closed":
		return n.say("کانال «%s» با %s بسته شد", "The channel of %s with %s is closed", role, ch)
	case "channel.closed.peer":
		return n.say("%[2]s کانالش با «%[1]s» را بست", "%[2]s closed the channel with %[1]s", role, ch)
	case "channel.asked":
		return n.say("%[2]s می‌خواهد نقش «%[3]s» با «%[1]s» کانال داشته باشد", "%[2]s asks for a channel between %[3]s and %[1]s", role, arg(0), arg(1))
	case "channel.declined":
		return n.say("%[2]s درخواست کانال «%[1]s» با «%[3]s» را نپذیرفت", "%[2]s declined the channel of %[1]s with %[3]s", role, arg(0), arg(1))
	case "share.opened":
		return n.say("«%s» با %s به اشتراک گذاشته شد", "%s is now shared with %s", arg(0), arg(1))
	case "share.invited":
		return n.say("%[2]s می‌خواهد «%[1]s» را با تو مشترک کند", "%[2]s wants to share %[1]s with you", arg(0), arg(1))
	case "share.declined":
		return n.say("%[2]s اشتراک «%[1]s» را نپذیرفت", "%[2]s declined to share %[1]s", arg(0), arg(1))
	case "share.ended":
		return n.say("اشتراک «%s» با %s تمام شد", "%s is no longer shared with %s", arg(0), arg(1))
	case "access.asked":
		return n.say("%s فضای ذخیره‌سازی‌اش را عوض کرده و منتظر تأیید توست", "%s moved to another storage space and waits for your yes", ch)
	case "access.used":
		return n.say("پیام‌ها برای %s وقتی خاموش است از فضای او رد می‌شوند", "Messages to %s use their storage space while they are off", ch)
	case "access.gone":
		return n.say("%s دیگر فضای ذخیره‌سازی ندارد و پیام‌ها مستقیم می‌روند", "%s has no storage space any more, messages go directly", ch)
	case "store.given":
		return n.say("کلید فضای ذخیره‌سازی برای %s ساخته شد", "A storage key was made for %s", ch)
	case "store.taken":
		return n.say("کلید فضای ذخیره‌سازی %s باطل شد", "The storage key of %s was revoked", ch)
	case "envelope.unknown":
		return n.say("چیزی رسید که این نسخهٔ کندو نمی‌شناسد. کندو را به‌روز کن", "Something arrived that this version does not know. Update Kandoo")
	case "workspace.created":
		return n.say("فضای کاری «%s» ساخته شد", "The workspace %s was created", arg(0))
	case "device.added":
		return n.say("دستگاه %s اضافه شد", "The device %s was added", arg(0))
	case "device.removed":
		return n.say("دستگاه %s حذف شد", "The device %s was removed", arg(0))
	case "repo.push":
		return strings.TrimSuffix(n.say("پوش تازه در %s روی %s از %s: %s", "New push to %s on %s by %s: %s", arg(0), arg(1), arg(2), arg(3)), ": ")
	case "repo.failed":
		return strings.TrimSuffix(n.say("پایپلاین %s روی %s شکست خورد: %s", "The pipeline of %s on %s failed: %s", arg(0), arg(1), arg(3)), ": ")
	}
	return e.Code
}
