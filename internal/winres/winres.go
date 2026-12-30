// Package winres writes the Windows resources of a program as an object file
// that go build links in, and names the version of a build
// (docs/SPEC-winres.md). It uses the standard library only.
package winres

import (
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Settings is winres.json. Every field is required.
type Settings struct {
	Name      string `json:"name"`      // the name of the product, also shown in the Task Manager
	Version   string `json:"version"`   // "2.4.0": the only place where it is set
	Company   string `json:"company"`   //
	Copyright string `json:"copyright"` //
	Filename  string `json:"filename"`  // "RestoreSafe.exe"
	Icon      string `json:"icon"`      // .ico file, relative to winres.json
}

var numberRE = regexp.MustCompile(`^(\d{1,4})\.(\d{1,4})\.(\d{1,4})$`)

// Load reads and checks a settings file.
func Load(path string) (Settings, error) {
	var s Settings
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s, json.RejectUnknownMembers(true)); err != nil {
		return s, fmt.Errorf("%s: %w", path, err)
	}
	for _, f := range [][2]string{{"name", s.Name}, {"company", s.Company}, {"copyright", s.Copyright}, {"filename", s.Filename}, {"icon", s.Icon}} {
		if f[1] == "" {
			return s, fmt.Errorf("%s: %s is missing", path, f[0])
		}
	}
	if !numberRE.MatchString(s.Version) {
		return s, fmt.Errorf("%s: version %q is not of the form 1.2.3", path, s.Version)
	}
	return s, nil
}

// Run is the command line.
func Run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: winres version [-release] | winres make -version V -o FILE")
	}
	flags := flag.NewFlagSet("winres "+args[0], flag.ContinueOnError)
	file := flags.String("f", "winres/winres.json", "settings `file`")
	switch args[0] {
	case "version":
		release := flags.Bool("release", false, "the version of a release, without the commit")
		s, err := parse(flags, args[1:], file)
		if err != nil {
			return err
		}
		v := s.Version
		if !*release {
			changed, err := workspace()
			if err != nil {
				return err
			}
			if v, err = devVersion(s.Version, changed, git, time.Now()); err != nil {
				return err
			}
		}
		_, err = fmt.Fprintln(out, v)
		return err
	case "make":
		version := flags.String("version", "", "`version` of the build, from winres version")
		object := flags.String("o", "", "object `file` to write, named *_windows_amd64.syso")
		s, err := parse(flags, args[1:], file)
		if err != nil {
			return err
		}
		if *version == "" || *object == "" {
			return errors.New("make needs -version and -o")
		}
		data, err := Object(s, *version, filepath.Dir(*file))
		if err != nil {
			return err
		}
		return os.WriteFile(*object, data, 0o644)
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func parse(flags *flag.FlagSet, args []string, file *string) (Settings, error) {
	if err := flags.Parse(args); err != nil {
		return Settings{}, err
	}
	if flags.NArg() > 0 {
		return Settings{}, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return Load(*file)
}

// Object returns the object file with the resources of a build. dir is the
// folder of the settings.
func Object(s Settings, version, dir string) ([]byte, error) {
	icon, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(s.Icon)))
	if err != nil {
		return nil, err
	}
	images, group, err := splitIcon(icon)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.Icon, err)
	}
	info, err := versionInfo(s, version)
	if err != nil {
		return nil, err
	}
	var rs []resource
	for i, img := range images {
		rs = append(rs, resource{typeIcon, uint32(i + 1), img})
	}
	rs = append(rs, resource{typeIconGroup, 1, group}, resource{typeVersion, 1, info}, resource{typeManifest, 1, manifest(s)})
	return object(rs), nil
}
