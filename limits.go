package river

import (
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river/riverdriver"
)

const LimitMetadataKeyDefault = "limit_key"

// LimitScope configures whether a LimitRule applies across all queues or only
// within the queue currently claiming jobs.
type LimitScope string

const (
	LimitScopeGlobal LimitScope = "global"
	LimitScopeQueue  LimitScope = "queue"
)

// LimitRule configures an experimental claim-time limit for jobs whose
// metadata contains the configured LimitMetadataKey with the same value as Key.
//
// MaxRunning limits concurrent running jobs for the key. MaxStartsPerPeriod
// limits how many jobs with the key may be started within Period. Zero means
// the corresponding dimension is unlimited.
type LimitRule struct {
	Key                string
	Scope              LimitScope
	MaxRunning         int
	MaxStartsPerPeriod int
	Period             time.Duration
}

func (r LimitRule) validate() error {
	if r.Key == "" {
		return errors.New("LimitRules entries must specify Key")
	}
	switch r.resolvedScope() {
	case LimitScopeGlobal, LimitScopeQueue:
	default:
		return fmt.Errorf("LimitRules[%q].Scope must be %q or %q", r.Key, LimitScopeGlobal, LimitScopeQueue)
	}
	if r.MaxRunning < 0 {
		return fmt.Errorf("LimitRules[%q].MaxRunning cannot be less than zero", r.Key)
	}
	if r.MaxStartsPerPeriod < 0 {
		return fmt.Errorf("LimitRules[%q].MaxStartsPerPeriod cannot be less than zero", r.Key)
	}
	if r.MaxRunning == 0 && r.MaxStartsPerPeriod == 0 {
		return fmt.Errorf("LimitRules[%q] must set MaxRunning, MaxStartsPerPeriod, or both", r.Key)
	}
	if r.MaxStartsPerPeriod > 0 && r.Period <= 0 {
		return fmt.Errorf("LimitRules[%q].Period must be greater than zero when MaxStartsPerPeriod is set", r.Key)
	}
	if r.MaxStartsPerPeriod == 0 && r.Period < 0 {
		return fmt.Errorf("LimitRules[%q].Period cannot be less than zero", r.Key)
	}
	return nil
}

func (r LimitRule) resolvedScope() LimitScope {
	if r.Scope == "" {
		return LimitScopeGlobal
	}
	return r.Scope
}

func validateLimitRules(rules []LimitRule) error {
	seen := make(map[string]struct{}, len(rules))
	for _, rule := range rules {
		if err := rule.validate(); err != nil {
			return err
		}
		if _, ok := seen[rule.Key]; ok {
			return fmt.Errorf("LimitRules contains duplicate Key %q", rule.Key)
		}
		seen[rule.Key] = struct{}{}
	}
	return nil
}

func driverLimitRules(rules []LimitRule) []riverdriver.JobLimitRule {
	if len(rules) == 0 {
		return nil
	}

	driverRules := make([]riverdriver.JobLimitRule, len(rules))
	for i, rule := range rules {
		driverRules[i] = riverdriver.JobLimitRule{
			Key:                rule.Key,
			Scope:              string(rule.resolvedScope()),
			MaxRunning:         rule.MaxRunning,
			MaxStartsPerPeriod: rule.MaxStartsPerPeriod,
			Period:             rule.Period,
		}
	}
	return driverRules
}
