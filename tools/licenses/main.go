// Command licenses collects the licences of everything invocheck ships: its
// own code, the rules of the CIUS it embeds, and the Go modules linked into
// the command line tool and the desktop app on the platforms of a release.
// It writes THIRD_PARTY_NOTICES.md and the list the app shows,
// cmd/invocheck-app/frontend/licenses.json.
//
//	go run ./tools/licenses          rewrite both files
//	go run ./tools/licenses -check   fail if they are not current
//
// Run it from the root of the repository, with the modules downloaded.
//
// Licensed under the Apache License, Version 2.0 (the "License").
// You may not use this file except in compliance with the License.
// You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// desktop are the platforms of a release of the CLI and the app, server
// those of the server.
var (
	desktop = []string{"darwin/arm64", "windows/amd64"}
	server  = []string{"linux/amd64", "linux/arm64"}
)

// programs are the binaries of a release: the directory of their module and
// the package, relative to the root, the platforms they are built for and
// whether they are built with cgo.
var programs = []struct {
	name, dir, pkg string
	platforms      []string
	cgo            bool
}{
	{"CLI", ".", "./cmd/invocheck", desktop, true},
	{"App", "cmd/invocheck-app", ".", desktop, true},
	{"Server", "server", "./cmd/invocheck-server", server, false},
}

// everywhere is the UsedIn of a part that every program includes.
const everywhere = "CLI, App, Server"

// Entry is one licensed part.
type Entry struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Kind    string `json:"kind"`             // rules, code list, library
	License string `json:"license"`          // SPDX identifier
	UsedIn  string `json:"usedIn"`           // what includes it
	Source  string `json:"source,omitempty"` // where it comes from
	Note    string `json:"note,omitempty"`   // more about it
	Text    string `json:"text"`             // the licence
	// Notice is the NOTICE file of an Apache-2.0 module, which section 4(d)
	// of the licence requires to pass on with the work.
	Notice string `json:"notice,omitempty"`
}

const (
	notices = "THIRD_PARTY_NOTICES.md"
	appList = "cmd/invocheck-app/frontend/licenses.json"
)

func main() {
	check := flag.Bool("check", false, "fail if the files are not current")
	flag.Parse()
	entries, err := collect()
	if err != nil {
		fmt.Fprintln(os.Stderr, "licenses:", err)
		os.Exit(1)
	}
	md := markdown(entries)
	// The app lists what it includes, not what only the server does.
	var inApp []Entry
	for _, e := range entries {
		if strings.Contains(e.UsedIn, "App") {
			inApp = append(inApp, e)
		}
	}
	js, err := json.MarshalIndent(inApp, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "licenses:", err)
		os.Exit(1)
	}
	js = append(js, '\n')
	files := map[string][]byte{notices: md, appList: js}
	stale := false
	for _, name := range []string{notices, appList} {
		if *check {
			if got, err := os.ReadFile(name); err != nil || !bytes.Equal(got, files[name]) {
				fmt.Fprintf(os.Stderr, "licenses: %s is not current, run go run ./tools/licenses\n", name)
				stale = true
			}
			continue
		}
		if err := os.WriteFile(name, files[name], 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "licenses:", err)
			os.Exit(1)
		}
	}
	if stale {
		os.Exit(1)
	}
}

func collect() ([]Entry, error) {
	own, err := os.ReadFile("LICENSE")
	if err != nil {
		return nil, err
	}
	entries := []Entry{{
		Name: "invocheck", Kind: "program", License: "Apache-2.0", UsedIn: everywhere,
		Source: "https://github.com/tim-riep/invocheck", Text: string(own),
	}}
	cen, err := cenEntries()
	if err != nil {
		return nil, err
	}
	entries = append(entries, cen...)
	rules, err := ruleEntries()
	if err != nil {
		return nil, err
	}
	entries = append(entries, rules...)
	entries = append(entries, Entry{
		Name: "EN 16931 code lists", Kind: "code list", License: "see source", UsedIn: everywhere,
		Source: "https://ec.europa.eu/digital-building-blocks/sites/spaces/DIGITAL/pages/467108974/Registry+of+supporting+artefacts+to+implement+EN16931",
		Note: "The names of the codes in the report are generated from the genericode files of the code lists of EN 16931 " +
			"that the European Commission publishes in the Registry of supporting artefacts to implement EN16931. The codes " +
			"themselves come from ISO, UN/ECE and other bodies. EN 16931 is a standard of CEN; its copyright remains with CEN.",
		Text: "",
	})
	goEntries, err := moduleEntries()
	if err != nil {
		return nil, err
	}
	return append(entries, goEntries...), nil
}

// cenEntries are the releases of the validation artefacts of CEN in cen/.
func cenEntries() ([]Entry, error) {
	lics, err := filepath.Glob("cen/*/LICENSE.txt")
	if err != nil {
		return nil, err
	}
	sort.Strings(lics)
	var out []Entry
	for _, lic := range lics {
		dir := filepath.Base(filepath.Dir(lic))
		version := strings.TrimPrefix(dir, "en16931-")
		text, err := os.ReadFile(lic)
		if err != nil {
			return nil, err
		}
		out = append(out, Entry{
			Name: "EN 16931 validation artefacts (CEN)", Version: version, Kind: "rules", License: kind(string(text)), UsedIn: everywhere,
			Source: "https://github.com/ConnectingEurope/eInvoicing-EN16931/releases/tag/validation-" + version,
			Note:   "The compiled Schematron (XSLT) of the rules of EN 16931 for UBL and CII, in cen/" + dir + ", unchanged.",
			Text:   string(text),
		})
	}
	return out, nil
}

// ruleEntries are the rules of the CIUS in cius/, each with its licence.
func ruleEntries() ([]Entry, error) {
	dirs, err := filepath.Glob("cius/*/LICENSE")
	if err != nil {
		return nil, err
	}
	sort.Strings(dirs)
	var out []Entry
	for _, lic := range dirs {
		dir := filepath.Base(filepath.Dir(lic))
		text, err := os.ReadFile(lic)
		if err != nil {
			return nil, err
		}
		e := Entry{Kind: "rules", License: kind(string(text)), UsedIn: everywhere, Text: string(text)}
		switch {
		case strings.HasPrefix(dir, "xrechnung-"):
			release := strings.TrimPrefix(dir, "xrechnung-3.0.2-schematron-")
			e.Name, e.Version = "XRechnung Schematron (KoSIT)", release
			e.Source = "https://github.com/itplr-kosit/xrechnung-schematron/releases/tag/release-" + release
			if release >= "2.6.0" {
				e.Source = "https://github.com/itplr-kosit/xrechnung-schematron/releases/tag/v" + release
			}
			e.Note = "Schematron of XRechnung 3.0.2 by KoSIT (Koordinierungsstelle für IT-Standards), in cius/" + dir + ", unchanged."
		case strings.HasPrefix(dir, "zugferd-"):
			parts := strings.SplitN(strings.TrimPrefix(dir, "zugferd-"), "-", 2)
			e.Name, e.Version = "ZUGFeRD / Factur-X "+strings.ToUpper(parts[1])+" (FeRD)", parts[0]
			e.Source = "https://www.ferd-net.de"
			e.Note = "Schema, Schematron and code lists of the profile " + strings.ToUpper(parts[1]) + " of ZUGFeRD " + parts[0] +
				" / Factur-X 1.09.2 by FeRD (Forum elektronische Rechnung Deutschland), in cius/" + dir +
				", unchanged. The specification declares them free of copyright, provided as is under the Apache License 2.0."
		default:
			return nil, fmt.Errorf("%s: unknown rules", dir)
		}
		out = append(out, e)
	}
	return out, nil
}

type module struct {
	Path, Version, Dir string
	Main               bool
}

// moduleEntries are the Go modules linked into the programs on the
// platforms of a release, and Go itself.
func moduleEntries() ([]Entry, error) {
	used := map[string]map[string]bool{}     // module path -> program/platform
	mods := map[string]module{}              // module path -> the first seen
	versions := map[string]map[string]bool{} // module path -> its versions

	modDir := map[string]string{} // module path -> the directory of a module that uses it
	for _, p := range programs {
		for _, pl := range p.platforms {
			goos, goarch, _ := strings.Cut(pl, "/")
			list, err := goList(p.dir, goos, goarch, p.cgo, "list", "-deps", "-f", "{{if .Module}}{{.Module.Path}}@{{.Module.Version}}{{end}}", p.pkg)
			if err != nil {
				return nil, err
			}
			for _, pv := range strings.Fields(list) {
				path, version, _ := strings.Cut(pv, "@")
				if path == "github.com/tim-riep/invocheck" || strings.HasPrefix(path, "github.com/tim-riep/invocheck/") {
					continue
				}
				if used[path] == nil {
					used[path] = map[string]bool{}
				}
				used[path][p.name+" ("+platformName(pl)+")"] = true
				if modDir[path] == "" {
					modDir[path] = p.dir
				}
				if versions[path] == nil {
					versions[path] = map[string]bool{}
				}
				versions[path][version+" ("+p.name+")"] = true
			}
			js, err := goList(p.dir, goos, goarch, p.cgo, "list", "-m", "-json", "all")
			if err != nil {
				return nil, err
			}
			dec := json.NewDecoder(strings.NewReader(js))
			for dec.More() {
				var m module
				if err := dec.Decode(&m); err != nil {
					return nil, err
				}
				if _, ok := mods[m.Path]; !ok && !m.Main {
					mods[m.Path] = m
				}
			}
		}
	}
	var paths []string
	for p := range used {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var out []Entry
	for _, p := range paths {
		m, ok := mods[p]
		if !ok {
			return nil, fmt.Errorf("%s: module not found", p)
		}
		if m.Dir == "" {
			// Not in the module cache yet, as a module of another platform
			// on a fresh machine.
			js, err := goList(modDir[p], "", "", true, "mod", "download", "-json", m.Path+"@"+m.Version)
			if err != nil {
				return nil, err
			}
			if err := json.Unmarshal([]byte(js), &m); err != nil || m.Dir == "" {
				return nil, fmt.Errorf("%s: downloading the module: %v", p, err)
			}
		}
		text, err := licenseText(m.Dir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		version := m.Version
		if len(versions[p]) > 1 {
			var l []string
			seen := map[string]bool{}
			for v := range versions[p] {
				if !seen[v] {
					seen[v] = true
					l = append(l, v)
				}
			}
			sort.Strings(l)
			bare := map[string]bool{}
			for _, v := range l {
				bare[strings.Fields(v)[0]] = true
			}
			if len(bare) > 1 {
				version = strings.Join(l, ", ")
			}
		}
		notice, err := noticeText(m.Dir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		out = append(out, Entry{
			Name: p, Version: version, Kind: "library", License: kind(text), UsedIn: usedIn(used[p]),
			Source: "https://" + p, Text: text, Notice: notice,
		})
	}
	goroot, err := goList(".", "", "", true, "env", "GOROOT")
	if err != nil {
		return nil, err
	}
	goroot = strings.TrimSpace(goroot)
	var text []byte
	for _, f := range []string{filepath.Join(goroot, "LICENSE"), filepath.Join(goroot, "..", "LICENSE")} {
		if text, err = os.ReadFile(f); err == nil {
			break
		}
	}
	if err != nil {
		return nil, fmt.Errorf("the licence of Go: %w", err)
	}
	out = append(out, Entry{
		Name: "Go", Kind: "library", License: kind(string(text)), UsedIn: everywhere,
		Source: "https://go.dev", Note: "The runtime and standard library of Go, linked into every program.", Text: string(text),
	})
	return out, nil
}

func goList(dir, goos, goarch string, cgo bool, args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if cgo {
		cmd.Env = append(cmd.Env, "CGO_ENABLED=1")
	}
	if goos != "" {
		cmd.Env = append(cmd.Env, "GOOS="+goos, "GOARCH="+goarch)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go %s: %v: %s", strings.Join(args, " "), err, stderr.String())
	}
	return string(out), nil
}

func platformName(pl string) string {
	return map[string]string{"darwin/arm64": "macOS", "windows/amd64": "Windows", "linux/amd64": "Linux x86-64", "linux/arm64": "Linux ARM64"}[pl]
}

// usedIn says which programs include a module, shortly where it is all.
func usedIn(set map[string]bool) string {
	// A program that includes the module on all its platforms is named
	// alone, else with the platforms: "App (Windows), Server".
	var l []string
	for _, p := range programs {
		var on []string
		for _, pl := range p.platforms {
			if k := p.name + " (" + platformName(pl) + ")"; set[k] {
				on = append(on, k)
			}
		}
		switch len(on) {
		case 0:
		case len(p.platforms):
			l = append(l, p.name)
		default:
			sort.Strings(on)
			l = append(l, on...)
		}
	}
	return strings.Join(l, ", ")
}

var licenseFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying)(\.(md|txt))?$`)

func licenseText(dir string) (string, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, f := range files {
		if !f.IsDir() && licenseFile.MatchString(f.Name()) {
			b, err := os.ReadFile(filepath.Join(dir, f.Name()))
			return string(b), err
		}
	}
	return "", errors.New("no licence file")
}

var noticeFile = regexp.MustCompile(`(?i)^notice(\.(md|txt))?$`)

// noticeText is the NOTICE file of a module, or "" if it has none.
func noticeText(dir string) (string, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, f := range files {
		if !f.IsDir() && noticeFile.MatchString(f.Name()) {
			b, err := os.ReadFile(filepath.Join(dir, f.Name()))
			return string(b), err
		}
	}
	return "", nil
}

// kind names the licence of a text by SPDX.
func kind(text string) string {
	switch {
	case strings.Contains(text, "European Union Public Licence") && strings.Contains(text, "1.2"):
		return "EUPL-1.2"
	case strings.Contains(text, "Apache License") && strings.Contains(text, "Version 2.0"):
		return "Apache-2.0"
	case strings.Contains(text, "Permission is hereby granted, free of charge"):
		return "MIT"
	case strings.Contains(text, "Redistribution and use in source and binary forms") && strings.Contains(text, "Neither the name"):
		return "BSD-3-Clause"
	case strings.Contains(text, "Redistribution and use in source and binary forms"):
		return "BSD-2-Clause"
	}
	return "unknown"
}

func markdown(entries []Entry) []byte {
	var b bytes.Buffer
	b.WriteString("# Third-party notices\n\n")
	b.WriteString("GENERATED FILE, DO NOT EDIT. Written by `go run ./tools/licenses`.\n\n")
	b.WriteString("invocheck is licensed under the Apache License 2.0. It embeds rules and code lists of others, and its programs " +
		"link Go modules of others. The desktop app shows the parts it includes under \"Licences\".\n\n")
	b.WriteString("| Part | Version | Kind | Licence | Used in |\n|---|---|---|---|---|\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", e.Name, e.Version, e.Kind, e.License, e.UsedIn)
	}
	for _, e := range entries {
		title := e.Name
		if e.Version != "" {
			title += " " + e.Version
		}
		fmt.Fprintf(&b, "\n## %s\n\n", title)
		if e.Source != "" {
			fmt.Fprintf(&b, "Source: %s\n\n", e.Source)
		}
		if e.Note != "" {
			b.WriteString(e.Note + "\n\n")
		}
		fmt.Fprintf(&b, "Licence: %s. Used in: %s.\n", e.License, e.UsedIn)
		if e.Text != "" {
			b.WriteString("\n```text\n" + strings.TrimRight(e.Text, "\n") + "\n```\n")
		}
		if e.Notice != "" {
			b.WriteString("\nNOTICE:\n\n```text\n" + strings.TrimRight(e.Notice, "\n") + "\n```\n")
		}
	}
	return b.Bytes()
}
