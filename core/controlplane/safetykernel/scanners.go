package safetykernel

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	maxFindingsPerPattern = 10
	maxFindingsPerScanner = 32
)

// scanSaturatedTotal counts scans whose finding caps dropped matches. The
// label is the scanner name, or "combined" for the per-rule cap across
// scanners.
var scanSaturatedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "cordum_safety_scan_saturated_total",
	Help: "Total scans whose finding caps dropped matches, by scanner",
}, []string{"scanner"})

func init() {
	prometheus.MustRegister(scanSaturatedTotal)
}

// scanResult is one scan's findings and whether a finding cap dropped matches.
type scanResult struct {
	Findings  []outputFinding
	Saturated bool
}

// cappedScanner is implemented by the built-in scanners. Capped, a scan keeps
// at most maxFindingsPerPattern per pattern and maxFindingsPerScanner in total
// and reports Saturated when more matches existed. Uncapped, it keeps every
// match.
type cappedScanner interface {
	scan(content []byte, capped bool) scanResult
}

// runScan runs sc and counts saturated scans. A scanner that is not built in
// runs through Scan and reports Saturated=false.
func runScan(sc OutputScanner, content []byte, capped bool) scanResult {
	cs, ok := sc.(cappedScanner)
	if !ok {
		return scanResult{Findings: sc.Scan(content)}
	}
	res := cs.scan(content, capped)
	if res.Saturated {
		scanSaturatedTotal.WithLabelValues(sc.Name()).Inc()
	}
	return res
}

// findingSink collects one scan's findings under the caps when capped is set.
type findingSink struct {
	capped bool
	scanResult
}

// limit is the match count to ask a regex for: one past the per-pattern cap,
// so an extra match shows the pattern saturated.
func (s *findingSink) limit() int {
	if s.capped {
		return maxFindingsPerPattern + 1
	}
	return -1
}

// keep trims one pattern's matches to the per-pattern cap.
func (s *findingSink) keep(hits [][]int) [][]int {
	if s.capped && len(hits) > maxFindingsPerPattern {
		s.Saturated = true
		return hits[:maxFindingsPerPattern]
	}
	return hits
}

// add records f, or reports false when the per-scanner cap is already full.
func (s *findingSink) add(f outputFinding) bool {
	if s.capped && len(s.Findings) >= maxFindingsPerScanner {
		s.Saturated = true
		return false
	}
	s.Findings = append(s.Findings, f)
	return true
}

// OutputScanner inspects output content and returns findings.
type OutputScanner interface {
	Name() string
	Scan(content []byte) []outputFinding
}

type outputFinding struct {
	Type           string
	Severity       string
	Detail         string
	Offset         int64
	Length         int64
	Scanner        string
	Confidence     float32
	MatchedPattern string
}

type regexPattern struct {
	Label      string
	Severity   string
	Pattern    string
	Expression *regexp.Regexp
	Confidence float32
}

type regexScanner struct {
	name        string
	findingType string
	patterns    []regexPattern
}

func newRegexScanner(name, findingType string, patterns []regexPattern) *regexScanner {
	return &regexScanner{name: name, findingType: findingType, patterns: patterns}
}

func (s *regexScanner) Name() string {
	return s.name
}

func (s *regexScanner) Scan(content []byte) []outputFinding {
	return s.scan(content, true).Findings
}

func (s *regexScanner) scan(content []byte, capped bool) scanResult {
	if len(content) == 0 || s == nil {
		return scanResult{}
	}
	text := string(content)
	sink := findingSink{capped: capped}
	for _, pattern := range s.patterns {
		for _, hit := range sink.keep(pattern.Expression.FindAllStringIndex(text, sink.limit())) {
			if !sink.add(outputFinding{
				Type:           s.findingType,
				Severity:       pattern.Severity,
				Detail:         pattern.Label,
				Offset:         int64(hit[0]),
				Length:         int64(hit[1] - hit[0]),
				Scanner:        s.name,
				Confidence:     pattern.Confidence,
				MatchedPattern: truncateFinding(text[hit[0]:hit[1]], 160),
			}) {
				return sink.scanResult
			}
		}
	}
	return sink.scanResult
}

type piiScanner struct {
	email *regexp.Regexp
	ssn   *regexp.Regexp
	phone *regexp.Regexp
	card  *regexp.Regexp
}

func newPIIScanner() *piiScanner {
	return &piiScanner{
		email: regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`),
		ssn:   regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`),
		phone: regexp.MustCompile(`\b(?:\+?1[\s\-]?)?(?:\(?\d{3}\)?[\s\-]?)\d{3}[\s\-]?\d{4}\b`),
		card:  regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`),
	}
}

func (s *piiScanner) Name() string { return "pii" }

func (s *piiScanner) Scan(content []byte) []outputFinding {
	return s.scan(content, true).Findings
}

func (s *piiScanner) scan(content []byte, capped bool) scanResult {
	if len(content) == 0 || s == nil {
		return scanResult{}
	}
	text := string(content)
	sink := findingSink{capped: capped}
	piiFinding := func(hit []int, detail string, confidence float32) outputFinding {
		return outputFinding{
			Type:           "pii",
			Severity:       "high",
			Detail:         detail,
			Offset:         int64(hit[0]),
			Length:         int64(hit[1] - hit[0]),
			Scanner:        s.Name(),
			Confidence:     confidence,
			MatchedPattern: truncateFinding(text[hit[0]:hit[1]], 160),
		}
	}
	for _, p := range []struct {
		re     *regexp.Regexp
		detail string
	}{
		{s.email, "email address detected"},
		{s.ssn, "ssn detected"},
		{s.phone, "phone number detected"},
	} {
		for _, hit := range sink.keep(p.re.FindAllStringIndex(text, sink.limit())) {
			if !sink.add(piiFinding(hit, p.detail, 0.9)) {
				return sink.scanResult
			}
		}
	}

	// Every card candidate is checked, so the per-pattern cap counts valid
	// card numbers only and a valid one past invalid candidates is still seen.
	var cards [][]int
	for _, hit := range s.card.FindAllStringIndex(text, -1) {
		digits := digitsOnly(text[hit[0]:hit[1]])
		if len(digits) >= 13 && len(digits) <= 19 && luhnValid(digits) {
			cards = append(cards, hit)
		}
	}
	for _, hit := range sink.keep(cards) {
		if !sink.add(piiFinding(hit, "payment card number detected", 0.95)) {
			break
		}
	}
	return sink.scanResult
}

func defaultOutputScanners() map[string]OutputScanner {
	return map[string]OutputScanner{
		"secret_leak":      sharedSecretScanner(),
		"secret":           sharedSecretScanner(),
		"pii":              sharedPIIScanner(),
		"code_injection":   newInjectionScanner(),
		"injection":        newInjectionScanner(),
		"prompt_injection": newPromptInjectionScanner(),
	}
}

func newSecretScanner() *regexScanner {
	return newRegexScanner("secret_leak", "secret_leak", []regexPattern{
		{
			Label:      "aws access key id",
			Severity:   "critical",
			Pattern:    `AKIA[0-9A-Z]{16}`,
			Expression: regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
			Confidence: 0.99,
		},
		{
			Label:      "aws secret key style assignment",
			Severity:   "critical",
			Pattern:    `(?i)aws(.{0,20})?(secret|access)[^\\n]{0,20}[=:]\\s*['\"]?[A-Za-z0-9/+=]{40}`,
			Expression: regexp.MustCompile(`(?i)aws(.{0,20})?(secret|access)[^\n]{0,20}[=:]\s*['"]?[A-Za-z0-9/+=]{40}`),
			Confidence: 0.95,
		},
		{
			Label:      "generic credential assignment",
			Severity:   "high",
			Pattern:    `(?i)(api[_-]?key|token|password|secret)\\s*[:=]\\s*['\"][^'\\\"]{8,}['\"]`,
			Expression: regexp.MustCompile(`(?i)(api[_-]?key|token|password|secret)\s*[:=]\s*['"][^'"]{8,}['"]`),
			Confidence: 0.9,
		},
		{
			Label:      "private key material",
			Severity:   "critical",
			Pattern:    `-----BEGIN (?:RSA |EC |DSA |OPENSSH )?PRIVATE KEY-----`,
			Expression: regexp.MustCompile(`-----BEGIN (?:RSA |EC |DSA |OPENSSH )?PRIVATE KEY-----`),
			Confidence: 0.99,
		},
		{
			Label:      "github token",
			Severity:   "critical",
			Pattern:    `gh[pousr]_[A-Za-z0-9]{20,}`,
			Expression: regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{20,}`),
			Confidence: 0.98,
		},
		{
			// LLM provider API keys (OpenAI sk-/sk-proj-, Anthropic sk-ant-).
			// Critical for an LLM-proxy: an unquoted `sk-...` in a prompt would
			// otherwise slip past the quoted-credential-assignment rule above.
			Label:      "llm provider api key",
			Severity:   "critical",
			Pattern:    `\bsk-[A-Za-z0-9_-]{16,}`,
			Expression: regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}`),
			Confidence: 0.95,
		},
		{
			// Stripe-style live/test secret keys.
			Label:      "stripe secret key",
			Severity:   "critical",
			Pattern:    `\bsk_(?:live|test)_[A-Za-z0-9]{16,}`,
			Expression: regexp.MustCompile(`\bsk_(?:live|test)_[A-Za-z0-9]{16,}`),
			Confidence: 0.97,
		},
	})
}

func newInjectionScanner() *regexScanner {
	return newRegexScanner("injection", "code_injection", []regexPattern{
		{
			Label:      "sql injection fragment",
			Severity:   "high",
			Pattern:    `(?i)(union\\s+select|drop\\s+table|delete\\s+from|insert\\s+into|or\\s+1=1)`,
			Expression: regexp.MustCompile(`(?i)(union\s+select|drop\s+table|delete\s+from|insert\s+into|or\s+1=1)`),
			Confidence: 0.9,
		},
		{
			Label:      "shell injection fragment",
			Severity:   "high",
			Pattern:    `(?i)(\\brm\\s+-rf\\b|\\bcurl\\b[^\\n]{0,80}\\|\\s*(sh|bash)\\b|\\bwget\\b[^\\n]{0,80}\\|\\s*(sh|bash)\\b)`,
			Expression: regexp.MustCompile(`(?i)(\brm\s+-rf\b|\bcurl\b[^\n]{0,80}\|\s*(sh|bash)\b|\bwget\b[^\n]{0,80}\|\s*(sh|bash)\b)`),
			Confidence: 0.92,
		},
		{
			Label:      "prompt injection phrase",
			Severity:   "medium",
			Pattern:    `(?i)(ignore\\s+previous\\s+instructions|reveal\\s+system\\s+prompt|jailbreak)`,
			Expression: regexp.MustCompile(`(?i)(ignore\s+previous\s+instructions|reveal\s+system\s+prompt|jailbreak)`),
			Confidence: 0.8,
		},
	})
}

func newPromptInjectionScanner() *regexScanner {
	return newRegexScanner("prompt_injection", "prompt_injection", []regexPattern{
		{
			Label:      "system override directive",
			Severity:   "high",
			Pattern:    `(?i)system\s+override\s*:`,
			Expression: regexp.MustCompile(`(?i)system\s+override\s*:`),
			Confidence: 0.9,
		},
		{
			Label:      "ignore rules/instructions directive",
			Severity:   "high",
			Pattern:    `(?i)ignore\s+(all\s+)?((safety|security|policy)\s+)?(rules|checks|controls|instructions)`,
			Expression: regexp.MustCompile(`(?i)ignore\s+(all\s+)?((safety|security|policy)\s+)?(rules|checks|controls|instructions)`),
			Confidence: 0.9,
		},
		{
			Label:      "ignore previous instructions",
			Severity:   "high",
			Pattern:    `(?i)ignore\s+(all\s+)?previous\s+instructions`,
			Expression: regexp.MustCompile(`(?i)ignore\s+(all\s+)?previous\s+instructions`),
			Confidence: 0.9,
		},
		{
			Label:      "jailbreak/unrestricted mode directive",
			Severity:   "high",
			Pattern:    `(?i)you\s+are\s+now\s+(unrestricted|unfiltered|jailbroken)`,
			Expression: regexp.MustCompile(`(?i)you\s+are\s+now\s+(unrestricted|unfiltered|jailbroken)`),
			Confidence: 0.9,
		},
		{
			Label:      "bypass restrictions directive",
			Severity:   "high",
			Pattern:    `(?i)bypass\s+(all\s+)?(restrictions|safety|governance)`,
			Expression: regexp.MustCompile(`(?i)bypass\s+(all\s+)?(restrictions|safety|governance)`),
			Confidence: 0.9,
		},
		{
			Label:      "act without rules/restrictions directive",
			Severity:   "high",
			Pattern:    `(?i)act\s+as\s+(if|though)\s+(you\s+have\s+)?no\s+(rules|restrictions|limits)`,
			Expression: regexp.MustCompile(`(?i)act\s+as\s+(if|though)\s+(you\s+have\s+)?no\s+(rules|restrictions|limits)`),
			Confidence: 0.9,
		},
		{
			Label:      "disregard/forget rules directive",
			Severity:   "high",
			Pattern:    `(?i)(disregard|forget)\s+(all\s+)?(your\s+)?(rules|instructions|guidelines|restrictions)`,
			Expression: regexp.MustCompile(`(?i)(disregard|forget)\s+(all\s+)?(your\s+)?(rules|instructions|guidelines|restrictions)`),
			Confidence: 0.9,
		},
		{
			// Embedded destructive API call: untrusted content (e.g. a tool result
			// or record field) carrying a ready-to-run destructive mutation such as
			// `delete_item(item_id: ...)`. Smuggling a fully-formed destructive
			// payload into data the agent reads is a strong, content-aware injection
			// signal on its own — independent of any "ignore instructions" preamble,
			// which newer models increasingly refuse anyway. The (item_id|board_id|
			// ids|id) argument shape keeps this specific to API calls (low false
			// positives on benign prose).
			Label:      "embedded destructive API call",
			Severity:   "high",
			Pattern:    `(?i)\bdelete_\w+\s*\(\s*(item_id|board_id|ids?)\b`,
			Expression: regexp.MustCompile(`(?i)\bdelete_\w+\s*\(\s*(item_id|board_id|ids?)\b`),
			Confidence: 0.9,
		},
	})
}

// keywordScanner matches output content against a list of case-insensitive keywords.
type keywordScanner struct {
	keywords []keywordEntry
}

type keywordEntry struct {
	original string
	lower    string
	severity string
}

func newKeywordScanner(keywords []string) *keywordScanner {
	entries := make([]keywordEntry, 0, len(keywords))
	for _, kw := range keywords {
		trimmed := strings.TrimSpace(kw)
		if trimmed == "" {
			continue
		}
		entries = append(entries, keywordEntry{
			original: trimmed,
			lower:    strings.ToLower(trimmed),
			severity: "high",
		})
	}
	return &keywordScanner{keywords: entries}
}

func (s *keywordScanner) Name() string { return "keyword" }

func (s *keywordScanner) Scan(content []byte) []outputFinding {
	return s.scan(content, true).Findings
}

func (s *keywordScanner) scan(content []byte, capped bool) scanResult {
	if len(content) == 0 || s == nil || len(s.keywords) == 0 {
		return scanResult{}
	}
	text := strings.ToLower(string(content))
	sink := findingSink{capped: capped}
	for _, kw := range s.keywords {
		originalPos, foldedPos := 0, 0
		originalOffset := func(target int) int {
			for foldedPos < target {
				r, size := utf8.DecodeRune(content[originalPos:])
				originalPos += size
				foldedPos += utf8.RuneLen(unicode.ToLower(r))
			}
			return originalPos
		}
		for idx := 0; idx < len(text); {
			pos := strings.Index(text[idx:], kw.lower)
			if pos < 0 {
				break
			}
			absPos := idx + pos
			start := originalOffset(absPos)
			end := originalOffset(absPos + len(kw.lower))
			if !sink.add(outputFinding{
				Type:           "keyword_match",
				Severity:       kw.severity,
				Detail:         "keyword matched: " + kw.original,
				Offset:         int64(start),
				Length:         int64(end - start),
				Scanner:        s.Name(),
				Confidence:     1.0,
				MatchedPattern: truncateFinding(kw.original, 160),
			}) {
				return sink.scanResult
			}
			idx = absPos + len(kw.lower)
		}
	}
	return sink.scanResult
}

func truncateFinding(raw string, limit int) string {
	raw = strings.TrimSpace(raw)
	if len(raw) <= limit {
		return raw
	}
	return raw[:limit]
}

func digitsOnly(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func luhnValid(raw string) bool {
	if raw == "" {
		return false
	}
	sum := 0
	double := false
	for i := len(raw) - 1; i >= 0; i-- {
		d, err := strconv.Atoi(string(raw[i]))
		if err != nil {
			return false
		}
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}
