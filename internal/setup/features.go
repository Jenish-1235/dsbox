// Package setup holds what ds setup decides on its own: which features the
// devbox has, which steps follow from them, and the file that keeps caves'
// model keys. It asks nothing and runs nothing, so every rule can be checked
// on its own; cmd/ds asks the questions and runs the commands.
package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/Jenish-1235/dsbox/internal/config"
	"github.com/Jenish-1235/dsbox/internal/newdevbox"
)

// FeaturesKey names the features in a features file:
// DEVBOX_FEATURES=caves,adlc,pushes.
const FeaturesKey = "DEVBOX_FEATURES"

// Features are what a devbox was made with, plus what its developer set up
// since.
type Features struct {
	On []newdevbox.Feature
	// Known is false when no file names the features, as on a devbox made
	// before just new-devbox: ds setup then asks for them.
	Known bool
	// Unknown are names this ds doesn't know, written by a newer dsbox. They
	// are left out of On rather than refused, so an older ds still sets up
	// the rest.
	Unknown []string
}

// ReadFeatures reads the features from each file that exists: the machine's
// (/etc/devbox/features.env, from just new-devbox) and the developer's (the
// features ds setup asked for or was named later).
func ReadFeatures(paths ...string) (Features, error) {
	var f Features
	var on []newdevbox.Feature
	for _, path := range paths {
		names, ok, err := readFeatureNames(path)
		if err != nil {
			return Features{}, err
		}
		f.Known = f.Known || ok
		for _, name := range names {
			if _, known := newdevbox.Info(newdevbox.Feature(name)); known {
				on = append(on, newdevbox.Feature(name))
			} else if !slices.Contains(f.Unknown, name) {
				f.Unknown = append(f.Unknown, name)
			}
		}
	}
	f.On = newdevbox.InCatalogOrder(on)
	return f, nil
}

// readFeatureNames returns the names listed in path; ok is false when the
// file, or its DEVBOX_FEATURES line, isn't there.
func readFeatureNames(path string) (names []string, ok bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read the features: %w", err)
	}
	// Same format as devbox.env, so the shell and systemd could read it too.
	entries, err := config.Parse(data)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", path, err)
	}
	i := slices.IndexFunc(entries, func(e config.Entry) bool { return e.Key == FeaturesKey })
	if i < 0 {
		return nil, false, nil
	}
	for name := range strings.SplitSeq(entries[i].Value, ",") {
		if name = strings.TrimSpace(name); name != "" && name != "none" {
			names = append(names, name)
		}
	}
	return names, true, nil
}

// AddFeatures records fs in the developer's features file, keeping what it
// already lists. An empty fs still writes the file, so a devbox whose
// developer chose nothing isn't asked again.
func AddFeatures(path string, fs ...newdevbox.Feature) error {
	names, _, err := readFeatureNames(path)
	if err != nil {
		return err
	}
	for _, f := range fs {
		if !slices.Contains(names, string(f)) {
			names = append(names, string(f))
		}
	}
	content := "# Features set up with ds setup, besides /etc/devbox/features.env.\n" +
		FeaturesKey + "=" + strings.Join(names, ",") + "\n"
	return writeFile(path, []byte(content), 0o755, 0o644)
}
