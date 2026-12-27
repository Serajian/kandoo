package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/secrets"
	"github.com/minio/minio-go/v7"
)

type person struct {
	core *core.Core
	role core.Role
	m    *Manager
}

// twoPeople share the channel c1 and are never online at once.
func twoPeople(t *testing.T) (ali, sara person) {
	t.Helper()
	make1 := func(name string) person {
		c, err := core.Open(t.Context(), t.TempDir(), &secrets.Memory{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if err := c.SetProfile(t.Context(), name, "", ""); err != nil {
			t.Fatal(err)
		}
		p, err := c.AddProject(t.Context(), "Store", "")
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.AddRole(t.Context(), core.NewRole{ProjectID: p.ID, Name: name, Folder: t.TempDir(), Agents: []core.Agent{core.Claude}})
		if err != nil {
			t.Fatal(err)
		}
		return person{c, r, NewManager(c, func(string) bool { return false }, slog.New(slog.DiscardHandler))}
	}
	ali, sara = make1("Ali"), make1("Sara")
	for _, x := range [][2]person{{ali, sara}, {sara, ali}} {
		me, other := x[0], x[1]
		p, err := other.core.Profile(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		remote, err := other.core.Introduce(t.Context(), other.role.ID)
		if err != nil {
			t.Fatal(err)
		}
		side, mb, err := me.core.Defaults(t.Context(), me.role.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := me.core.OpenExternal(t.Context(), core.NewExternal{ID: "c1", Peer: core.Peer{ID: p.ID, BoxKey: p.BoxKey, Name: p.Name},
			Device: core.Device{ID: other.core.DeviceID()}, Remote: remote, Side: side, FileCapMB: mb}); err != nil {
			t.Fatal(err)
		}
		me.m.seen[other.core.DeviceID()] = time.Now().Add(-time.Hour)
	}
	return ali, sara
}

// carry plays the direct connection.
func carry(t *testing.T, from, to person) {
	t.Helper()
	out, err := from.core.Outbox(t.Context(), to.core.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range out {
		if err := errors.Join(to.core.Receive(t.Context(), from.core.Identity().ID(), o.Envelope, nil, ""), from.core.Arrived(t.Context(), o.ID)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSeal_OpensOnlyForTheReceiverAndOnlyFromTheSender(t *testing.T) {
	t.Parallel()
	ali, sara := twoPeople(t)
	aliID, saraID := ali.core.Identity(), sara.core.Identity()
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, []byte("bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := core.Outgoing{Envelope: core.Envelope{ID: "1", ChannelID: "c1", Kind: "file", Body: json.RawMessage(`{}`)}, FilePath: file}
	var box bytes.Buffer
	if err := seal(&box, saraID, core.Peer{ID: aliID.ID(), BoxKey: aliID.BoxKey()}, o); err != nil {
		t.Fatal(err)
	}
	e, r, err := unseal(bytes.NewReader(box.Bytes()), aliID, saraID.ID())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(r); err != nil || string(got) != "bytes" || e.ID != "1" {
		t.Errorf("want envelope 1 with its file, got %+v %q, %v", e, got, err)
	}
	eve, err := core.NewIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := unseal(bytes.NewReader(box.Bytes()), eve, saraID.ID()); !errors.Is(err, errSeal) {
		t.Errorf("another reader: want errSeal, got %v", err)
	}
	if _, _, err := unseal(bytes.NewReader(box.Bytes()), aliID, eve.ID()); !errors.Is(err, errSeal) {
		t.Errorf("another sender: want errSeal, got %v", err)
	}
	// Eve gets a letter from Sara and passes it on to Ali.
	var other bytes.Buffer
	if err := seal(&other, saraID, core.Peer{ID: eve.ID(), BoxKey: aliID.BoxKey()}, o); err != nil {
		t.Fatal(err)
	}
	if _, _, err := unseal(&other, aliID, saraID.ID()); !errors.Is(err, errSeal) {
		t.Errorf("letter for somebody else: want errSeal, got %v", err)
	}
}

// service records the calls to a fake API and answers from a table.
func service(t *testing.T, answers map[string]string) (address string, calls func() string) {
	t.Helper()
	var log []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		op := r.Method + " " + r.URL.Path
		body, _ := io.ReadAll(r.Body)
		if form, err := url.ParseQuery(string(body)); err == nil && form.Get("Action") != "" {
			op = form.Get("Action")
		}
		log = append(log, strings.TrimSpace(op+" "+r.URL.RawQuery+" "+string(body)))
		out, ok := answers[op]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		io.WriteString(w, strings.ReplaceAll(out, "SELF", "http://"+r.Host))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() string { return strings.Join(log, "\n") }
}

func TestGrant_AsksEachServiceForAKeyThatOnlyWrites(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		answers map[string]string
		make    func(base, string) provider
		store   core.Store
		want    []string // parts of the calls
	}{
		"s3": {
			answers: map[string]string{"CreateUser": "", "PutUserPolicy": "", "DeleteAccessKey": "", "DeleteUserPolicy": "", "DeleteUser": "",
				"CreateAccessKey": `<R><CreateAccessKeyResult><AccessKey><AccessKeyId>PEER</AccessKeyId><SecretAccessKey>sec</SecretAccessKey></AccessKey></CreateAccessKeyResult></R>`},
			make:  func(b base, at string) provider { return awsS3{b, at + "/"} },
			store: core.Store{Kind: "s3", Endpoint: "https://s3.eu-central-1.amazonaws.com", Bucket: "mail", KeyID: "ME"},
			want:  []string{"CreateUser", url.QueryEscape(`"Action":["s3:PutObject"],"Resource":["arn:aws:s3:::mail/kandoo-`), "DeleteAccessKey", "DeleteUser"},
		},
		"b2": {
			answers: map[string]string{
				"GET /b2api/v4/b2_authorize_account": `{"accountId":"acc","authorizationToken":"tok","apiInfo":{"storageApi":{"apiUrl":"SELF","s3ApiUrl":"https://s3.us-west-001.backblazeb2.com"}}}`,
				"POST /b2api/v4/b2_list_buckets":     `{"buckets":[{"bucketId":"b-id"}]}`,
				"POST /b2api/v4/b2_create_key":       `{"applicationKeyId":"PEER","applicationKey":"sec"}`,
				"POST /b2api/v4/b2_delete_key":       `{}`},
			make:  func(b base, at string) provider { return b2{b, at} },
			store: core.Store{Kind: "b2", Bucket: "mail", KeyID: "ME"},
			want:  []string{`"bucketIds":["b-id"],"capabilities":["writeFiles"]`, `"namePrefix":"kandoo-`, `{"applicationKeyId":"PEER"}`},
		},
		"garage": {
			answers: map[string]string{
				"GET /v2/ListKeys":        `[{"id":"OWN","name":"kandoo-owner"}]`,
				"GET /v2/GetKeyInfo":      `{"accessKeyId":"OWN","secretAccessKey":"own"}`,
				"POST /v2/CreateBucket":   `{"id":"b-id"}`,
				"POST /v2/CreateKey":      `{"accessKeyId":"PEER","secretAccessKey":"sec"}`,
				"POST /v2/AllowBucketKey": `{}`, "GET /v2/GetBucketInfo": `{"id":"b-id"}`, "POST /v2/DeleteKey": ``, "POST /v2/DeleteBucket": ``},
			make:  func(b base, at string) provider { b.Admin = at; return garage{b} },
			store: core.Store{Kind: "garage", Endpoint: "https://garage.example"},
			want: []string{`{"accessKeyId":"PEER","bucketId":"b-id","permissions":{"owner":false,"read":false,"write":true}}`,
				`{"accessKeyId":"OWN","bucketId":"b-id","permissions":{"owner":false,"read":true,"write":true}}`, "DeleteKey id=PEER", "DeleteBucket id=b-id"},
		},
		"r2": {
			answers: map[string]string{
				"GET /accounts/acc/tokens/permission_groups": `{"result":[{"id":"g1","name":"Workers R2 Storage Bucket Item Read"},{"id":"g2","name":"Workers R2 Storage Bucket Item Write"}]}`,
				"POST /accounts/acc/r2/buckets":              `{"result":{}}`,
				"POST /accounts/acc/tokens":                  `{"result":{"id":"PEER","value":"v"}}`,
				"DELETE /accounts/acc/tokens/PEER":           `{"result":{}}`},
			make:  func(b base, at string) provider { return r2{b, at} },
			store: core.Store{Kind: "r2", Endpoint: "https://acc.r2.cloudflarestorage.com"},
			want:  []string{`"permission_groups":[{"id":"g2"}],"resources":{"com.cloudflare.edge.r2.bucket.acc_default_kandoo-`, "DELETE /accounts/acc/tokens/PEER"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			at, calls := service(t, tc.answers)
			p := tc.make(base{tc.store, "secret"}, at)
			place, a, err := p.grant(t.Context())
			if err != nil {
				t.Fatalf("%v\n%s", err, calls())
			}
			if a.KeyID != "PEER" || a.Secret == "" || a.Bucket == "" || a.Kind != name || place.KeyID != "PEER" {
				t.Errorf("want the key of the peer, got %+v %+v", place, a)
			}
			if err := p.revoke(t.Context(), place); err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(calls(), want) {
					t.Errorf("want a call with %s, got\n%s", want, calls())
				}
			}
		})
	}
}

func TestSignIAM_CoversHostDateAndBody(t *testing.T) {
	t.Parallel()
	sign := func(body string, at time.Time) string {
		r := httptest.NewRequest(http.MethodPost, "https://iam.amazonaws.com/", nil)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		signIAM(r, body, "AKID", "secret", at)
		return r.Header.Get("Authorization")
	}
	day := time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)
	a := sign("Action=ListUsers", day)
	if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKID/20150830/us-east-1/iam/aws4_request, SignedHeaders=content-type;host;x-amz-date, Signature=") {
		t.Errorf("unexpected form: %s", a)
	}
	if a == sign("Action=DeleteUser", day) || a == sign("Action=ListUsers", day.Add(time.Hour)) {
		t.Error("want another signature for another body or time")
	}
}

// TestMinIO goes the whole way over a real server. KANDOO_TEST_MINIO is
// address,user,password of one that may be written to.
func TestMinIO_CarriesMessagesWhileTheReceiverIsOff(t *testing.T) {
	conf := strings.Split(os.Getenv("KANDOO_TEST_MINIO"), ",")
	if len(conf) != 3 {
		t.Skip("KANDOO_TEST_MINIO is not set")
	}
	owner, err := client(conf[0], "", conf[1], conf[2])
	if err != nil {
		t.Fatal(err)
	}
	bucket := newName()
	if err := owner.MakeBucket(t.Context(), bucket, minio.MakeBucketOptions{}); err != nil {
		t.Fatal(err)
	}
	objects := func() (n int) {
		for range owner.ListObjects(t.Context(), bucket, minio.ListObjectsOptions{Recursive: true}) {
			n++
		}
		return n
	}
	ali, sara := twoPeople(t)
	s := core.Store{Kind: "minio", Name: "home", Endpoint: conf[0], Bucket: bucket, KeyID: conf[1]}
	if err := ali.m.Check(t.Context(), s, conf[2]); err != nil {
		t.Fatalf("check: %v", err)
	}
	if s, err = ali.core.PutStore(t.Context(), s, conf[2]); err != nil {
		t.Fatal(err)
	}
	if err := ali.m.Use(t.Context(), s.ID, "c1"); err != nil {
		t.Fatal(err)
	}
	carry(t, ali, sara)
	a, err := sara.core.Access(t.Context(), "c1")
	if err != nil {
		t.Fatal(err)
	}

	want := bytes.Repeat([]byte("big "), 5_000_000) // large enough for an upload in parts
	if err := os.WriteFile(filepath.Join(sara.role.Folder, "a.bin"), want, 0o600); err != nil {
		t.Fatal(err)
	}
	send := func(title string, files ...string) core.Message {
		t.Helper()
		msg, err := sara.core.Send(t.Context(), core.NewMessage{ChannelID: "c1", FromRole: sara.role.ID, Kind: core.Notice, Title: title, Files: files})
		if err != nil {
			t.Fatal(err)
		}
		if err := sara.m.Push(t.Context()); err != nil {
			t.Fatal(err)
		}
		return msg
	}
	msg := send("while you were away", "a.bin")
	if n := objects(); n != 2 {
		t.Fatalf("want the message and its file in the space, got %d objects", n)
	}

	peer, err := client(a.Endpoint, a.Region, a.KeyID, a.Secret)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := peer.GetObject(t.Context(), a.Bucket, key(a.Prefix, msg.ID), minio.GetObjectOptions{})
	if err == nil {
		_, err = io.ReadAll(obj)
	}
	if err == nil {
		t.Error("read with the key of the peer: want an error, got nil")
	}
	if _, err := peer.PutObject(t.Context(), a.Bucket, "elsewhere/x", strings.NewReader("x"), 1, minio.PutObjectOptions{}); err == nil {
		t.Error("write outside the own place: want an error, got nil")
	}

	if err := ali.m.Pull(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	got, err := ali.core.Message(t.Context(), msg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(ali.core.FilePath(got.Files[0].ID)); err != nil || !bytes.Equal(b, want) {
		t.Errorf("want the file as it was sent, got %d bytes, %v", len(b), err)
	}
	if n := objects(); n != 0 {
		t.Errorf("want the space empty after the pull, got %d objects", n)
	}

	// A new key for the same server is used without a question; what was sent
	// with the old one is not lost.
	late := send("just before the change")
	if err := ali.m.Rotate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := ali.core.Message(t.Context(), late.ID); err != nil {
		t.Errorf("sent before the change: %v", err)
	}
	carry(t, ali, sara)
	if b, err := sara.core.Access(t.Context(), "c1"); err != nil || b.KeyID == a.KeyID {
		t.Errorf("want a new key, got %v, %v", b.KeyID == a.KeyID, err)
	}
	if _, err := peer.PutObject(t.Context(), a.Bucket, key(a.Prefix, "x"), strings.NewReader("x"), 1, minio.PutObjectOptions{}); err == nil {
		t.Error("write with the old key: want an error, got nil")
	}

	last := send("before the space goes")
	if err := ali.m.Remove(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ali.core.Message(t.Context(), last.ID); err != nil {
		t.Errorf("sent before the removal: %v", err)
	}
	carry(t, ali, sara)
	if _, err := sara.core.Access(t.Context(), "c1"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want no access left, got %v", err)
	}
}

func TestAccess_OnAnotherServerWaitsForTheUser(t *testing.T) {
	t.Parallel()
	ali, sara := twoPeople(t)
	give := func(endpoint, id string) {
		t.Helper()
		if err := ali.core.GiveAccess(t.Context(), "c1", "s", core.Place{Bucket: "b"}, core.Access{Kind: "minio", Endpoint: endpoint, Bucket: "b", KeyID: id, Secret: "x"}); err != nil {
			t.Fatal(err)
		}
		carry(t, ali, sara)
	}
	give("https://one", "k1")
	give("https://two", "k2")
	if _, err := sara.core.Access(t.Context(), "c1"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("while the change waits: want no space, got %v", err)
	}
	if err := sara.core.AnswerAccess(t.Context(), "c1", true); err != nil {
		t.Fatal(err)
	}
	if a, err := sara.core.Access(t.Context(), "c1"); err != nil || a.KeyID != "k2" {
		t.Errorf("after the yes: want k2, got %q, %v", a.KeyID, err)
	}
}
