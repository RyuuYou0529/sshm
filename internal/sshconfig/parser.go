package sshconfig

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"sshm/internal/model"
	"sshm/internal/store"
)

// ParseResult contains named hosts and global wildcard options extracted from ~/.ssh/config.
type ParseResult struct {
	Hosts         []model.Host
	GlobalOptions map[string]string
}

// ParseFile parses an OpenSSH config file into sshm hosts and global defaults.
func ParseFile(path string) (*ParseResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open ssh config %s: %w", path, err)
	}
	defer f.Close()
	return Parse(f)
}

// Parse reads OpenSSH config directives from r and extracts named Host entries
// (defaulted to group="ungrouped", type="local", active=true) plus Host * global options.
func Parse(r io.Reader) (*ParseResult, error) {
	res := &ParseResult{
		Hosts:         []model.Host{},
		GlobalOptions: map[string]string{},
	}

	type sectionKind int
	const (
		sectionNone sectionKind = iota
		sectionHosts
		sectionGlobal
		sectionSkip
	)

	kind := sectionNone
	var activeIndices []int
	seenAliases := map[string]int{}

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, val, ok := splitDirective(line)
		if !ok {
			continue
		}
		lowerKey := strings.ToLower(key)

		switch lowerKey {
		case "host":
			patterns := strings.Fields(val)
			if len(patterns) == 0 {
				kind = sectionSkip
				activeIndices = nil
				continue
			}
			if len(patterns) == 1 && patterns[0] == "*" {
				kind = sectionGlobal
				activeIndices = nil
				continue
			}

			// If any token contains a wildcard/negation (*, ?, !), preserve the whole
			// Host pattern line intact (e.g. "c00*" or "c00* !c001") as a single pattern entry.
			// Otherwise, expand multiple concrete aliases on the same Host line individually.
			hasWildcard := false
			for _, p := range patterns {
				if strings.ContainsAny(p, "*?!") {
					hasWildcard = true
					break
				}
			}

			var aliases []string
			if hasWildcard {
				aliases = []string{strings.Join(patterns, " ")}
			} else {
				aliases = patterns
			}

			kind = sectionHosts
			activeIndices = activeIndices[:0]
			for _, alias := range aliases {
				if idx, exists := seenAliases[alias]; exists {
					activeIndices = append(activeIndices, idx)
					continue
				}
				h := model.Host{
					Alias:  alias,
					Groups: []string{model.DefaultGroup},
					Type:   model.HostTypeLocal,
					Active: true,
				}
				res.Hosts = append(res.Hosts, h)
				idx := len(res.Hosts) - 1
				seenAliases[alias] = idx
				activeIndices = append(activeIndices, idx)
			}

		case "match":
			// Do not attach Match-scoped directives to the previous Host block.
			kind = sectionSkip
			activeIndices = nil

		case "include":
			// Skip Include directives when importing.
			continue

		default:
			switch kind {
			case sectionGlobal:
				if _, exists := res.GlobalOptions[key]; !exists {
					res.GlobalOptions[key] = val
				}
			case sectionHosts:
				for _, idx := range activeIndices {
					applyDirective(&res.Hosts[idx], key, val)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	// OpenSSH defaults HostName to the Host alias if omitted (for concrete hosts only).
	for i := range res.Hosts {
		if res.Hosts[i].HostName == "" && !store.IsPatternAlias(res.Hosts[i].Alias) {
			res.Hosts[i].HostName = res.Hosts[i].Alias
		}
	}
	if len(res.GlobalOptions) == 0 {
		res.GlobalOptions = nil
	}

	return res, nil
}

func applyDirective(h *model.Host, key, val string) {
	switch strings.ToLower(key) {
	case "hostname":
		if h.HostName == "" {
			h.HostName = val
		}
	case "user":
		if h.User == "" {
			h.User = val
		}
	case "port":
		if h.Port == 0 {
			if p, err := strconv.Atoi(val); err == nil && p > 0 && p <= 65535 {
				h.Port = p
			}
		}
	case "identityfile":
		if h.IdentityFile == "" {
			h.IdentityFile = val
		}
	case "proxyjump":
		if h.ProxyJump == "" {
			h.ProxyJump = val
		}
	default:
		if h.ExtraOptions == nil {
			h.ExtraOptions = map[string]string{}
		}
		if _, exists := h.ExtraOptions[key]; !exists {
			h.ExtraOptions[key] = val
		}
	}
}

// splitDirective splits an OpenSSH config line into keyword and argument.
// Supports both "Key Value" and "Key=Value", stripping inline quotes around the value.
func splitDirective(line string) (string, string, bool) {
	line = stripInlineComment(line)
	line = strings.TrimSpace(line)
	if line == "" {
		return "", "", false
	}

	sepIdx := strings.IndexAny(line, " \t=")
	if sepIdx <= 0 {
		return "", "", false
	}
	key := strings.TrimSpace(line[:sepIdx])
	rest := strings.TrimSpace(line[sepIdx:])
	rest = strings.TrimPrefix(rest, "=")
	rest = strings.TrimSpace(rest)
	if key == "" || rest == "" {
		return "", "", false
	}

	if len(rest) >= 2 && rest[0] == '"' && rest[len(rest)-1] == '"' {
		rest = rest[1 : len(rest)-1]
	}
	return key, rest, true
}

func stripInlineComment(line string) string {
	inQuotes := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuotes = !inQuotes
		case '#':
			if !inQuotes {
				return line[:i]
			}
		}
	}
	return line
}
