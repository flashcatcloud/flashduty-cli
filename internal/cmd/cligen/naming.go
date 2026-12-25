package main

// tokens, pascal and serviceName are copied from go-flashduty's
// internal/cmd/gen/naming.go so the CLI generator derives the SAME service
// type names the SDK generator did. Method names come from the SDK's method
// lock (see loadServices).

import (
	"strings"
)

// initialisms are tokens forced to a canonical capitalization in Go identifiers.
var initialisms = map[string]string{
	"id": "ID", "ids": "IDs", "api": "API", "url": "URL", "uri": "URI",
	"http": "HTTP", "https": "HTTPS", "json": "JSON", "html": "HTML",
	"sls": "SLS", "csv": "CSV", "sms": "SMS", "md5": "MD5", "sha": "SHA",
	"ip": "IP", "ai": "AI", "db": "DB", "os": "OS", "rum": "RUM", "mfa": "MFA",
	"sso": "SSO", "saml": "SAML", "oidc": "OIDC", "ldap": "LDAP", "ts": "TS",
	"ack": "Ack", "ok": "OK", "ttl": "TTL", "cpu": "CPU", "qps": "QPS",
	"sla": "SLA", "mttr": "MTTR", "utc": "UTC", "tz": "TZ", "ui": "UI",
	"o11y": "O11y", "slo": "SLO", "slos": "SLOs", "sql": "SQL", "k8s": "K8s", "promql": "PromQL", "red": "RED",
}

// tokens splits an identifier (kebab, snake, or camelCase) into lowercase words.
func tokens(s string) []string {
	var out []string
	for _, part := range splitNonAlnum(s) {
		out = append(out, splitCamel(part)...)
	}
	return out
}

func splitNonAlnum(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		//nolint:staticcheck // QF1001: keep the explicit !(isAlnum) form; De Morgan rewrite is less readable (matches go-flashduty .golangci.yml).
		return !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'))
	})
}

func splitCamel(s string) []string {
	runes := []rune(s)
	n := len(runes)
	if n == 0 {
		return nil
	}
	isUpper := func(r rune) bool { return r >= 'A' && r <= 'Z' }
	isLower := func(r rune) bool { return r >= 'a' && r <= 'z' }

	var words []string
	start := 0
	for i := 1; i < n; i++ {
		prev, cur := runes[i-1], runes[i]
		boundary := false
		switch {
		case isLower(prev) && isUpper(cur):
			boundary = true
		case isUpper(prev) && isUpper(cur) && i+1 < n && isLower(runes[i+1]) && !isPluralS(runes, i+1):
			boundary = true
		}
		if boundary {
			words = append(words, strings.ToLower(string(runes[start:i])))
			start = i
		}
	}
	words = append(words, strings.ToLower(string(runes[start:])))
	return words
}

// isPluralS reports whether runes[j] is a lone plural "s" closing an uppercase
// run: it ends the word or is followed by an uppercase letter.
func isPluralS(runes []rune, j int) bool {
	return runes[j] == 's' && (j+1 == len(runes) || (runes[j+1] >= 'A' && runes[j+1] <= 'Z'))
}

func pascalToken(w string) string {
	if v, ok := initialisms[strings.ToLower(w)]; ok {
		return v
	}
	return strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
}

func pascal(toks []string) string {
	var b strings.Builder
	for _, t := range toks {
		b.WriteString(pascalToken(t))
	}
	return b.String()
}

// serviceName derives a service type prefix from a two-level tag's last segment.
func serviceName(tag string) string {
	// Monitors and RUM both tag "Dashboards"; this mirrors the SDK's service name.
	if tag == "RUM/Dashboards" {
		return "RumDashboards"
	}
	if strings.HasPrefix(tag, "Observability/") {
		return "O11y" + pascal(tokens(strings.TrimPrefix(tag, "Observability/")))
	}
	seg := tag
	if i := strings.LastIndex(tag, "/"); i >= 0 {
		seg = tag[i+1:]
	}
	return pascal(tokens(seg))
}

// kebab converts an identifier to kebab-case (lower words joined by '-'), used
// for CLI verb/flag names derived from wire names and path segments.
func kebab(s string) string {
	return strings.Join(tokens(s), "-")
}
