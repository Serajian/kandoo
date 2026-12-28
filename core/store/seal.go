package store

import (
	"crypto/ed25519"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"filippo.io/age"
	"github.com/Serajian/kandoo/core"
)

// sealed is what lies in a space, encrypted for one person and signed by the
// sender. The bytes of a file follow it; the envelope carries their hash.
type sealed struct {
	To       string        `json:"to"` // so that nobody can pass it on as if it was meant for another
	Envelope core.Envelope `json:"envelope"`
}

const maxHead = 8 << 20

// seal writes an envelope, and its file, encrypted for a peer.
func seal(w io.Writer, from core.Identity, to core.Peer, o core.Outgoing) error {
	box, err := age.ParseX25519Recipient(to.BoxKey)
	if err != nil {
		return fmt.Errorf("key of %s: %w", to.Name, err)
	}
	head, err := json.Marshal(sealed{To: to.ID, Envelope: o.Envelope})
	if err != nil {
		return err
	}
	enc, err := age.Encrypt(w, box)
	if err != nil {
		return err
	}
	if _, err := enc.Write(binary.BigEndian.AppendUint32(ed25519.Sign(from.Sign, head), uint32(len(head)))); err != nil {
		return err
	}
	if _, err := enc.Write(head); err != nil {
		return err
	}
	if o.FilePath != "" {
		f, err := os.Open(o.FilePath)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err := io.Copy(enc, f); err != nil {
			return err
		}
	}
	return enc.Close()
}

var errSeal = errors.New("not sealed by this person for this user")

// unseal checks who wrote an object and returns the envelope and the reader
// for the file behind it.
func unseal(r io.Reader, me core.Identity, from string) (core.Envelope, io.Reader, error) {
	var s sealed
	dec, err := age.Decrypt(r, me.Box)
	if err != nil {
		return s.Envelope, nil, errors.Join(errSeal, err)
	}
	pre := make([]byte, ed25519.SignatureSize+4)
	if _, err := io.ReadFull(dec, pre); err != nil {
		return s.Envelope, nil, errors.Join(errSeal, err)
	}
	n := binary.BigEndian.Uint32(pre[ed25519.SignatureSize:])
	if n > maxHead {
		return s.Envelope, nil, errSeal
	}
	head := make([]byte, n)
	if _, err := io.ReadFull(dec, head); err != nil {
		return s.Envelope, nil, errors.Join(errSeal, err)
	}
	key, err := core.PublicKey(from)
	if err != nil {
		return s.Envelope, nil, err
	}
	if !ed25519.Verify(key, head, pre[:ed25519.SignatureSize]) {
		return s.Envelope, nil, errSeal
	}
	if err := json.Unmarshal(head, &s); err != nil || s.To != me.ID() {
		return s.Envelope, nil, errSeal
	}
	return s.Envelope, dec, nil
}
