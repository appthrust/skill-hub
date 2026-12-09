package domain

import (
	"bytes"
	"regexp"
	"unicode/utf8"
)

type lintRule func([]FileContent) []Finding

// Rules report only locations and generic messages, never matched credentials.
// Each rule is pure; adding one does not change the publication pipeline.
var lintRules = []lintRule{
	matchingRule("secret.private-key", SeverityBlock, "PEM private key material", `-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----`),
	matchingRule("secret.access-key", SeverityBlock, "Access Key credential shape", `\b(?:apk|trk|agg|skh)_[A-Za-z0-9_-]{20,}`),
	lintAWS,
	matchingRule("secret.github-token", SeverityBlock, "GitHub token credential shape", `\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`),
	lintBinary,
	matchingRule("shell.pipe-download", SeverityWarn, "Download is piped into a shell", `\b(?:curl|wget)\b[^\r\n|]*\|[ \t]*(?:(?:sudo|env)[ \t]+)?(?:/(?:usr/)?bin/)?(?:bash|sh|zsh|dash|ksh)\b`),
	lintExecutable,
	matchingRule("env.literal-host", SeverityWarn, "Literal estate hostname or project ID; prefer an environment value", `(?i)\b(?:(?:[a-z0-9-]+\.)*(?:appthrust\.(?:dev|ink|com)|craftsman-software\.com)\b|pj-[a-z0-9]{8,}\b)`),
	lintDescription,
}

func matchingRule(id, severity, message, pattern string) lintRule {
	re := regexp.MustCompile(pattern)
	return func(files []FileContent) []Finding {
		return matchingFindings(files, re, id, severity, message)
	}
}

func matchingFindings(files []FileContent, re *regexp.Regexp, id, severity, message string) []Finding {
	var findings []Finding
	for _, file := range files {
		line := 0
		for text := range bytes.SplitSeq(file.Data, []byte{'\n'}) {
			line++
			if re.Match(text) {
				findings = append(findings, Finding{Rule: id, Severity: severity, Path: file.Path, Line: line, Message: message})
			}
		}
	}
	return findings
}

var (
	awsID     = regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`)
	awsSecret = regexp.MustCompile(`(?i)\b(?:aws[_-]?)?secret[_-]?(?:access[_-]?)?key["']?[ \t]*[:=][ \t]*["']?[A-Za-z0-9/+=]{40}(?:[^A-Za-z0-9/+=]|$)`)
)

func lintAWS(files []FileContent) []Finding {
	// Credentials may be split across files. A documented ID alone is not a
	// credential pair; require a labelled, 40-character secret in this tree.
	for _, file := range files {
		if awsSecret.Match(file.Data) {
			return matchingFindings(files, awsID, "secret.aws", SeverityBlock, "AWS access key ID with a secret in the tree")
		}
	}
	return nil
}

func lintBinary(files []FileContent) []Finding {
	var findings []Finding
	for _, file := range files {
		if (!utf8.Valid(file.Data) || bytes.IndexByte(file.Data, 0) >= 0) && !allowedImage(file.Data) {
			findings = append(findings, Finding{Rule: "binary.unsupported", Severity: SeverityBlock, Path: file.Path, Message: "Binary file is not PNG, JPEG or WebP"})
		}
	}
	return findings
}

func allowedImage(data []byte) bool {
	return bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) ||
		bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) ||
		len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP"))
}

func lintExecutable(files []FileContent) []Finding {
	var findings []Finding
	for _, file := range files {
		if file.Executable {
			findings = append(findings, Finding{Rule: "file.executable", Severity: SeverityWarn, Path: file.Path, Message: "File is executable"})
		}
	}
	return findings
}

func lintDescription(files []FileContent) []Finding {
	for _, file := range files {
		if file.Path != SkillFile {
			continue
		}
		fm, err := ParseFrontmatter(file.Data)
		if err == nil && utf8.RuneCountInString(fm.Description) < 40 {
			return []Finding{{Rule: "skill.short-description", Severity: SeverityWarn, Path: file.Path, Message: "Description is shorter than 40 characters"}}
		}
	}
	return nil
}
