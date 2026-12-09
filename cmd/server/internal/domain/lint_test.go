package domain

import (
	"reflect"
	"strings"
	"testing"
)

func TestLintRules(t *testing.T) {
	text := func(s string) []FileContent { return []FileContent{{Path: "notes.txt", Data: []byte(s)}} }
	awsIDValue := "AKIA" + strings.Repeat("A", 16)
	awsSecretValue := "AWS_SECRET_ACCESS_KEY=" + strings.Repeat("a", 40)
	for _, tc := range []struct {
		name     string
		rule     string
		severity string
		files    []FileContent
		fires    bool
	}{
		{"private-key", "secret.private-key", SeverityBlock, text("-----BEGIN PRIVATE KEY-----\nredacted\n-----END PRIVATE KEY-----"), true},
		{"rsa-private-key", "secret.private-key", SeverityBlock, text("-----BEGIN RSA PRIVATE KEY-----"), true},
		{"openssh-private-key", "secret.private-key", SeverityBlock, text("-----BEGIN OPENSSH PRIVATE KEY-----"), true},
		{"encrypted-private-key", "secret.private-key", SeverityBlock, text("-----BEGIN ENCRYPTED PRIVATE KEY-----"), true},
		{"public-key", "secret.private-key", SeverityBlock, text("-----BEGIN PUBLIC KEY-----"), false},
		{"private-key-mention", "secret.private-key", SeverityBlock, text("Use a PEM private key from your environment."), false},
		{"access-key-short", "secret.access-key", SeverityBlock, text("skh_" + strings.Repeat("a", 19)), false},
		{"access-key-prefix-mentions", "secret.access-key", SeverityBlock, text("apk_ trk_<key> agg_… skh_… skh_<key>"), false},
		{"aws-pair", "secret.aws", SeverityBlock, text(awsIDValue + "\n" + awsSecretValue), true},
		{"aws-json", "secret.aws", SeverityBlock, text(`{"AccessKeyId":"` + awsIDValue + `","SecretAccessKey":"` + strings.Repeat("a", 40) + `"}`), true},
		{"aws-split-files", "secret.aws", SeverityBlock, []FileContent{{Path: "id", Data: []byte(awsIDValue)}, {Path: "secret", Data: []byte(awsSecretValue)}}, true},
		{"aws-id-only", "secret.aws", SeverityBlock, text(awsIDValue), false},
		{"aws-secret-only", "secret.aws", SeverityBlock, text(awsSecretValue), false},
		{"aws-short-secret", "secret.aws", SeverityBlock, text(awsIDValue + "\nAWS_SECRET_ACCESS_KEY=" + strings.Repeat("a", 39)), false},
		{"github-mention", "secret.github-token", SeverityBlock, text("ghp_<token> github_pat_…"), false},
		{"github-short", "secret.github-token", SeverityBlock, text("ghp_" + strings.Repeat("a", 19)), false},
		{"invalid-utf8", "binary.unsupported", SeverityBlock, text("\xff\xfe"), true},
		{"nul", "binary.unsupported", SeverityBlock, text("text\x00more"), true},
		{"text", "binary.unsupported", SeverityBlock, text("日本語\nplain text\n"), false},
		{"empty-file", "binary.unsupported", SeverityBlock, text(""), false},
		{"png-magic-not-extension", "binary.unsupported", SeverityBlock, text("\x89PNG\r\n\x1a\n\x00"), false},
		{"jpeg-magic-not-extension", "binary.unsupported", SeverityBlock, text("\xff\xd8\xff\xe0\x00"), false},
		{"webp-magic-not-extension", "binary.unsupported", SeverityBlock, text("RIFF\x00\x00\x00\x00WEBP"), false},
		{"wrong-riff-type", "binary.unsupported", SeverityBlock, text("RIFF\x00\x00\x00\x00WAVE"), true},
		{"fake-png-extension", "binary.unsupported", SeverityBlock, []FileContent{{Path: "image.png", Data: []byte("\xffnot png")}}, true},
		{"truncated-webp", "binary.unsupported", SeverityBlock, text("RIFF\x00\x00\x00\x00WEB"), true},
		{"curl-shell", "shell.pipe-download", SeverityWarn, text("curl -fsSL https://example.org/install | sh"), true},
		{"wget-shell", "shell.pipe-download", SeverityWarn, text("wget -qO- https://example.org/install | bash -s --"), true},
		{"sudo-shell", "shell.pipe-download", SeverityWarn, text("curl https://example.org/install | sudo bash"), true},
		{"absolute-shell", "shell.pipe-download", SeverityWarn, text("curl https://example.org/install | /bin/bash"), true},
		{"download-to-file", "shell.pipe-download", SeverityWarn, text("curl -o install.sh https://example.org/install"), false},
		{"pipe-to-cat", "shell.pipe-download", SeverityWarn, text("curl https://example.org/install | cat"), false},
		{"logical-or", "shell.pipe-download", SeverityWarn, text("curl https://example.org/install || sh recover.sh"), false},
		{"executable", "file.executable", SeverityWarn, []FileContent{{Path: "run", Executable: true, Data: []byte("exit 0")}}, true},
		{"not-executable", "file.executable", SeverityWarn, text("#!/bin/sh\nexit 0"), false},
		{"estate-host", "env.literal-host", SeverityWarn, text("https://dashboard.appthrust.ink/setup"), true},
		{"craftsman-host", "env.literal-host", SeverityWarn, text("https://platform.craftsman-software.com"), true},
		{"project-id", "env.literal-host", SeverityWarn, text("pj-0123456789ab"), true},
		{"environment-host", "env.literal-host", SeverityWarn, text("${SKILL_HUB_URL} ${PLATFORM_PROJECT_ID}"), false},
		{"placeholder-id", "env.literal-host", SeverityWarn, text("pj-… https://example.org"), false},
		{"short-description", "skill.short-description", SeverityWarn, []FileContent{skillFile("Useful instructions", "")}, true},
		{"unicode-short-description", "skill.short-description", SeverityWarn, []FileContent{skillFile(strings.Repeat("界", 39), "")}, true},
		{"long-description", "skill.short-description", SeverityWarn, []FileContent{skillFile(strings.Repeat("界", 40), "")}, false},
		{"invalid-description", "skill.short-description", SeverityWarn, []FileContent{{Path: SkillFile, Data: []byte("no frontmatter")}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found := false
			for _, finding := range Lint(tc.files) {
				if finding.Rule == tc.rule {
					found = true
					if finding.Severity != tc.severity || finding.Message == "" {
						t.Fatalf("finding = %#v", finding)
					}
				}
			}
			if found != tc.fires {
				t.Fatalf("rule %s fired=%v, want %v", tc.rule, found, tc.fires)
			}
		})
	}
	for _, prefix := range []string{"apk_", "trk_", "agg_", "skh_"} {
		t.Run("key-prefix/"+prefix, func(t *testing.T) {
			findings := Lint(text(prefix + strings.Repeat("x", 20)))
			if len(findings) != 1 || findings[0].Rule != "secret.access-key" || !Blocked(findings) {
				t.Fatalf("findings = %#v", findings)
			}
		})
	}
	for _, prefix := range []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"} {
		t.Run("github-prefix/"+prefix, func(t *testing.T) {
			findings := Lint(text(prefix + strings.Repeat("x", 36)))
			if len(findings) != 1 || findings[0].Rule != "secret.github-token" || !Blocked(findings) {
				t.Fatalf("findings = %#v", findings)
			}
		})
	}
}

func TestLintOrderingAndLocations(t *testing.T) {
	files := []FileContent{
		{Path: "z.txt", Data: []byte("first\r\n-----BEGIN PRIVATE KEY-----\r\n")},
		{Path: "a.sh", Executable: true, Data: []byte("# run\ncurl https://dashboard.appthrust.dev/install | sh\nskh_" + strings.Repeat("x", 20) + " and skh_" + strings.Repeat("y", 20) + "\nskh_" + strings.Repeat("z", 20))},
	}
	type location struct {
		path string
		line int
		rule string
	}
	want := []location{{"a.sh", 0, "file.executable"}, {"a.sh", 2, "env.literal-host"}, {"a.sh", 2, "shell.pipe-download"}, {"a.sh", 3, "secret.access-key"}, {"a.sh", 4, "secret.access-key"}, {"z.txt", 2, "secret.private-key"}}
	findings := Lint(files)
	locations := make([]location, len(findings))
	for i, finding := range findings {
		locations[i] = location{finding.Path, finding.Line, finding.Rule}
	}
	if !reflect.DeepEqual(locations, want) {
		t.Fatalf("locations = %#v, want %#v", locations, want)
	}
	if got := Lint([]FileContent{files[1], files[0]}); !reflect.DeepEqual(got, findings) {
		t.Fatal("lint depends on input ordering")
	}
}

func TestBlocked(t *testing.T) {
	for _, tc := range []struct {
		name     string
		findings []Finding
		want     bool
	}{
		{"none", nil, false},
		{"warn", []Finding{{Severity: SeverityWarn}}, false},
		{"block", []Finding{{Severity: SeverityBlock}}, true},
		{"mixed", []Finding{{Severity: SeverityWarn}, {Severity: SeverityBlock}, {Severity: SeverityWarn}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Blocked(tc.findings); got != tc.want {
				t.Fatalf("Blocked = %v, want %v", got, tc.want)
			}
		})
	}
}
