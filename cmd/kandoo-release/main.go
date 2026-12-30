// Command kandoo-release signs a build and writes the file the app reads to
// find newer versions.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Serajian/kandoo/app/changes"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "kandoo-release:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	f := flag.NewFlagSet("kandoo-release", flag.ContinueOnError)
	key := f.String("key", "", "file with the private half of the signing key")
	create := f.Bool("new", false, "make the key instead, and print its public half")
	version := f.String("version", "", "version of the build, like 1.2.0")
	from := f.String("url", "", "address of the folder the zips are downloaded from")
	f.Usage = func() {
		fmt.Fprintln(f.Output(), "Usage: kandoo-release -key FILE -new\n       kandoo-release -key FILE -version V -url URL arm64=Kandoo-Apple.zip amd64=Kandoo-Intel.zip > update.json\nSigns the builds of Kandoo, one for each kind of Mac, and describes them for the updater.\nA zip that is not on this Mac comes with its size and sha256: arm64=Kandoo-Apple.zip,SIZE,SUM\nFlags:")
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		return err
	}
	if *key == "" {
		return errors.New("-key is missing")
	}
	if *create {
		return newKey(*key, out)
	}
	if *version == "" || *from == "" || f.NArg() == 0 {
		return errors.New("-version, -url and the zips are needed")
	}
	return describe(*key, *version, *from, f.Args(), out)
}

func newKey(path string, out io.Writer) error {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// An app only takes updates signed with the key it was built with, so an
	// existing key is never overwritten.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(file, base64.StdEncoding.EncodeToString(private.Seed()))
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, base64.StdEncoding.EncodeToString(public))
	return err
}

type artifact struct {
	URL           string `json:"url"`
	Filename      string `json:"filename"`
	Filetype      string `json:"filetype"`
	Size          int64  `json:"size"`
	Platform      string `json:"platform"`
	Arch          string `json:"arch"`
	DigestAlgo    string `json:"digestAlgo"`
	Digest        string `json:"digest"`
	SignatureAlgo string `json:"signatureAlgo"`
	Signature     string `json:"signature"`
	sum           []byte
}

type manifest struct {
	SchemaVersion int        `json:"schemaVersion"`
	Version       string     `json:"version"`
	Name          string     `json:"name"`
	PublishedAt   time.Time  `json:"publishedAt"`
	Notes         string     `json:"notes"` // not signed, so the app shows it as plain text
	Artifacts     []artifact `json:"artifacts"`
}

func describe(key, version, from string, zips []string, out io.Writer) error {
	text, err := os.ReadFile(key)
	if err != nil {
		return err
	}
	seed, err := base64.StdEncoding.DecodeString(string(text))
	if err != nil || len(seed) != ed25519.SeedSize {
		return fmt.Errorf("%s is not a signing key", key)
	}
	notes, err := changes.Notes(version)
	if err != nil {
		return err
	}
	m := manifest{SchemaVersion: 1, Version: version, Notes: notes, Name: "Kandoo " + version, PublishedAt: time.Now().UTC().Truncate(time.Second)}
	for _, zip := range zips {
		arch, path, _ := strings.Cut(zip, "=")
		// Without its kind a build would be offered to every Mac.
		if arch != "arm64" && arch != "amd64" {
			return fmt.Errorf("%s does not begin with arm64= or amd64=", zip)
		}
		read := measure
		if strings.Contains(path, ",") {
			read = told
		}
		a, err := read(path)
		if err != nil {
			return err
		}
		a.Filetype, a.Platform, a.DigestAlgo, a.SignatureAlgo = "zip", "darwin", "sha256", "ed25519"
		a.Digest = base64.StdEncoding.EncodeToString(a.sum)
		a.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.NewKeyFromSeed(seed), a.sum)) // the updater checks the signature over the digest
		a.Arch, a.URL = arch, strings.TrimRight(from, "/")+"/"+a.Filename
		m.Artifacts = append(m.Artifacts, a)
	}
	e := json.NewEncoder(out)
	e.SetIndent("", "  ")
	return e.Encode(m)
}

// told takes NAME,SIZE,SUM for a zip that GitHub built and has.
func told(zip string) (artifact, error) {
	parts := strings.Split(zip, ",")
	if len(parts) != 3 {
		return artifact{}, fmt.Errorf("%s is not NAME,SIZE,SUM", zip)
	}
	size, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || size <= 0 {
		return artifact{}, fmt.Errorf("%s: %q is not a size", parts[0], parts[1])
	}
	sum, err := hex.DecodeString(parts[2])
	if err != nil || len(sum) != sha256.Size {
		return artifact{}, fmt.Errorf("%s: %q is not a sha256", parts[0], parts[2])
	}
	return artifact{Filename: filepath.Base(parts[0]), Size: size, sum: sum}, nil
}

func measure(zip string) (artifact, error) {
	file, err := os.Open(zip)
	if err != nil {
		return artifact{}, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return artifact{}, err
	}
	return artifact{Filename: filepath.Base(zip), Size: size, sum: hash.Sum(nil)}, nil
}
