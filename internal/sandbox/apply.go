package sandbox

import (
	"context"
	"encoding/json"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// SandboxGVR is the agent-sandbox resource the launcher creates.
var SandboxGVR = schema.GroupVersionResource{Group: "agents.x-k8s.io", Version: "v1beta1", Resource: "sandboxes"}

// Apply creates the Sandbox. It does not update an existing one: a session
// sandbox is immutable from the launcher's point of view.
func Apply(ctx context.Context, client dynamic.Interface, obj map[string]any) error {
	raw, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	u := &unstructured.Unstructured{}
	if err := u.UnmarshalJSON(raw); err != nil {
		return fmt.Errorf("sandbox object: %w", err)
	}
	ns := u.GetNamespace()
	if ns == "" {
		return fmt.Errorf("sandbox namespace is empty")
	}
	_, err = client.Resource(SandboxGVR).Namespace(ns).Create(ctx, u, metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) {
		return nil
	}
	return err
}

// Delete removes the Sandbox object. The controller deletes the pod.
func Delete(ctx context.Context, client dynamic.Interface, namespace, name string) error {
	err := client.Resource(SandboxGVR).Namespace(namespace).Delete(ctx, name, metav1.DeleteOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}
