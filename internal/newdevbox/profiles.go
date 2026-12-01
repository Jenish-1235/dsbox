package newdevbox

import (
	"slices"
	"strings"
)

// Profile is an AWS CLI profile as the operator's files describe it.
type Profile struct {
	Name   string
	Region string // its default region, or ""
	SSO    bool   // it signs in through IAM Identity Center (aws sso login)
}

// ParseProfiles reads profile names from the contents of ~/.aws/config and
// ~/.aws/credentials, default first and the rest sorted. In config a profile
// is [default] or [profile <name>]; other sections, such as [sso-session x],
// aren't profiles. In credentials every section is one.
func ParseProfiles(config, credentials string) []Profile {
	byName := map[string]*Profile{}
	get := func(name string) *Profile {
		if byName[name] == nil {
			byName[name] = &Profile{Name: name}
		}
		return byName[name]
	}
	eachSection(config, func(section string) func(key, value string) {
		name, ok := configProfileName(section)
		if !ok {
			return nil
		}
		p := get(name)
		return func(key, value string) {
			switch key {
			case "region":
				p.Region = value
			case "sso_session", "sso_start_url":
				p.SSO = true
			}
		}
	})
	eachSection(credentials, func(section string) func(key, value string) {
		get(section)
		return nil
	})

	profiles := make([]Profile, 0, len(byName))
	for _, p := range byName {
		profiles = append(profiles, *p)
	}
	slices.SortFunc(profiles, func(a, b Profile) int {
		return strings.Compare(sortKey(a.Name), sortKey(b.Name))
	})
	return profiles
}

// sortKey puts default before every other name.
func sortKey(name string) string {
	if name == "default" {
		return ""
	}
	return "~" + name
}

func configProfileName(section string) (string, bool) {
	if section == "default" {
		return section, true
	}
	if rest, ok := strings.CutPrefix(section, "profile"); ok && rest != strings.TrimLeft(rest, " \t") {
		name := strings.TrimSpace(rest)
		return name, name != ""
	}
	return "", false
}

// eachSection walks an INI file the way the AWS CLI reads it: comments start
// a line with # or ;, and an indented line continues the previous value (a
// nested setting such as s3's), so it is never a key of the section. For each
// section, open returns what to do with its keys, or nil to skip them.
func eachSection(text string, open func(section string) func(key, value string)) {
	var keys func(key, value string)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "", trimmed[0] == '#', trimmed[0] == ';':
		case strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]"):
			keys = open(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
		case line != strings.TrimLeft(line, " \t"):
		case keys != nil:
			if key, value, ok := strings.Cut(trimmed, "="); ok {
				keys(strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value))
			}
		}
	}
}
