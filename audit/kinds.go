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

// The kinds that the review and his lessons know something about.
const (
	KindPod                     = "Pod"
	KindDeployment              = "Deployment"
	KindStatefulSet             = "StatefulSet"
	KindDaemonSet               = "DaemonSet"
	KindReplicaSet              = "ReplicaSet"
	KindJob                     = "Job"
	KindCronJob                 = "CronJob"
	KindService                 = "Service"
	KindIngress                 = "Ingress"
	KindConfigMap               = "ConfigMap"
	KindSecret                  = "Secret"
	KindNode                    = "Node"
	KindNamespace               = "Namespace"
	KindPersistentVolumeClaim   = "PersistentVolumeClaim"
	KindHorizontalPodAutoscaler = "HorizontalPodAutoscaler"
	KindPodDisruptionBudget     = "PodDisruptionBudget"
)

// Fields of a workload that the checks keep coming back to.
const (
	fieldSpec           = "spec"
	fieldTemplate       = "template"
	fieldContainers     = "containers"
	fieldInitContainers = "initContainers"
)
