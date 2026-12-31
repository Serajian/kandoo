package link

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"sync"
	"time"

	"github.com/Serajian/kandoo/core"
)

const (
	pingEvery = 15 * time.Second
	silence   = 45 * time.Second // after this long without a byte the other end is gone
	maxFrame  = 8 << 20
	quiet     = 500 * time.Millisecond // who has more to say says it sooner
)

// frame is one line of the talk between two Kandoos. The bytes of a file follow
// right after the frame that announces them.
type frame struct {
	Type  string          `json:"type"`
	ID    string          `json:"id,omitempty"`
	Body  json.RawMessage `json:"body,omitempty"`
	Size  int64           `json:"size,omitempty"`
	Error string          `json:"error,omitempty"`
	Final bool            `json:"final,omitempty"` // trying again will not help
}

// conn is an encrypted connection whose other end is a known person.
type conn struct {
	tls    *tls.Conn
	person string
	device core.Device
	dialer string // id of the device that dialed

	protocol int // what the other end speaks

	write sync.Mutex
	acks  chan frame
	have  chan map[string]string // what the other device already has, see own.go
	asked chan struct{}          // the other end wants a file

	mu    sync.Mutex
	calls map[string]chan frame // questions that wait for an answer, by id
	want  []string              // files that the other end asked for and has not got, see files.go
	stop  context.CancelCauseFunc

	heard time.Time // when the last news came, the mutex of the hub guards it
}

func (c *conn) send(f frame, file io.Reader) error {
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	c.write.Lock()
	defer c.write.Unlock()
	if _, err := c.tls.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...)); err != nil {
		return err
	}
	if file == nil {
		return nil
	}
	_, err = io.CopyN(c.tls, file, f.Size)
	return err
}

func (c *conn) read(limit uint32) (frame, error) {
	var f frame
	var head [4]byte
	if _, err := io.ReadFull(c.tls, head[:]); err != nil {
		return f, err
	}
	n := binary.BigEndian.Uint32(head[:])
	if n > limit {
		return f, fmt.Errorf("frame of %d bytes is too long", n)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(c.tls, b); err != nil {
		return f, err
	}
	return f, json.Unmarshal(b, &f)
}

// deliver sends one envelope and waits until the other end has stored it.
func (c *conn) deliver(ctx context.Context, o core.Outgoing) (ack frame, err error) {
	body, err := json.Marshal(o.Envelope)
	if err != nil {
		return ack, err
	}
	f := frame{Type: "envelope", ID: o.ID, Body: body}
	var file io.Reader
	if o.FilePath != "" {
		open, err := os.Open(o.FilePath)
		if errors.Is(err, os.ErrNotExist) {
			return frame{Error: "the file was deleted before it could be sent", Final: true}, nil
		}
		if err != nil {
			return ack, err
		}
		defer open.Close()
		info, err := open.Stat()
		if err != nil {
			return ack, err
		}
		file, f.Size = open, info.Size()
	}
	if err := c.send(f, file); err != nil {
		return ack, err
	}
	for {
		select {
		case ack := <-c.acks:
			if ack.ID == o.ID {
				return ack, nil
			}
		case <-ctx.Done():
			return ack, context.Cause(ctx)
		}
	}
}

// alive ends a connection that has gone silent: each read and write has to
// make progress within the time.
type alive struct{ net.Conn }

func (a alive) Read(b []byte) (int, error) {
	if err := a.SetReadDeadline(time.Now().Add(silence)); err != nil {
		return 0, err
	}
	return a.Conn.Read(b)
}

func (a alive) Write(b []byte) (int, error) {
	if err := a.SetWriteDeadline(time.Now().Add(silence)); err != nil {
		return 0, err
	}
	return a.Conn.Write(b)
}

// secure turns a raw connection into one between two people. The certificate
// only carries the signing key; TLS proves that the other end holds it. want
// is the person that has to answer, "" when anybody may.
func secure(ctx context.Context, raw net.Conn, id core.Identity, client bool, want string) (*tls.Conn, string, error) {
	cert, err := certificate(id.Sign)
	if err != nil {
		return nil, "", err
	}
	var person string
	conf := &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{cert},
		ClientAuth:             tls.RequireAnyClientCert,
		InsecureSkipVerify:     true, // no authority signs these keys, VerifyConnection compares them
		SessionTicketsDisabled: true,
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) != 1 {
				return errors.New("want one certificate")
			}
			key, ok := s.PeerCertificates[0].PublicKey.(ed25519.PublicKey)
			if !ok {
				return errors.New("want an Ed25519 key")
			}
			person = base64.RawURLEncoding.EncodeToString(key)
			if want != "" && person != want {
				return errors.New("somebody else answered")
			}
			return nil
		},
	}
	t := tls.Server(alive{raw}, conf)
	if client {
		t = tls.Client(alive{raw}, conf)
	}
	ctx, cancel := context.WithTimeout(ctx, silence)
	defer cancel()
	if err := t.HandshakeContext(ctx); err != nil {
		return nil, "", errors.Join(err, raw.Close())
	}
	return t, person, nil
}

func certificate(key ed25519.PrivateKey) (tls.Certificate, error) {
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().AddDate(1, 0, 0)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, err
}
