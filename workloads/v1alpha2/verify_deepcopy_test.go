// Review-verification harness (review-finding-verifier). Additive only — production
// code is untouched. These tests prove the generated DeepCopy methods for the new
// v0.8.0-alpha.5 types produce *independent* copies (no aliasing) for the tricky
// cases: nested maps (map[string]map[string]ContainerUpdateBaseline) and pointer
// fields (*int32, *metav1.Time). Contract polarity — they PASS on correct code,
// FAIL if the generator ever regresses to a shallow copy.

package v1alpha2

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TestVerifyDeepCopy_RoleInstanceStatus_NestedMapBaselines proves the generated
// deepcopy for the newly added InPlaceUpdateContainerBaselines
// map[string]map[string]ContainerUpdateBaseline is a true deep copy: mutating the
// copy's nested map must not affect the original. If controller-gen ever emits a
// shallow `*out = *in` for this field, this test goes red.
func TestVerifyDeepCopy_RoleInstanceStatus_NestedMapBaselines(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	orig := &RoleInstanceStatus{
		InPlaceUpdateContainerBaselines: map[string]map[string]ContainerUpdateBaseline{
			"pod-a": {
				"ctr-1": {RestartCount: 7, ImageID: "sha256:aaa"},
			},
		},
		LastRestartTime: &metav1.Time{Time: now},
		RestartCount:    3,
	}

	clone := orig.DeepCopy()

	// pointers must be distinct
	if clone.LastRestartTime == orig.LastRestartTime {
		t.Fatalf("LastRestartTime pointer aliased: copy shares the original pointer")
	}
	// mutate the nested map in the clone — original must be unaffected.
	// (Go map elements aren't addressable, so reassign the whole struct value.)
	inner := clone.InPlaceUpdateContainerBaselines["pod-a"]
	inner["ctr-1"] = ContainerUpdateBaseline{RestartCount: 999, ImageID: "sha256:changed"}
	clone.InPlaceUpdateContainerBaselines["pod-b"] = map[string]ContainerUpdateBaseline{
		"ctr-2": {RestartCount: 1},
	}
	if got := orig.InPlaceUpdateContainerBaselines["pod-a"]["ctr-1"].RestartCount; got != 7 {
		t.Errorf("nested map mutated through the copy: orig RestartCount = %d, want 7", got)
	}
	if got := orig.InPlaceUpdateContainerBaselines["pod-a"]["ctr-1"].ImageID; got != "sha256:aaa" {
		t.Errorf("nested map mutated through the copy: orig ImageID = %q, want sha256:aaa", got)
	}
	if _, leaked := orig.InPlaceUpdateContainerBaselines["pod-b"]; leaked {
		t.Errorf("new nested key leaked back into the original map")
	}
	clone.LastRestartTime.Time = time.Time{}
	if orig.LastRestartTime.Time.IsZero() {
		t.Errorf("LastRestartTime mutated through the copy's pointer")
	}
}

// TestVerifyDeepCopy_RestartPolicyConfig_PointerIndependence proves the pointer
// fields BaseDelaySeconds/MaxDelaySeconds are independent after DeepCopy.
func TestVerifyDeepCopy_RestartPolicyConfig_PointerIndependence(t *testing.T) {
	base := int32(30)
	max := int32(600)
	orig := &RestartPolicyConfig{
		Type:             RecreateRoleInstanceOnPodRestart,
		BaseDelaySeconds: &base,
		MaxDelaySeconds:  &max,
	}
	clone := orig.DeepCopy()
	if clone.BaseDelaySeconds == orig.BaseDelaySeconds || clone.MaxDelaySeconds == orig.MaxDelaySeconds {
		t.Fatalf("pointer field aliased: copy shares the original *int32")
	}
	*clone.BaseDelaySeconds = 1
	*clone.MaxDelaySeconds = 2
	if *orig.BaseDelaySeconds != 30 || *orig.MaxDelaySeconds != 600 {
		t.Errorf("pointer target mutated through the copy: orig base=%d max=%d, want 30/600",
			*orig.BaseDelaySeconds, *orig.MaxDelaySeconds)
	}
}

// TestVerifyDeepCopy_RoleBasedGroupWarmup_RootObject proves the new root CRD type
// implements DeepCopyObject (required for scheme registration) and deep-copies its
// map/slice/pointer-bearing substructures.
func TestVerifyDeepCopy_RoleBasedGroupWarmup_RootObject(t *testing.T) {
	par := true
	bp := int32(3)
	orig := &RoleBasedGroupWarmup{
		Spec: RoleBasedGroupWarmupSpec{
			Paused:   &par,
			Policies: &WarmupPolicies{Parallelism: &bp},
			TargetRoleBasedGroup: &TargetRoleBasedGroup{
				Name: "my-rbg",
				Roles: map[string]WarmupActions{
					"leader": {ImagePreload: &ImagePreloadAction{Images: []string{"a:v1"}}},
				},
			},
			Tolerations: []corev1.Toleration{{Key: "gpu"}},
		},
		Status: RoleBasedGroupWarmupStatus{Desired: 4, Phase: WarmupJobPhaseRunning},
	}

	// DeepCopyObject must return a non-aliased runtime.Object — this is what the
	// scheme requires; without it the package would not compile, but we assert behavior.
	obj := orig.DeepCopyObject()
	clone, ok := obj.(*RoleBasedGroupWarmup)
	if !ok || clone == orig {
		t.Fatalf("DeepCopyObject returned aliased or mistyped object: %T", obj)
	}
	// mutate maps/slices/pointers in the clone
	clone.Spec.TargetRoleBasedGroup.Roles["leader"].ImagePreload.Images[0] = "b:v2"
	clone.Spec.TargetRoleBasedGroup.Roles["worker"] = WarmupActions{}
	clone.Spec.Tolerations[0].Key = "changed"
	*clone.Spec.Paused = false
	*clone.Spec.Policies.Parallelism = 99
	if got := orig.Spec.TargetRoleBasedGroup.Roles["leader"].ImagePreload.Images[0]; got != "a:v1" {
		t.Errorf("slice element mutated through copy: orig = %q, want a:v1", got)
	}
	if _, leaked := orig.Spec.TargetRoleBasedGroup.Roles["worker"]; leaked {
		t.Errorf("new map key leaked back into the original")
	}
	if orig.Spec.Tolerations[0].Key != "gpu" {
		t.Errorf("slice element mutated through copy: orig toleration key = %q, want gpu", orig.Spec.Tolerations[0].Key)
	}
	if *orig.Spec.Paused != true {
		t.Errorf("pointer target mutated through copy: orig Paused = %v, want true", *orig.Spec.Paused)
	}
	if *orig.Spec.Policies.Parallelism != 3 {
		t.Errorf("pointer target mutated through copy: orig Parallelism = %d, want 3", *orig.Spec.Policies.Parallelism)
	}
}
