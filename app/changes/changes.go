// Package changes tells what is new in each version, in the words of the user.
package changes

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

// Version is one version with what it brought, the same lines in both languages.
type Version struct {
	Version string
	Fa, En  []string
}

//go:embed changes.json
var file []byte

// All is what this build knows, the newest version first.
func All() ([]Version, error) {
	var all []Version
	if err := json.Unmarshal(file, &all); err != nil {
		return nil, fmt.Errorf("changes.json: %w", err)
	}
	for _, v := range all {
		if len(v.Fa) == 0 || len(v.Fa) != len(v.En) || slices.Contains(v.Fa, "") || slices.Contains(v.En, "") {
			return nil, fmt.Errorf("changes.json: version %s needs the same lines in both languages", v.Version)
		}
	}
	return all, nil
}

// Of is what came with a version, nil when nothing is written about it.
func Of(version string) *Version {
	all, err := All()
	if err != nil { // a test reads the file, so no build has a broken one
		return nil
	}
	i := slices.IndexFunc(all, func(v Version) bool { return v.Version == version })
	if i < 0 {
		return nil
	}
	return &all[i]
}

const most = 20 // versions that travel with an update

// Notes goes with the update to a version. It has the versions before as well,
// for a Kandoo that skipped some.
func Notes(version string) (string, error) {
	all, err := All()
	if err != nil {
		return "", err
	}
	if len(all) == 0 || all[0].Version != version {
		return "", fmt.Errorf("app/changes/changes.json does not begin with version %s, write what is new in it first", version)
	}
	b, err := json.Marshal(all[:min(len(all), most)])
	return string(b), err
}

// Since reads the notes of an update and leaves out what a Kandoo of the version
// running has already. Notes it cannot read are none: they only inform.
func Since(notes, running string) []Version {
	var all []Version
	if json.Unmarshal([]byte(notes), &all) != nil {
		return nil
	}
	if i := slices.IndexFunc(all, func(v Version) bool { return v.Version == running }); i >= 0 {
		all = all[:i]
	}
	return all
}
