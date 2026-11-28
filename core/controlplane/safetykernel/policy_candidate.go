package safetykernel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/cordum/cordum/core/audit"
	"github.com/cordum/cordum/core/infra/config"
	"github.com/prometheus/client_golang/prometheus"
)

var errInvalidPolicyCandidate = errors.New("invalid policy candidate")

var policyCandidateRejectedTotal = prometheus.NewCounter(prometheus.CounterOpts{
	Name: "cordum_safety_policy_candidate_rejected_total",
	Help: "Total distinct policy candidate rejections since the last successful reload",
})

func init() {
	prometheus.MustRegister(policyCandidateRejectedTotal)
}

// ValidatePolicyCandidate checks the complete input and output policy candidate.
// A nil scanner registry skips only scanner and detector reference validation.
func ValidatePolicyCandidate(policy *config.SafetyPolicy, scanners map[string]OutputScanner) error {
	_, inputErr := compileInputRulesChecked(policy, scanners)
	_, outputErr := compileOutputRulesChecked(policy, scanners)
	return errors.Join(inputErr, outputErr)
}

func compileRulePatterns(kind, id string, rawPatterns []string) ([]compiledOutputPattern, error) {
	patterns := make([]compiledOutputPattern, 0, len(rawPatterns))
	var problems []error
	for _, raw := range rawPatterns {
		pat := strings.TrimSpace(raw)
		if pat == "" {
			continue
		}
		if err := validateRegexComplexity(pat); err != nil {
			slog.Warn("safety-kernel: rejecting "+kind+" rule pattern", "rule", id, "pattern", pat, "err", err)
			regexRejectedTotal.Inc()
			problems = append(problems, fmt.Errorf("%s rule %q: pattern %q: %w", kind, id, pat, err))
			continue
		}
		compiled, err := regexp.Compile(pat)
		if err != nil {
			slog.Warn("safety-kernel: skipping "+kind+" rule pattern", "rule", id, "pattern", pat, "err", err)
			problems = append(problems, fmt.Errorf("%s rule %q: pattern %q: %w", kind, id, pat, err))
			continue
		}
		patterns = append(patterns, compiledOutputPattern{raw: pat, re: compiled})
	}
	return patterns, errors.Join(problems...)
}

func validateRuleScanners(kind, id string, names []string, scanners map[string]OutputScanner) error {
	if scanners == nil {
		return nil
	}
	var problems []error
	for _, name := range unknownScannerNames(names, scanners) {
		problems = append(problems, fmt.Errorf("%s rule %q: unknown scanner or detector %q", kind, id, name))
	}
	return errors.Join(problems...)
}

func (s *server) policyReloadError(ctx context.Context, trigger string, err error) error {
	if ctx.Err() != nil {
		return err
	}
	slog.Error("safety-kernel: policy reload failed", "err", err, "trigger", trigger)
	if !errors.Is(err, errInvalidPolicyCandidate) || err.Error() == s.lastCandidateRejection {
		return err
	}
	s.lastCandidateRejection = err.Error()
	policyCandidateRejectedTotal.Inc()
	if s.policyAuditSender != nil {
		s.mu.RLock()
		snapshot := s.snapshot
		s.mu.RUnlock()
		s.policyAuditSender.Send(audit.SIEMEvent{
			Timestamp: time.Now().UTC(), EventType: audit.EventPolicyChange,
			Severity: "warning", Action: "policy.reload", Decision: "rejected",
			PolicyVersion: snapshot, Reason: err.Error(),
		})
	}
	return err
}
