// Review-verification harness (review-finding-verifier). Additive only — production
// code untouched. Proves the new restart-policy helper logic introduced in
// v0.8.0-alpha.5: resolveRestartPolicyConfig precedence (cfg.Type > legacy >
// default), and the RoleInstanceSpec getters (defaults, nil-receiver safety,
// cfg-takes-precedence-over-legacy). Contract polarity — PASS on correct code.

package v1alpha2

import "testing"

// TestVerifyResolveRestartPolicyConfig_Precedence proves the documented precedence:
// cfg.Type wins; then the legacy string; then the supplied default. It also confirms
// cfg's BaseDelaySeconds/MaxDelaySeconds survive even when Type is folded in from the
// legacy string.
func TestVerifyResolveRestartPolicyConfig_Precedence(t *testing.T) {
	base := int32(5)
	max := int32(50)
	cases := []struct {
		name        string
		cfg         *RestartPolicyConfig
		legacy      RestartPolicyType
		defaultType RestartPolicyType
		wantType    RestartPolicyType
		wantBase    *int32 // nil = expect zero/non-set
		wantMax     *int32
	}{
		{"cfg type wins over legacy", &RestartPolicyConfig{Type: RestartPolicyNone}, RecreateRoleInstanceOnPodRestart, RecreateRoleInstanceOnPodRestart, RestartPolicyNone, nil, nil},
		{"legacy wins when cfg type empty", &RestartPolicyConfig{Type: ""}, RecreateRoleInstanceOnPodRestart, RestartPolicyNone, RecreateRoleInstanceOnPodRestart, nil, nil},
		{"default when both empty", &RestartPolicyConfig{Type: ""}, "", RecreateRoleInstanceOnPodRestart, RecreateRoleInstanceOnPodRestart, nil, nil},
		{"nil cfg falls to legacy", nil, RecreateRoleInstanceOnPodRestart, RestartPolicyNone, RecreateRoleInstanceOnPodRestart, nil, nil},
		{"nil cfg falls to default when no legacy", nil, "", RestartPolicyNone, RestartPolicyNone, nil, nil},
		{"cfg delays preserved when type folded from legacy", &RestartPolicyConfig{Type: "", BaseDelaySeconds: &base, MaxDelaySeconds: &max}, RecreateRoleInstanceOnPodRestart, RestartPolicyNone, RecreateRoleInstanceOnPodRestart, &base, &max},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := resolveRestartPolicyConfig(c.cfg, c.legacy, c.defaultType)
			if got.Type != c.wantType {
				t.Errorf("Type = %q, want %q", got.Type, c.wantType)
			}
			if c.wantBase != nil && (got.BaseDelaySeconds == nil || *got.BaseDelaySeconds != *c.wantBase) {
				t.Errorf("BaseDelaySeconds = %v, want %d", ptrVal(got.BaseDelaySeconds), *c.wantBase)
			}
			if c.wantMax != nil && (got.MaxDelaySeconds == nil || *got.MaxDelaySeconds != *c.wantMax) {
				t.Errorf("MaxDelaySeconds = %v, want %d", ptrVal(got.MaxDelaySeconds), *c.wantMax)
			}
		})
	}
}

func ptrVal(p *int32) int32 { if p == nil { return -1 }; return *p }

// TestVerifyRoleInstanceSpec_GetRestartPolicy proves GetRestartPolicy returns cfg.Type
// when set, else the legacy string, else "" (no default is synthesized at the instance
// level — synthesizing RecreateRoleInstanceOnPodRestart here would restart patterns
// that never opted in).
func TestVerifyRoleInstanceSpec_GetRestartPolicy(t *testing.T) {
	if got := (&RoleInstanceSpec{}).GetRestartPolicy(); got != "" {
		t.Errorf("empty spec GetRestartPolicy = %q, want empty (no default synthesis)", got)
	}
	if got := (&RoleInstanceSpec{RestartPolicy: RestartPolicyNone}).GetRestartPolicy(); got != RestartPolicyNone {
		t.Errorf("legacy-only GetRestartPolicy = %q, want %q", got, RestartPolicyNone)
	}
	cfgType := RecreateRoleInstanceOnPodRestart
	if got := (&RoleInstanceSpec{
		RestartPolicy:      RestartPolicyNone, // legacy must lose to cfg
		RestartPolicyConfig: &RestartPolicyConfig{Type: cfgType},
	}).GetRestartPolicy(); got != cfgType {
		t.Errorf("cfg-precedence GetRestartPolicy = %q, want %q", got, cfgType)
	}
}

// TestVerifyRoleInstanceSpec_DelayGetters proves the delay defaults (30 / 600), that
// configured values are honored, that nil-receiver is safe, and that a config without
// delays still yields the defaults (legacy string carries no delays).
func TestVerifyRoleInstanceSpec_DelayGetters(t *testing.T) {
	// nil receiver must not panic and must return defaults
	var nilSpec *RoleInstanceSpec
	if got := nilSpec.GetBaseDelaySeconds(); got != DefaultBaseDelaySeconds {
		t.Errorf("nil GetBaseDelaySeconds = %d, want %d", got, DefaultBaseDelaySeconds)
	}
	if got := nilSpec.GetMaxDelaySeconds(); got != DefaultMaxDelaySeconds {
		t.Errorf("nil GetMaxDelaySeconds = %d, want %d", got, DefaultMaxDelaySeconds)
	}
	// empty spec → defaults
	if got := (&RoleInstanceSpec{}).GetBaseDelaySeconds(); got != DefaultBaseDelaySeconds {
		t.Errorf("empty GetBaseDelaySeconds = %d, want %d", got, DefaultBaseDelaySeconds)
	}
	if got := (&RoleInstanceSpec{}).GetMaxDelaySeconds(); got != DefaultMaxDelaySeconds {
		t.Errorf("empty GetMaxDelaySeconds = %d, want %d", got, DefaultMaxDelaySeconds)
	}
	// configured delays honored
	base := int32(7)
	max := int32(70)
	s := &RoleInstanceSpec{RestartPolicyConfig: &RestartPolicyConfig{BaseDelaySeconds: &base, MaxDelaySeconds: &max}}
	if got := s.GetBaseDelaySeconds(); got != 7 {
		t.Errorf("configured GetBaseDelaySeconds = %d, want 7", got)
	}
	if got := s.GetMaxDelaySeconds(); got != 70 {
		t.Errorf("configured GetMaxDelaySeconds = %d, want 70", got)
	}
	// legacy string only (no cfg) → still defaults, never panics, never synthesizes delays
	ls := &RoleInstanceSpec{RestartPolicy: RecreateRoleInstanceOnPodRestart}
	if got := ls.GetBaseDelaySeconds(); got != DefaultBaseDelaySeconds {
		t.Errorf("legacy-only GetBaseDelaySeconds = %d, want %d", got, DefaultBaseDelaySeconds)
	}
}
