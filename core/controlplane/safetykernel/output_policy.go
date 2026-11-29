package safetykernel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/cordum/cordum/core/infra/config"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"github.com/prometheus/client_golang/prometheus"
	"gopkg.in/yaml.v3"
)

const (
	envOutputScannersPath     = "OUTPUT_SCANNERS_PATH"
	defaultOutputScannersPath = "config/output_scanners.yaml"
	maxOutputScanBytes        = 2 * 1024 * 1024
	outputReadTimeout         = 2 * time.Second
	maxRegexLen               = 256
	maxAlternations           = 5
)

// nestedQuantifierRe matches patterns like (.*)+, (a+)*, (.+){2,} that risk ReDoS.
var nestedQuantifierRe = regexp.MustCompile(`[+*]\)[+*?{]`)

var regexRejectedTotal = prometheus.NewCounter(prometheus.CounterOpts{
	Name: "cordum_safety_regex_rejected_total",
	Help: "Total output-rule regex patterns rejected for complexity",
})

// scannerUnknownTotal counts rule scanner references that did not resolve to a
// registered scanner at compile time. A miss means the rule cannot detect via
// that scanner (scanWithScanners silently skips it), so on a default-deny
// component a single typo turns a deny/quarantine rule into a no-op — this
// metric (plus a compile-time WARN) makes that misconfiguration observable
// instead of silent.
var scannerUnknownTotal = prometheus.NewCounter(prometheus.CounterOpts{
	Name: "cordum_safety_unknown_scanner_total",
	Help: "Total rule scanner references that did not resolve to a registered scanner (misconfiguration; the rule cannot detect via them)",
})

func init() {
	prometheus.MustRegister(regexRejectedTotal)
	prometheus.MustRegister(scannerUnknownTotal)
}

// validateRegexComplexity rejects patterns that are excessively complex.
func validateRegexComplexity(pat string) error {
	if len(pat) > maxRegexLen {
		return fmt.Errorf("pattern length %d exceeds max %d", len(pat), maxRegexLen)
	}
	if nestedQuantifierRe.MatchString(pat) {
		return fmt.Errorf("nested quantifier detected (ReDoS risk)")
	}
	if strings.Count(pat, "|") > maxAlternations {
		return fmt.Errorf("too many alternations (%d, max %d)", strings.Count(pat, "|"), maxAlternations)
	}
	return nil
}

type compiledOutputRule struct {
	id             string
	decision       pb.OutputDecision
	reason         string
	severity       string
	tenants        []string
	topics         []string
	capabilities   []string
	riskTags       []string
	contentTypes   []string
	scanners       []string
	patterns       []compiledOutputPattern
	keywords       []string
	maxOutputBytes int64
	hasError       *bool
}

type compiledOutputPattern struct {
	raw string
	re  *regexp.Regexp
}

// OutputEvaluateRequest captures dereferenced output content and original request context.
type OutputEvaluateRequest struct {
	JobID           string
	Topic           string
	Tenant          string
	Labels          map[string]string
	ResultPtr       string
	ResultRef       *pb.ResourceRef
	ArtifactPtrs    []string
	ErrorMessage    string
	ErrorCode       string
	WorkerID        string
	ExecutionMs     int64
	OutputSizeBytes int64
	ContentHash     string
	WorkflowID      string
	StepID          string
	OutputContent   []byte
	Capabilities    []string
	RiskTags        []string
	PrincipalID     string
	PackID          string
	ContentType     string
	OriginalLabels  map[string]string
}

// OutputEvaluateResponse captures the result of EvaluateOutput().
type OutputEvaluateResponse struct {
	Decision       string
	Reason         string
	RuleID         string
	Findings       []outputFinding
	PolicySnapshot string
}

// EvaluateOutput evaluates output content against loaded output policy rules.
// This is the direct entrypoint (non-gRPC) matching the DoD requirement.
func (s *server) EvaluateOutput(ctx context.Context, req *OutputEvaluateRequest) (*OutputEvaluateResponse, error) {
	resp := &OutputEvaluateResponse{Decision: "allow"}
	if req == nil {
		resp.Reason = "missing request"
		return resp, nil
	}

	// Open the evaluation span BEFORE the snapshot read so policy.duration_ms
	// reflects total evaluation time including the lock-protected snapshot
	// copy. Helper is a no-op when CORDUM_OTEL_ENDPOINT is unset.
	// We thread the returned ctx through downstream calls so any nested
	// spans (e.g. from scanners) parent under this one.
	var rules []compiledOutputRule
	ctx, finish := evaluationSpan(ctx, "output", req.PrincipalID, req.Topic, req.Tenant)
	defer func() { finish(resp.Decision, len(rules)) }()

	s.mu.RLock()
	policy := s.policy
	rules = append([]compiledOutputRule{}, s.outputRules...)
	snapshot := s.snapshot
	scanners := s.scanners
	s.mu.RUnlock()

	resp.PolicySnapshot = snapshot
	contentTruncated, contentErr := s.resolveEvaluateOutputResource(ctx, req)
	if contentErr != nil {
		rejectEvaluateOutputResource(resp)
		return resp, nil
	}
	if !outputPolicyEnabled(policy, rules) {
		return resp, nil
	}

	hasSensitiveScanners := outputRulesUseSensitiveScanners(rules)
	for _, rule := range rules {
		matched, findings := evaluateOutputRule(rule, req, scanners)
		if !matched {
			continue
		}
		// Truncated content with sensitive scanners fails closed: a REDACT
		// decision can only cover the scanned head, not the unscanned tail.
		if contentTruncated && hasSensitiveScanners && outputDecisionWeakerThanQuarantine(rule.decision) {
			findings = append(findings, outputTruncatedFailClosedFinding())
			resp.Decision = "quarantine"
			resp.Reason = outputTruncatedFailClosedReason
			resp.RuleID = rule.id
			resp.Findings = findings
			return resp, nil
		}
		if contentTruncated {
			findings = append(findings, outputTruncatedInfoFinding())
		}
		resp.Decision = outputDecisionString(rule.decision)
		resp.Reason = outputRuleReason(rule, findings)
		if saturatedRedact(rule, findings) {
			resp.Decision = "quarantine"
			resp.Reason = outputScanSaturatedReason
		}
		resp.RuleID = rule.id
		resp.Findings = findings
		return resp, nil
	}
	if contentTruncated && hasSensitiveScanners {
		resp.Decision = "quarantine"
		resp.Reason = outputTruncatedFailClosedReason
		resp.Findings = []outputFinding{outputTruncatedFailClosedFinding()}
		return resp, nil
	}

	return resp, nil
}

func outputDecisionString(d pb.OutputDecision) string {
	switch d {
	case pb.OutputDecision_OUTPUT_DECISION_QUARANTINE:
		return "quarantine"
	case pb.OutputDecision_OUTPUT_DECISION_REDACT:
		return "redact"
	default:
		return "allow"
	}
}

type outputScannersFile struct {
	Version  string                           `yaml:"version"`
	Scanners map[string]outputScannerSpecFile `yaml:"scanners"`
}

type outputScannerSpecFile struct {
	FindingType string                 `yaml:"finding_type"`
	Description string                 `yaml:"description"`
	Patterns    []outputScannerPattern `yaml:"patterns"`
}

type outputScannerPattern struct {
	Name            string  `yaml:"name"`
	Regex           string  `yaml:"regex"`
	Pattern         string  `yaml:"pattern"`
	Severity        string  `yaml:"severity"`
	Confidence      float32 `yaml:"confidence"`
	ContextRequired bool    `yaml:"context_required"`
}

func (s *server) CheckOutput(ctx context.Context, req *pb.OutputCheckRequest) (*pb.OutputCheckResponse, error) {
	resp := &pb.OutputCheckResponse{
		Decision: pb.OutputDecision_OUTPUT_DECISION_ALLOW,
	}
	if req == nil {
		resp.Reason = "missing request"
		return resp, nil
	}

	// gRPC entry point: trace alongside the in-process EvaluateOutput path
	// so production callers (which go through CheckOutput, not
	// EvaluateOutput) also emit spans when CORDUM_OTEL_ENDPOINT is set.
	// Span opens BEFORE the snapshot read so policy.duration_ms covers
	// compute + read. Returned ctx threads through downstream calls so
	// any nested spans parent under this one.
	var rules []compiledOutputRule
	ctx, finish := evaluationSpan(ctx, "output", req.PrincipalId, req.Topic, req.Tenant)
	defer func() { finish(outputDecisionString(resp.Decision), len(rules)) }()

	s.mu.RLock()
	policy := s.policy
	rules = append([]compiledOutputRule{}, s.outputRules...)
	snapshot := s.snapshot
	scanners := s.scanners
	s.mu.RUnlock()

	resp.PolicySnapshot = snapshot
	content, contentTruncated, contentErr := s.contentForScan(ctx, req)
	if contentErr != nil {
		resp.Decision = pb.OutputDecision_OUTPUT_DECISION_QUARANTINE
		resp.Reason = "output resource rejected"
		resp.Findings = toProtoOutputFindings([]outputFinding{{
			Type:     "resource_rejected",
			Severity: "critical",
			Detail:   "output resource rejected",
			Scanner:  "resource_resolver",
		}})
		return resp, nil
	}
	if !outputPolicyEnabled(policy, rules) {
		return resp, nil
	}
	evalReq := outputEvaluateRequestFromProto(req, content)
	hasSensitiveScanners := outputRulesUseSensitiveScanners(rules)
	for _, rule := range rules {
		matched, findings := evaluateOutputRule(rule, evalReq, scanners)
		if !matched {
			continue
		}
		// Truncated content with sensitive scanners fails closed: a REDACT
		// decision can only cover the scanned head, not the unscanned tail.
		if contentTruncated && hasSensitiveScanners && outputDecisionWeakerThanQuarantine(rule.decision) {
			findings = append(findings, outputTruncatedFailClosedFinding())
			resp.Decision = pb.OutputDecision_OUTPUT_DECISION_QUARANTINE
			resp.Reason = outputTruncatedFailClosedReason
			resp.RuleId = rule.id
			resp.Findings = toProtoOutputFindings(findings)
			return resp, nil
		}
		if contentTruncated {
			findings = append(findings, outputTruncatedInfoFinding())
		}
		resp.Decision = rule.decision
		resp.Reason = outputRuleReason(rule, findings)
		if saturatedRedact(rule, findings) {
			resp.Decision = pb.OutputDecision_OUTPUT_DECISION_QUARANTINE
			resp.Reason = outputScanSaturatedReason
		}
		resp.RuleId = rule.id
		resp.Findings = toProtoOutputFindings(findings)
		return resp, nil
	}
	if contentTruncated && hasSensitiveScanners {
		resp.Decision = pb.OutputDecision_OUTPUT_DECISION_QUARANTINE
		resp.Reason = outputTruncatedFailClosedReason
		resp.Findings = toProtoOutputFindings([]outputFinding{outputTruncatedFailClosedFinding()})
		return resp, nil
	}

	return resp, nil
}

func outputPolicyEnabled(policy *config.SafetyPolicy, rules []compiledOutputRule) bool {
	if policy == nil || len(rules) == 0 {
		return false
	}
	if policy.OutputPolicy.Enabled {
		return true
	}
	// Backward compatibility: if output_rules exist but output_policy block is absent,
	// keep legacy enabled behavior.
	return strings.TrimSpace(policy.OutputPolicy.FailMode) == ""
}

const outputTruncatedFailClosedReason = "content truncated; escalating to quarantine for sensitive output scanners"

func outputTruncatedInfoFinding() outputFinding {
	return outputFinding{
		Type:     "content_truncated",
		Severity: "info",
		Detail:   fmt.Sprintf("content exceeded max regex input size (%d bytes), truncated", maxOutputScanBytes),
		Scanner:  "size_check",
	}
}

func outputTruncatedFailClosedFinding() outputFinding {
	return outputFinding{
		Type:     "content_truncated",
		Severity: "high",
		Detail:   "content exceeded max scan size (2 MiB); unscanned tail may contain secrets — failing closed",
		Scanner:  "size_check",
	}
}

const (
	scanSaturatedType         = "scan_saturated"
	outputScanSaturatedReason = "finding limit reached; escalating redact to quarantine"
)

// scanSaturatedFinding marks a scan whose finding caps dropped matches, so the
// findings do not cover every match in the content.
func scanSaturatedFinding() outputFinding {
	return outputFinding{
		Type:     scanSaturatedType,
		Severity: "high",
		Detail:   "finding limit reached; matches past the limit were not recorded - failing closed",
		Scanner:  "finding_limit",
	}
}

// withSaturation returns res's findings, plus one scan_saturated finding when
// res is saturated.
func withSaturation(res scanResult) []outputFinding {
	if !res.Saturated {
		return res.Findings
	}
	return append(res.Findings, scanSaturatedFinding())
}

// saturatedRedact reports whether a REDACT rule matched on incomplete
// findings: masking only the recorded spans would release the rest.
func saturatedRedact(rule compiledOutputRule, findings []outputFinding) bool {
	if rule.decision != pb.OutputDecision_OUTPUT_DECISION_REDACT {
		return false
	}
	for _, f := range findings {
		if f.Type == scanSaturatedType {
			return true
		}
	}
	return false
}

// scanKeywords runs a capped keyword scan and marks saturation.
func scanKeywords(keywords []string, content []byte) []outputFinding {
	return withSaturation(runScan(newKeywordScanner(keywords), content, true))
}

func outputRulesUseSensitiveScanners(rules []compiledOutputRule) bool {
	for _, rule := range rules {
		if outputRuleUsesSensitiveScanner(rule) {
			return true
		}
	}
	return false
}

func outputRuleUsesSensitiveScanner(rule compiledOutputRule) bool {
	for _, scanner := range rule.scanners {
		if isSensitiveOutputScanner(scanner) {
			return true
		}
	}
	return false
}

func isSensitiveOutputScanner(scanner string) bool {
	switch normalizeScannerName(scanner) {
	case "secret", "pii", "injection", "prompt_injection":
		return true
	default:
		return false
	}
}

func outputDecisionWeakerThanQuarantine(decision pb.OutputDecision) bool {
	return decision != pb.OutputDecision_OUTPUT_DECISION_QUARANTINE
}

func outputRuleReason(rule compiledOutputRule, findings []outputFinding) string {
	if reason := strings.TrimSpace(rule.reason); reason != "" {
		return reason
	}
	if len(findings) > 0 {
		return findings[0].Detail
	}
	switch rule.decision {
	case pb.OutputDecision_OUTPUT_DECISION_QUARANTINE:
		return "output quarantined by policy"
	case pb.OutputDecision_OUTPUT_DECISION_REDACT:
		return "output requires redaction by policy"
	default:
		return "output allowed by policy"
	}
}

func evaluateOutputRule(rule compiledOutputRule, req *OutputEvaluateRequest, scanners map[string]OutputScanner) (bool, []outputFinding) {
	if req == nil {
		return false, nil
	}
	if len(rule.tenants) > 0 && !containsAnyFold([]string{req.Tenant}, rule.tenants) {
		return false, nil
	}
	if len(rule.topics) > 0 && !matchAny(rule.topics, req.Topic) {
		return false, nil
	}
	if len(rule.capabilities) > 0 && !containsAnyFold(req.Capabilities, rule.capabilities) {
		return false, nil
	}
	if len(rule.riskTags) > 0 && !containsAnyFold(req.RiskTags, rule.riskTags) {
		return false, nil
	}
	if len(rule.contentTypes) > 0 && !containsAnyFold([]string{req.ContentType}, rule.contentTypes) {
		return false, nil
	}
	if rule.hasError != nil {
		hasError := strings.TrimSpace(req.ErrorMessage) != "" || strings.TrimSpace(req.ErrorCode) != ""
		if hasError != *rule.hasError {
			return false, nil
		}
	}
	if rule.maxOutputBytes > 0 {
		size := req.OutputSizeBytes
		if size <= 0 {
			size = int64(len(req.OutputContent))
		}
		if size <= rule.maxOutputBytes {
			return false, nil
		}
	}

	findings := make([]outputFinding, 0, 8)

	if len(rule.patterns) > 0 {
		if len(req.OutputContent) == 0 {
			return false, nil
		}
		patternFindings := scanWithContentPatterns(req.OutputContent, rule)
		if len(patternFindings) == 0 {
			return false, nil
		}
		findings = append(findings, patternFindings...)
	}

	if len(rule.keywords) > 0 {
		if len(req.OutputContent) == 0 {
			return false, nil
		}
		kwFindings := scanKeywords(rule.keywords, req.OutputContent)
		if len(kwFindings) == 0 {
			return false, nil
		}
		findings = append(findings, kwFindings...)
	}

	if len(rule.scanners) > 0 {
		if len(req.OutputContent) == 0 {
			return false, nil
		}
		scannerFindings := scanWithScanners(req.OutputContent, rule.scanners, scanners)
		if len(scannerFindings) == 0 {
			return false, nil
		}
		findings = append(findings, scannerFindings...)
	}

	return true, findings
}

func outputEvaluateRequestFromProto(req *pb.OutputCheckRequest, content []byte) *OutputEvaluateRequest {
	if req == nil {
		return &OutputEvaluateRequest{}
	}
	out := &OutputEvaluateRequest{
		JobID:           strings.TrimSpace(req.GetJobId()),
		Topic:           strings.TrimSpace(req.GetTopic()),
		Tenant:          strings.TrimSpace(req.GetTenant()),
		Labels:          req.GetLabels(),
		ResultPtr:       strings.TrimSpace(req.GetResultPtr()),
		ArtifactPtrs:    append([]string{}, req.GetArtifactPtrs()...),
		ErrorMessage:    strings.TrimSpace(req.GetErrorMessage()),
		ErrorCode:       strings.TrimSpace(req.GetErrorCode()),
		WorkerID:        strings.TrimSpace(req.GetWorkerId()),
		ExecutionMs:     req.GetExecutionMs(),
		OutputSizeBytes: req.GetOutputSizeBytes(),
		ContentHash:     strings.TrimSpace(req.GetContentHash()),
		WorkflowID:      strings.TrimSpace(req.GetWorkflowId()),
		StepID:          strings.TrimSpace(req.GetStepId()),
		OutputContent:   append([]byte{}, content...),
		Capabilities:    append([]string{}, req.GetCapabilities()...),
		RiskTags:        append([]string{}, req.GetRiskTags()...),
		PrincipalID:     strings.TrimSpace(req.GetPrincipalId()),
		PackID:          strings.TrimSpace(req.GetPackId()),
		ContentType:     strings.TrimSpace(req.GetContentType()),
		OriginalLabels:  req.GetOriginalLabels(),
	}
	if out.OutputSizeBytes <= 0 {
		out.OutputSizeBytes = int64(len(out.OutputContent))
	}
	return out
}

func truncateOutputContent(content []byte) ([]byte, bool) {
	if len(content) <= maxOutputScanBytes {
		return content, false
	}
	return content[:maxOutputScanBytes], true
}

const regexEvalTimeout = 100 * time.Millisecond

// runRegexWithTimeout runs a regex match with a timeout. Returns nil if timed out.
func runRegexWithTimeout(re *regexp.Regexp, text string, n int) [][]int {
	type result struct {
		hits [][]int
	}
	ch := make(chan result, 1)
	go func() {
		ch <- result{hits: re.FindAllStringIndex(text, n)}
	}()
	select {
	case r := <-ch:
		return r.hits
	case <-time.After(regexEvalTimeout):
		return nil
	}
}

func scanWithContentPatterns(content []byte, rule compiledOutputRule) []outputFinding {
	if len(content) == 0 {
		return nil
	}
	text := string(content)
	sink := findingSink{capped: true}
patterns:
	for _, pattern := range rule.patterns {
		hits := runRegexWithTimeout(pattern.re, text, sink.limit())
		if hits == nil {
			// FAIL-CLOSED: regex timeout is a potential ReDoS attack.
			// Generate a finding so the output is quarantined, not allowed.
			slog.Error("safety-kernel: regex timeout (fail-closed)", "rule", rule.id, "pattern", pattern.raw)
			sink.Findings = append(sink.Findings, outputFinding{
				Type:     "regex_timeout",
				Severity: "high",
				Detail:   "regex pattern timed out - possible ReDoS, output quarantined for safety",
				Scanner:  rule.id,
			})
			continue
		}
		for _, hit := range sink.keep(hits) {
			if !sink.add(outputFinding{
				Type:           "pattern_match",
				Severity:       normalizeSeverity(rule.severity),
				Detail:         "content pattern matched",
				Offset:         int64(hit[0]),
				Length:         int64(hit[1] - hit[0]),
				Scanner:        "content_pattern",
				Confidence:     0.9,
				MatchedPattern: truncateFinding(text[hit[0]:hit[1]], 160),
			}) {
				break patterns
			}
		}
	}
	if sink.Saturated {
		scanSaturatedTotal.WithLabelValues("content_pattern").Inc()
	}
	return withSaturation(sink.scanResult)
}

func scanWithScanners(content []byte, names []string, scanners map[string]OutputScanner) []outputFinding {
	if len(content) == 0 || len(names) == 0 || len(scanners) == 0 {
		return nil
	}
	var res scanResult
	for _, name := range names {
		scanner, ok := scanners[normalizeScannerName(name)]
		if !ok || scanner == nil {
			continue
		}
		one := runScan(scanner, content, true)
		res.Findings = append(res.Findings, one.Findings...)
		res.Saturated = res.Saturated || one.Saturated
		if len(res.Findings) > maxFindingsPerScanner {
			res.Findings = res.Findings[:maxFindingsPerScanner]
			res.Saturated = true
			scanSaturatedTotal.WithLabelValues("combined").Inc()
			break
		}
	}
	return withSaturation(res)
}

func toProtoOutputFindings(findings []outputFinding) []*pb.OutputFinding {
	if len(findings) == 0 {
		return nil
	}
	out := make([]*pb.OutputFinding, 0, len(findings))
	for _, finding := range findings {
		out = append(out, &pb.OutputFinding{
			Type:           finding.Type,
			Severity:       finding.Severity,
			Detail:         finding.Detail,
			Offset:         finding.Offset,
			Length:         finding.Length,
			Scanner:        finding.Scanner,
			Confidence:     finding.Confidence,
			MatchedPattern: finding.MatchedPattern,
		})
	}
	return out
}

func compileOutputRules(policy *config.SafetyPolicy, registry map[string]OutputScanner) []compiledOutputRule {
	rules, _ := compileOutputRulesChecked(policy, registry)
	for _, rule := range rules {
		warnUnknownScanners(rule.id, rule.scanners, registry)
	}
	return rules
}

func compileOutputRulesChecked(policy *config.SafetyPolicy, registry map[string]OutputScanner) ([]compiledOutputRule, error) {
	if policy == nil || len(policy.OutputRules) == 0 {
		return nil, nil
	}
	var problems []error
	out := make([]compiledOutputRule, 0, len(policy.OutputRules))
	for _, rule := range policy.OutputRules {
		if rule.Enabled != nil && !*rule.Enabled {
			continue
		}
		decision, ok := parseOutputDecision(rule.Decision)
		if !ok {
			slog.Warn("safety-kernel: skipping output rule, invalid decision", "rule", rule.ID, "decision", rule.Decision)
			problems = append(problems, fmt.Errorf("output rule %q: invalid decision %q", rule.ID, rule.Decision))
		}

		maxBytes := rule.Match.MaxOutputBytes
		if rule.Match.OutputSizeGt > maxBytes {
			maxBytes = rule.Match.OutputSizeGt
		}

		patterns, patternErr := compileRulePatterns("output", rule.ID, rule.Match.ContentPatterns)
		problems = append(problems, patternErr)
		scanners := mergeScannerLists(rule.Match.Scanners, rule.Match.Detectors)
		problems = append(problems, validateRuleScanners("output", rule.ID, scanners, registry))
		if !ok || (len(rule.Match.ContentPatterns) > 0 && len(patterns) == 0) {
			continue
		}

		out = append(out, compiledOutputRule{
			id:             strings.TrimSpace(rule.ID),
			decision:       decision,
			reason:         strings.TrimSpace(rule.Reason),
			severity:       normalizeSeverity(rule.Severity),
			tenants:        normalizeList(rule.Match.Tenants),
			topics:         normalizeList(rule.Match.Topics),
			capabilities:   normalizeList(rule.Match.Capabilities),
			riskTags:       normalizeList(rule.Match.RiskTags),
			contentTypes:   normalizeList(rule.Match.ContentTypes),
			scanners:       scanners,
			patterns:       patterns,
			keywords:       normalizeList(rule.Match.Keywords),
			maxOutputBytes: maxBytes,
			hasError:       rule.Match.HasError,
		})
	}
	return out, errors.Join(problems...)
}

func parseOutputDecision(raw string) (pb.OutputDecision, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "allow":
		return pb.OutputDecision_OUTPUT_DECISION_ALLOW, true
	case "quarantine", "deny":
		return pb.OutputDecision_OUTPUT_DECISION_QUARANTINE, true
	case "redact":
		return pb.OutputDecision_OUTPUT_DECISION_REDACT, true
	default:
		return pb.OutputDecision_OUTPUT_DECISION_ALLOW, false
	}
}

func normalizeSeverity(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "critical", "high", "medium", "low":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "high"
	}
}

func normalizeList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func mergeScannerLists(primary, secondary []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(primary)+len(secondary))
	add := func(values []string) {
		for _, value := range values {
			name := normalizeScannerName(value)
			if name == "" {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			out = append(out, name)
		}
	}
	add(primary)
	add(secondary)
	return out
}

func normalizeScannerName(raw string) string {
	name := strings.ToLower(strings.TrimSpace(raw))
	switch name {
	case "secret_leak":
		return "secret"
	case "code_injection":
		return "injection"
	default:
		return name
	}
}

// unknownScannerNames returns the normalized scanner names in `names` that do
// not resolve to a registered scanner. Used at compile time so a rule that
// references a misspelled or unloaded scanner — which scanWithScanners would
// silently skip, inerting the whole detection rule — is surfaced loudly rather
// than failing open silently on a default-deny component.
func unknownScannerNames(names []string, scanners map[string]OutputScanner) []string {
	if len(names) == 0 {
		return nil
	}
	var unknown []string
	for _, name := range names {
		n := normalizeScannerName(name)
		if n == "" {
			continue
		}
		// An empty/unwired registry must report every requested name as unknown
		// (not nil): otherwise a load path that ends with no scanners silently
		// disables every scanner-backed rule AND suppresses the WARN/metric this
		// surfacing exists to provide. A registered-but-nil scanner is likewise
		// treated as unknown.
		if scanner, ok := scanners[n]; !ok || scanner == nil {
			unknown = append(unknown, n)
		}
	}
	return unknown
}

// knownScannerNames returns the sorted set of registered scanner names, surfaced
// in the compile-time WARN so an operator who mistypes a name can see the valid
// set.
func knownScannerNames(scanners map[string]OutputScanner) []string {
	if len(scanners) == 0 {
		return nil
	}
	out := make([]string, 0, len(scanners))
	for name := range scanners {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// warnUnknownScanners surfaces (WARN + metric) any scanner names on a rule that
// did not resolve to a registered scanner. It is intentionally observability
// ONLY and does NOT drop the names from the rule: pruning a rule's only scanner
// to an empty list would flip it from inert into a metadata-only match-all
// (over-block) in evaluate{Input,Output}Rule. On a default-deny component the
// lenient compiler preserves the rule; candidate validation separately rejects
// the whole policy before activation when a scanner reference is unknown.
func warnUnknownScanners(ruleID string, names []string, scanners map[string]OutputScanner) {
	unknown := unknownScannerNames(names, scanners)
	if len(unknown) == 0 {
		return
	}
	scannerUnknownTotal.Add(float64(len(unknown)))
	slog.Warn("safety-kernel: rule references unknown scanner(s); detection via them will NOT run — fix the scanner name",
		"rule", ruleID, "unknown", unknown, "known", knownScannerNames(scanners))
}

func containsAnyFold(values, required []string) bool {
	if len(values) == 0 || len(required) == 0 {
		return false
	}
	for _, value := range values {
		for _, req := range required {
			if strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(req)) {
				return true
			}
		}
	}
	return false
}

func loadOutputScanners() map[string]OutputScanner {
	scanners, _ := loadOutputScannersWithDigest()
	return scanners
}

func loadOutputScannersWithDigest() (map[string]OutputScanner, string) {
	scanners := cloneScanners(defaultOutputScanners())

	path := strings.TrimSpace(os.Getenv(envOutputScannersPath))
	if path == "" {
		path = defaultOutputScannersPath
	}
	data, err := os.ReadFile(path) // #nosec G304,G703 -- scanner path is operator-configurable.
	if err != nil {
		if os.IsNotExist(err) {
			return scanners, ""
		}
		slog.Warn("safety-kernel: scanner config read failed", "err", err)
		return scanners, ""
	}

	var cfg outputScannersFile
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		slog.Warn("safety-kernel: scanner config parse failed", "err", err)
		return scanners, ""
	}
	return compileOutputScanners(cfg.Scanners, scanners)
}

func compileOutputScanners(specs map[string]outputScannerSpecFile, defaults map[string]OutputScanner) (map[string]OutputScanner, string) {
	scanners := cloneScanners(defaults)
	effective := make(map[string]outputScannerSpecFile)
	names := make([]string, 0, len(specs))
	for name := range specs {
		names = append(names, name)
	}
	// The last successfully compiled raw name in lexical order wins for each
	// normalized key. Hash only those winners, just as they are installed.
	sort.Strings(names)
	for _, name := range names {
		spec := specs[name]
		scanner := compileScannerSpec(name, spec)
		if scanner == nil {
			continue
		}
		normalized := normalizeScannerName(name)
		effective[normalized] = spec
		scanners[normalized] = scanner
		switch normalized {
		case "secret":
			scanners["secret_leak"] = scanner
		case "injection":
			scanners["code_injection"] = scanner
		}
	}
	if len(effective) == 0 {
		return defaults, ""
	}
	encoded, err := json.Marshal(effective)
	if err != nil {
		slog.Warn("safety-kernel: scanner config identity failed", "err", err)
		return defaults, ""
	}
	digest := sha256.Sum256(encoded)
	slog.Info("safety-kernel: loaded scanner config", "count", len(effective))
	return scanners, hex.EncodeToString(digest[:])
}

func compileScannerSpec(name string, spec outputScannerSpecFile) OutputScanner {
	normalizedName := normalizeScannerName(name)
	if normalizedName == "" {
		return nil
	}
	findingType := strings.TrimSpace(spec.FindingType)
	if findingType == "" {
		switch normalizedName {
		case "secret":
			findingType = "secret_leak"
		case "injection":
			findingType = "code_injection"
		default:
			findingType = normalizedName
		}
	}

	patterns := make([]regexPattern, 0, len(spec.Patterns))
	for _, pattern := range spec.Patterns {
		raw := strings.TrimSpace(pattern.Regex)
		if raw == "" {
			raw = strings.TrimSpace(pattern.Pattern)
		}
		if raw == "" {
			continue
		}
		re, err := regexp.Compile(raw)
		if err != nil {
			slog.Warn("safety-kernel: invalid scanner pattern", "scanner", normalizedName, "pattern", pattern.Name, "err", err)
			continue
		}
		confidence := pattern.Confidence
		if confidence <= 0 {
			confidence = 0.9
		}
		label := strings.TrimSpace(pattern.Name)
		if label == "" {
			label = "pattern match"
		}
		patterns = append(patterns, regexPattern{
			Label:      label,
			Severity:   normalizeSeverity(pattern.Severity),
			Pattern:    raw,
			Expression: re,
			Confidence: confidence,
		})
	}
	if len(patterns) == 0 {
		return nil
	}
	return newRegexScanner(normalizedName, findingType, patterns)
}

func cloneScanners(in map[string]OutputScanner) map[string]OutputScanner {
	if len(in) == 0 {
		return map[string]OutputScanner{}
	}
	out := make(map[string]OutputScanner, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}
