package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// A Git service builds what the repository holds: a Dockerfile, a Compose file, or a
// Node.js project (package.json). The choice is made at each deploy, from the clone.

// composeNames are the Compose files a repository may hold, in order of preference.
var composeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}

var firstNumber = regexp.MustCompile(`\d+`)

// detectBuild returns the spec to deploy: a Git service with no build chosen gets the
// build the repository asks for. Explicit builds and other types are returned as they are.
func detectBuild(source string, s serviceSpec) (serviceSpec, error) {
	if s.Type != "git" || s.Build != "" {
		return s, nil
	}
	has := func(name string) bool { return fileExists(filepath.Join(source, name)) }
	switch {
	case s.File != "":
		// the path the user gave: a Compose file if its name says so, else a Dockerfile
		if !has(s.File) {
			return s, fmt.Errorf("%s not found in the repository", s.File)
		}
		if isComposeFile(s.File) {
			s.Build = "compose"
		} else {
			s.Build = "dockerfile"
		}
	case has("Dockerfile"):
		s.Build, s.File = "dockerfile", "Dockerfile"
	default:
		for _, name := range composeNames {
			if has(name) {
				s.Build, s.File = "compose", name
				break
			}
		}
	}
	if s.Build == "" {
		if !has("package.json") {
			return s, errors.New("the repository has no Dockerfile, Compose file or package.json")
		}
		return nodeProject(source, s)
	}
	if s.Build == "compose" && s.Domain != "" && s.Expose == "" {
		return s, errors.New("the Compose file is used: name the service that receives the domain")
	}
	return s, nil
}

func isComposeFile(name string) bool {
	ext := filepath.Ext(name)
	return ext == ".yml" || ext == ".yaml"
}

// nodeProject reads the version and the start command of a Node.js repository. What the
// spec already sets wins.
func nodeProject(source string, s serviceSpec) (serviceSpec, error) {
	b, err := os.ReadFile(filepath.Join(source, "package.json"))
	if err != nil {
		return s, err
	}
	var pkg struct {
		Main    string `json:"main"`
		Engines struct {
			Node string `json:"node"`
		} `json:"engines"`
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(b, &pkg); err != nil {
		return s, fmt.Errorf("package.json: %w", err)
	}
	s.Type = "node"
	if s.Node == "" {
		// the project's own pin first, then the range it declares, then the default
		major := ""
		if pin, err := os.ReadFile(filepath.Join(source, ".nvmrc")); err == nil {
			if major, err = nodeMajorPin(string(pin)); err != nil {
				return s, err
			}
		}
		if major == "" {
			if major, err = nodeMajor(pkg.Engines.Node); err != nil {
				return s, err
			}
		}
		s.Node = major
	}
	// a Prisma project migrates its database before it starts
	if s.Before == "" && fileExists(filepath.Join(source, "prisma", "schema.prisma")) {
		s.Before = "npx prisma migrate deploy"
	}
	if s.Start == "" {
		// the same order as Railpack and Nixpacks: a start script, then the main file, then index.js
		switch {
		case pkg.Scripts["start"] != "":
			s.Start = "npm start"
		case pkg.Main != "" && fileExists(filepath.Join(source, pkg.Main)):
			s.Start = "node " + pkg.Main
		case fileExists(filepath.Join(source, "index.js")):
			s.Start = "node index.js"
		default:
			return s, errors.New("package.json has no start script, and there is no main file or index.js: add a start script")
		}
	}
	return s, nil
}

// nodeMajors are the majors the panel runs, newest first: the Active and Maintenance LTS lines.
var nodeMajors = []string{"26", "24", "22"}

var (
	rangeLow  = regexp.MustCompile(`(?:>=|\^|~|^)\s*v?(\d+)`)
	rangeHigh = regexp.MustCompile(`<(=?)\s*v?(\d+)`)
)

// nodeMajorPin reads a .nvmrc: a major such as 24, or a full version such as 24.11.1 or v24.11.1.
// Aliases such as lts/* name no major, so they fall back to engines.node.
func nodeMajorPin(pin string) (string, error) {
	line := strings.TrimSpace(strings.Split(strings.TrimSpace(pin), "\n")[0])
	m := regexp.MustCompile(`^v?(\d+)(\.\d+){0,2}$`).FindStringSubmatch(line)
	if m == nil {
		return "", nil
	}
	for _, major := range nodeMajors {
		if major == m[1] {
			return major, nil
		}
	}
	return "", fmt.Errorf(".nvmrc asks for Node.js %s: not supported (%s): change it", m[1], strings.Join(nodeMajors, ", "))
}

// nodeMajor picks the newest supported major inside engines.node, such as ">=22 <27" (26),
// "^24.1.0" (24) or ">=18 <23" (22). Nothing declared gives the default. A range that holds
// no supported major is an error: the panel doesn't guess.
func nodeMajor(engines string) (string, error) {
	engines = strings.TrimSpace(engines)
	if engines == "" || engines == "*" {
		return nodeDefault, nil
	}
	low, high := 0, 1<<30
	if m := rangeLow.FindStringSubmatch(engines); m != nil {
		low, _ = strconv.Atoi(m[1])
		// a caret, a tilde or a bare major pins the same major
		if !strings.Contains(engines, ">") && !strings.Contains(engines, "<") {
			high = low
		}
	}
	if m := rangeHigh.FindStringSubmatch(engines); m != nil {
		n, _ := strconv.Atoi(m[2])
		if m[1] == "" {
			n--
		}
		high = n
	}
	for _, major := range nodeMajors {
		if n, _ := strconv.Atoi(major); n >= low && n <= high {
			return major, nil
		}
	}
	return "", fmt.Errorf("engines.node %q matches no supported Node.js version (%s): change it in package.json", engines, strings.Join(nodeMajors, ", "))
}
