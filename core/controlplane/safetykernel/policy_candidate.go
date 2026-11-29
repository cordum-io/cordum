package safetykernel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/cordum/cordum/core/audit"
	"github.com/cordum/cordum/core/infra/config"
	"github.com/prometheus/client_golang/prometheus"
	jsonschema "github.com/santhosh-tekuri/jsonschema/v5"
)

var errInvalidPolicyCandidate = errors.New("invalid policy candidate")

var schemaPropertyNames = regexp.MustCompile(`'(?:\\.|[^'\\])*'`)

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

func stablePolicyParseError(err error) error {
	var validation *jsonschema.ValidationError
	if !errors.As(err, &validation) {
		return err
	}
	// Error() selects the first leaf, but schema property traversal is unordered.
	// Retain every diagnostic in stable order so unchanged candidates deduplicate.
	var messages []string
	causes := []*jsonschema.ValidationError{validation}
	for i := 0; i < len(causes); i++ {
		cause := causes[i]
		if len(cause.Causes) == 0 {
			detail := *cause
			// jsonschema also renders unknown property names from a map.
			if strings.HasSuffix(detail.KeywordLocation, "/additionalProperties") {
				names := schemaPropertyNames.FindAllString(detail.Message, -1)
				sort.Strings(names)
				detail.Message = "additionalProperties " + strings.Join(names, ", ") + " not allowed"
			}
			messages = append(messages, detail.Error())
		} else {
			causes = append(causes, cause.Causes...)
		}
	}
	sort.Strings(messages)
	return errors.New(strings.Join(messages, "\n"))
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
