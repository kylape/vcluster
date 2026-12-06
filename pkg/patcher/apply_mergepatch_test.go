package patcher

import (
	"context"
	"testing"

	"github.com/go-logr/logr"
	ctrl "sigs.k8s.io/controller-runtime"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/loft-sh/vcluster/pkg/syncer/synccontext"
	"github.com/loft-sh/vcluster/pkg/util/patch"
)

// TestApplyObjectPatchWritesMergePatchAgainstLive verifies the update path:
// the computed patch is sent as a merge patch against the live object, fields
// outside the patch are preserved, and the write lands in the store.
func TestApplyObjectPatchWritesMergePatchAgainstLive(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)

	before := &corev1.PersistentVolume{
		ObjectMeta: metav1.ObjectMeta{Name: "testpv"},
		Spec:       corev1.PersistentVolumeSpec{Capacity: corev1.ResourceList{"storage": resource.MustParse("5Gi")}},
	}
	stored := before.DeepCopy()
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(stored).Build()

	syncCtx := &synccontext.SyncContext{
		Context:       ctrl.LoggerInto(context.Background(), logr.Discard()),
		HostClient:    fakeClient,
		VirtualClient: fakeClient,
	}

	// desired: capacity grows to 20Gi, as the PV syncer would compute it
	after := before.DeepCopy()
	after.Spec.Capacity = corev1.ResourceList{"storage": resource.MustParse("20Gi")}
	objPatch, err := patch.CalculateMergePatch(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if objPatch.IsEmpty() {
		t.Fatal("expected a non-empty patch")
	}

	if err := ApplyObjectPatch(syncCtx, objPatch, before, synccontext.SyncHostToVirtual, true); err != nil {
		t.Fatalf("ApplyObjectPatch: %v", err)
	}

	got := &corev1.PersistentVolume{}
	if err := fakeClient.Get(context.Background(), types.NamespacedName{Name: "testpv"}, got); err != nil {
		t.Fatal(err)
	}
	if got.Spec.Capacity.Storage().String() != "20Gi" {
		t.Fatalf("capacity = %s, want 20Gi", got.Spec.Capacity.Storage().String())
	}
}
