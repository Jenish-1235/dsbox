package newdevbox

import (
	"slices"
	"testing"
)

// Ways the profile list goes wrong: sections that aren't profiles
// (sso-session, services) offered as profiles, [profilex] read as a profile,
// the same profile listed twice when it is in both files, a region read from a
// nested setting or a comment, Windows line endings, and default lost in the
// middle of a long list.
func TestParseProfiles(t *testing.T) {
	config := "# my profiles\r\n" +
		"[profile zeta]\r\n" +
		"region = eu-west-1\r\n" +
		"[default]\n" +
		"region=us-east-1\n" +
		"output = json\n" +
		"[profile   devbox-alex  ]\n" +
		"sso_session = work\n" +
		"region = ap-south-1\n" +
		"s3 =\n" +
		"  region = nested-1\n" +
		"[sso-session work]\n" +
		"sso_region = eu-west-1\n" +
		"[services local]\n" +
		"[profilex]\n" +
		"[profile old-sso]\n" +
		"; region = commented-1\n" +
		"# region = commented-2\n" +
		"sso_start_url = https://example.awsapps.com/start\n"
	credentials := "[default]\naws_access_key_id = x\n[keys-only]\n[zeta]\n"

	want := []Profile{
		{Name: "default", Region: "us-east-1"},
		{Name: "devbox-alex", Region: "ap-south-1", SSO: true},
		{Name: "keys-only"},
		{Name: "old-sso", SSO: true},
		{Name: "zeta", Region: "eu-west-1"},
	}
	if got := ParseProfiles(config, credentials); !slices.Equal(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestParseProfilesWithoutFiles(t *testing.T) {
	if got := ParseProfiles("", ""); len(got) != 0 {
		t.Fatalf("got %+v, want none", got)
	}
}
