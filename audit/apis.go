/*
Copyright 2026 The Mansplainetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package audit

import (
	"fmt"
	"sort"
)

// removed lists API versions that Kubernetes no longer serves, the release
// that dropped them and what to use instead ("" when nothing replaces it).
// Source: https://kubernetes.io/docs/reference/using-api/deprecation-guide/
var removed = map[string]struct{ in, use string }{}

func init() {
	for _, r := range []struct {
		from, in, use string
		kinds         []string
	}{
		{"extensions/v1beta1", "1.16", "apps/v1", []string{"Deployment", "DaemonSet", "ReplicaSet"}},
		{"apps/v1beta1", "1.16", "apps/v1", []string{"Deployment", "StatefulSet"}},
		{"apps/v1beta2", "1.16", "apps/v1", []string{"Deployment", "StatefulSet", "DaemonSet", "ReplicaSet"}},
		{"extensions/v1beta1", "1.16", "networking.k8s.io/v1", []string{"NetworkPolicy"}},
		{"extensions/v1beta1", "1.16", "", []string{"PodSecurityPolicy"}},
		{"extensions/v1beta1", "1.22", "networking.k8s.io/v1", []string{"Ingress"}},
		{"networking.k8s.io/v1beta1", "1.22", "networking.k8s.io/v1", []string{"Ingress", "IngressClass"}},
		{"rbac.authorization.k8s.io/v1beta1", "1.22", "rbac.authorization.k8s.io/v1",
			[]string{"Role", "ClusterRole", "RoleBinding", "ClusterRoleBinding"}},
		{"apiextensions.k8s.io/v1beta1", "1.22", "apiextensions.k8s.io/v1", []string{"CustomResourceDefinition"}},
		{"admissionregistration.k8s.io/v1beta1", "1.22", "admissionregistration.k8s.io/v1",
			[]string{"MutatingWebhookConfiguration", "ValidatingWebhookConfiguration"}},
		{"apiregistration.k8s.io/v1beta1", "1.22", "apiregistration.k8s.io/v1", []string{"APIService"}},
		{"certificates.k8s.io/v1beta1", "1.22", "certificates.k8s.io/v1", []string{"CertificateSigningRequest"}},
		{"coordination.k8s.io/v1beta1", "1.22", "coordination.k8s.io/v1", []string{"Lease"}},
		{"scheduling.k8s.io/v1beta1", "1.22", "scheduling.k8s.io/v1", []string{"PriorityClass"}},
		{"storage.k8s.io/v1beta1", "1.22", "storage.k8s.io/v1", []string{"CSIDriver", "CSINode", "StorageClass", "VolumeAttachment"}},
		{"batch/v1beta1", "1.25", "batch/v1", []string{"CronJob"}},
		{"discovery.k8s.io/v1beta1", "1.25", "discovery.k8s.io/v1", []string{"EndpointSlice"}},
		{"events.k8s.io/v1beta1", "1.25", "events.k8s.io/v1", []string{"Event"}},
		{"autoscaling/v2beta1", "1.25", "autoscaling/v2", []string{"HorizontalPodAutoscaler"}},
		{"policy/v1beta1", "1.25", "policy/v1", []string{"PodDisruptionBudget"}},
		{"policy/v1beta1", "1.25", "", []string{"PodSecurityPolicy"}},
		{"node.k8s.io/v1beta1", "1.25", "node.k8s.io/v1", []string{"RuntimeClass"}},
		{"autoscaling/v2beta2", "1.26", "autoscaling/v2", []string{"HorizontalPodAutoscaler"}},
		{"flowcontrol.apiserver.k8s.io/v1beta1", "1.26", "flowcontrol.apiserver.k8s.io/v1", []string{"FlowSchema", "PriorityLevelConfiguration"}},
		{"storage.k8s.io/v1beta1", "1.27", "storage.k8s.io/v1", []string{"CSIStorageCapacity"}},
		{"flowcontrol.apiserver.k8s.io/v1beta2", "1.29", "flowcontrol.apiserver.k8s.io/v1", []string{"FlowSchema", "PriorityLevelConfiguration"}},
		{"flowcontrol.apiserver.k8s.io/v1beta3", "1.32", "flowcontrol.apiserver.k8s.io/v1", []string{"FlowSchema", "PriorityLevelConfiguration"}},
	} {
		for _, k := range r.kinds {
			removed[r.from+" "+k] = struct{ in, use string }{r.in, r.use}
		}
	}
}

func (r *reviewer) api(o *Object) {
	if gone, ok := removed[o.APIVersion+" "+o.Kind]; ok {
		fix := fmt.Sprintf("Change apiVersion to %s and check the fields that were renamed between the versions.", gone.use)
		if gone.use == "" {
			fix = "Nothing replaces it one to one. Use Pod Security Admission: label the namespace with pod-security.kubernetes.io/enforce."
		}
		r.report(o, High, "removed-api", fmt.Sprintf("%s %s was removed in Kubernetes %s, so newer clusters reject it", o.APIVersion, o.Kind, gone.in),
			fix, "apiVersion")
	}
	if o.APIVersion == "v1" && o.Kind == "Endpoints" {
		r.report(o, Low, "deprecated-api", "v1 Endpoints is deprecated since Kubernetes 1.33",
			"Write an EndpointSlice (discovery.k8s.io/v1) instead.", "kind")
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
