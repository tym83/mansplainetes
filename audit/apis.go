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
	"strings"
)

// removedAPIs lists the API versions that Kubernetes no longer serves: the
// release that dropped them, the version, what to use instead ("-" when
// nothing replaces it) and the kinds.
// Source: https://kubernetes.io/docs/reference/using-api/deprecation-guide/
const removedAPIs = `
1.16 extensions/v1beta1 apps/v1 Deployment,DaemonSet,ReplicaSet
1.16 apps/v1beta1 apps/v1 Deployment,StatefulSet,ReplicaSet
1.16 apps/v1beta2 apps/v1 Deployment,StatefulSet,DaemonSet,ReplicaSet
1.16 extensions/v1beta1 networking.k8s.io/v1 NetworkPolicy
1.16 extensions/v1beta1 - PodSecurityPolicy
1.22 extensions/v1beta1 networking.k8s.io/v1 Ingress
1.22 networking.k8s.io/v1beta1 networking.k8s.io/v1 Ingress,IngressClass
1.22 rbac.authorization.k8s.io/v1beta1 rbac.authorization.k8s.io/v1 Role,ClusterRole,RoleBinding,ClusterRoleBinding
1.22 apiextensions.k8s.io/v1beta1 apiextensions.k8s.io/v1 CustomResourceDefinition
1.22 admissionregistration.k8s.io/v1beta1 admissionregistration.k8s.io/v1 MutatingWebhookConfiguration,ValidatingWebhookConfiguration
1.22 apiregistration.k8s.io/v1beta1 apiregistration.k8s.io/v1 APIService
1.22 certificates.k8s.io/v1beta1 certificates.k8s.io/v1 CertificateSigningRequest
1.22 coordination.k8s.io/v1beta1 coordination.k8s.io/v1 Lease
1.22 scheduling.k8s.io/v1beta1 scheduling.k8s.io/v1 PriorityClass
1.22 storage.k8s.io/v1beta1 storage.k8s.io/v1 CSIDriver,CSINode,StorageClass,VolumeAttachment
1.25 batch/v1beta1 batch/v1 CronJob
1.25 discovery.k8s.io/v1beta1 discovery.k8s.io/v1 EndpointSlice
1.25 events.k8s.io/v1beta1 events.k8s.io/v1 Event
1.25 autoscaling/v2beta1 autoscaling/v2 HorizontalPodAutoscaler
1.25 policy/v1beta1 policy/v1 PodDisruptionBudget
1.25 policy/v1beta1 - PodSecurityPolicy
1.25 node.k8s.io/v1beta1 node.k8s.io/v1 RuntimeClass
1.26 autoscaling/v2beta2 autoscaling/v2 HorizontalPodAutoscaler
1.26 flowcontrol.apiserver.k8s.io/v1beta1 flowcontrol.apiserver.k8s.io/v1 FlowSchema,PriorityLevelConfiguration
1.27 storage.k8s.io/v1beta1 storage.k8s.io/v1 CSIStorageCapacity
1.29 flowcontrol.apiserver.k8s.io/v1beta2 flowcontrol.apiserver.k8s.io/v1 FlowSchema,PriorityLevelConfiguration
1.32 flowcontrol.apiserver.k8s.io/v1beta3 flowcontrol.apiserver.k8s.io/v1 FlowSchema,PriorityLevelConfiguration
`

// removed is removedAPIs by version and kind.
var removed = map[string]struct{ in, use string }{}

func init() {
	for line := range strings.SplitSeq(strings.TrimSpace(removedAPIs), "\n") {
		f := strings.Fields(line)
		for kind := range strings.SplitSeq(f[3], ",") {
			removed[f[1]+" "+kind] = struct{ in, use string }{f[0], f[2]}
		}
	}
}

func (r *reviewer) api(o *Object) {
	if gone, ok := removed[o.APIVersion+" "+o.Kind]; ok {
		fix := fmt.Sprintf("Change apiVersion to %s and check the fields that were renamed between the versions.", gone.use)
		if gone.use == "-" {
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
