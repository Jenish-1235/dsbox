package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Jenish-1235/dsbox/internal/newdevbox"
	"github.com/Jenish-1235/dsbox/internal/sysexec"
)

// loadProfiles lists the AWS CLI's profiles, from the files it reads:
// AWS_CONFIG_FILE and AWS_SHARED_CREDENTIALS_FILE when set, as for aws itself.
// A missing file simply has no profiles.
func loadProfiles() []newdevbox.Profile {
	return newdevbox.ParseProfiles(
		readAWSFile("AWS_CONFIG_FILE", "config"),
		readAWSFile("AWS_SHARED_CREDENTIALS_FILE", "credentials"))
}

func readAWSFile(env, name string) string {
	path := os.Getenv(env)
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		path = filepath.Join(home, ".aws", name)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

func findProfile(profiles []newdevbox.Profile, name string) (newdevbox.Profile, bool) {
	i := slices.IndexFunc(profiles, func(p newdevbox.Profile) bool { return p.Name == name })
	if i < 0 {
		return newdevbox.Profile{}, false
	}
	return profiles[i], true
}

// profileRegion is the named profile's own region, or "".
func profileRegion(profiles []newdevbox.Profile, name string) string {
	p, _ := findProfile(profiles, name)
	return p.Region
}

// accountID asks AWS which account profile reaches.
func accountID(ctx context.Context, profile, region string) (string, error) {
	if !sysexec.Exists("aws") {
		return "", errNoAWSCLI
	}
	cmd := exec.CommandContext(ctx, "aws", "sts", "get-caller-identity",
		"--profile", profile, "--region", region, "--query", "Account", "--output", "text")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", awsError(stderr.String(), err)
	}
	id := strings.TrimSpace(string(out))
	return id, newdevbox.CheckAccountID(id)
}

// awsError keeps what the AWS CLI said, which names the problem, without
// its "aws: [ERROR]:" prefix; the exit status alone says nothing.
func awsError(stderr string, err error) error {
	msg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(stderr), "aws: [ERROR]:"))
	if msg == "" {
		return err
	}
	return errors.New(msg)
}

var errNoAWSCLI = errors.New("the AWS CLI isn't installed (brew install awscli)")

// makeProfile says how to make a profile called name.
func makeProfile(name string) string {
	return "make it with aws configure --profile " + name +
		" (access keys) or aws configure sso (IAM Identity Center), then run this again"
}

// profileFix says how to make the named profile work.
func profileFix(name string, profiles []newdevbox.Profile) string {
	p, ok := findProfile(profiles, name)
	switch {
	case !ok:
		return "no such profile in ~/.aws/config or ~/.aws/credentials: " + makeProfile(name)
	case p.SSO:
		return "sign in: aws sso login --profile " + name + ", then run this again"
	default:
		return "check its keys with aws configure --profile " + name +
			"; aws sts get-caller-identity --profile " + name + " shows the same error until it works"
	}
}
