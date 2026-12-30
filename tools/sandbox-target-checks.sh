# shellcheck shell=bash disable=SC2154
# What sandbox-e2e.sh checks in the target cluster. This file is sourced by it
# and uses its functions, and its variables name and work.

sandbox_ns=catalog-shop

# talks: does an apply in a labelled namespace come back with warnings?
talks() {
  t -n $sandbox_ns delete deployment web --ignore-not-found > /dev/null 2>&1
  # Every change is new, because he comments on the same object once in 10 minutes.
  t -n $sandbox_ns create deployment "web-$RANDOM" --image=nginx > "$work/talk" 2>&1
  grep -q '^Warning: ' "$work/talk"
}

# in_ms: how long a command takes, in milliseconds.
in_ms() {
  local start
  start=$(date +%s%3N)
  "$@" > /dev/null || return 1
  echo $(($(date +%s%3N) - start))
}

change() { t -n $sandbox_ns create deployment "x-$RANDOM" --image=nginx; }

webhook_works() {
  t create namespace $sandbox_ns 2> /dev/null || true
  t label --overwrite namespace $sandbox_ns "$name.dev/mode-" > /dev/null
  ! talks || die "he talks in a namespace that is not labelled"
  t label --overwrite namespace $sandbox_ns "$name.dev/mode=on" > /dev/null
  for _ in $(seq 30); do talks && break; sleep 1; done
  grep '^Warning: ' "$work/talk" || die "he says nothing in a labelled namespace"
  ok "he talks in the labelled namespace, and only there"
}

webhook_faults() {
  local ns=$name-demo took
  # Down: the Service has no endpoint.
  t -n "$ns" scale "deployment/$ns" --replicas=0 > /dev/null
  t -n "$ns" wait --for=delete pod -l "app.kubernetes.io/instance=$ns" --timeout=60s > /dev/null
  took=$(in_ms change) || die "a change fails while the webhook is down"
  ok "down: a change goes through in ${took} ms"

  # Hanging: the connection is accepted and nobody answers.
  t -n "$ns" patch service "$ns" --type=json -p '[{"op": "replace", "path": "/spec/selector", "value": {"app": "silence"}}, {"op": "replace", "path": "/spec/ports", "value": [{"port": 443, "targetPort": 8443, "name": "https"}]}]' > /dev/null
  t -n "$ns" run silence --image=docker.io/library/busybox:1.37 --labels=app=silence --port=8443 \
    --command -- nc -ll -p 8443 -e sleep 60 > /dev/null
  t -n "$ns" wait --for=condition=Ready pod/silence --timeout=120s > /dev/null
  for _ in $(seq 20); do
    took=$(in_ms change) || die "a change fails while the webhook hangs"
    [ "$took" -lt 1900 ] || break
    sleep 1 # the API server has not found the new endpoint yet
  done
  [ "$took" -ge 1900 ] || die "the webhook does not hang, so this shows nothing"
  [ "$took" -le 3500 ] || die "the timeout does not hold: a change took ${took} ms"
  ok "hanging: a change goes through in ${took} ms, after the timeout"
  t -n "$ns" delete pod silence --now > /dev/null

  # Gone: somebody deleted the namespace, and the configuration stayed.
  t delete namespace "$ns" > /dev/null
  t get validatingwebhookconfiguration "$ns" > /dev/null || die "the configuration went with the namespace"
  took=$(in_ms change) || die "a change fails without the namespace of the webhook"
  ok "namespace gone: a change goes through in ${took} ms"

  # Uninstall in this state, then install again.
  h uninstall "$ns" > /dev/null
  k wait --for=delete "helmrelease/$ns-webhook" --timeout=180s
  if t get validatingwebhookconfiguration "$ns" > /dev/null 2>&1; then
    # Helm kept its record in the deleted namespace, so it does not know what to remove.
    echo "note the configuration of the webhook is left, and is deleted by hand"
    t delete validatingwebhookconfiguration "$ns" > /dev/null
  fi
  app
  # The way it is meant: delete the application, and nothing calls the webhook any more.
  h uninstall "$ns" > /dev/null
  k wait --for=delete "helmrelease/$ns-webhook" --timeout=180s
  ! t get validatingwebhookconfiguration "$ns" > /dev/null 2>&1 || die "the uninstalled webhook is still configured"
  ok "uninstall removes the webhook from the target"

  # The cluster is gone before the application: no kubeconfig Secret.
  app
  k get secret "kubernetes-$CLUSTER-admin-kubeconfig" -o json | jq 'del(.metadata.uid, .metadata.resourceVersion, .metadata.creationTimestamp, .metadata.managedFields)' > "$work/secret.json"
  k delete secret "kubernetes-$CLUSTER-admin-kubeconfig" > /dev/null
  h uninstall "$ns" > /dev/null
  took=0
  k wait --for=delete "helmrelease/$ns-webhook" --timeout=120s || took=stuck
  k apply -f "$work/secret.json" > /dev/null
  [ "$took" = 0 ] || die "without the kubeconfig Secret the release cannot be deleted"
  ok "deleted while the kubeconfig Secret is missing: the release does not get stuck"
  t delete validatingwebhookconfiguration "$ns" > /dev/null
  t delete namespace "$ns" > /dev/null
  app
}
