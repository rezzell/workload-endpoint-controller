package controller

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestMinInt32(t *testing.T) {
	if got := minInt32(3, 5); got != 3 {
		t.Fatalf("expected 3, got %d", got)
	}
	if got := minInt32(10, 1); got != 1 {
		t.Fatalf("expected 1, got %d", got)
	}
}

func TestIsPodReady(t *testing.T) {
	pod := &corev1.Pod{
		Status: corev1.PodStatus{
			PodIP: "10.1.2.3",
			Conditions: []corev1.PodCondition{{
				Type:   corev1.PodReady,
				Status: corev1.ConditionTrue,
			}},
		},
	}
	if !isPodReady(pod) {
		t.Fatalf("expected pod to be ready")
	}

	podNoIP := pod.DeepCopy()
	podNoIP.Status.PodIP = ""
	if isPodReady(podNoIP) {
		t.Fatalf("expected pod without IP to be not ready")
	}
}

func TestUpsertCondition(t *testing.T) {
	in := []metav1.Condition{{
		Type:    "Ready",
		Status:  metav1.ConditionFalse,
		Reason:  "Old",
		Message: "old",
	}}
	out := upsertCondition(in, metav1.Condition{
		Type:    "Ready",
		Status:  metav1.ConditionTrue,
		Reason:  "New",
		Message: "new",
	})
	if len(out) != 1 {
		t.Fatalf("expected 1 condition, got %d", len(out))
	}
	if out[0].Status != metav1.ConditionTrue {
		t.Fatalf("expected updated status true, got %s", out[0].Status)
	}
}

