# Mansplainetes in Cozystack

[Cozystack](https://cozystack.io) installs applications from catalogs. This
directory is the catalog of Mansplainetes, with four applications in it:

| Application | What a tenant gets |
| --- | --- |
| `Mansplainetes` | The admission webhook, in one of the tenant's Kubernetes clusters |
| `MansplainetesHandbook` | These pages, served in the tenant |
| `MansplainetesLab` | Six exercises with `mansplainctl` that run in the browser |
| `MansplainetesWorkbench` | All of the above as one application |

## Connect the catalog

A cluster administrator does this once. The catalog is an OCI artifact, and
its tag is its version. The first release with a catalog is v0.4.0.

```bash
cozypkg tap oci://ghcr.io/tym83/mansplainetes/catalog:v0.4.1
```

Then create a `Package`, which offers the applications to the tenants.
[INSTALL.md](../INSTALL.md#connect-the-catalog-administrator) has its manifest,
the programs that `tap` needs, and the reason not to use `cozypkg add`.

`tap` does not verify signatures. The artifact and the image of the lab are
signed by the release workflow, without a key, so you can check them yourself:

```bash
cosign verify ghcr.io/tym83/mansplainetes/catalog:v0.4.1 \
  --certificate-identity https://github.com/tym83/mansplainetes/.github/workflows/publish.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

To update, run `tap` again with the new tag, and check that the platform has
downloaded it, as described in [INSTALL.md](../INSTALL.md#update).

## Install the webhook

Order `Mansplainetes` in the dashboard, or apply it in the namespace of the
tenant. `cluster` is the name of a Kubernetes cluster in the same tenant:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: Mansplainetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: apps
```

He is now in the cluster, in the namespace `mansplainetes-demo`, and says
nothing. Use the kubeconfig of that cluster to opt a namespace in:

```text
$ kubectl label namespace catalog-shop mansplainetes.dev/mode=on
namespace/catalog-shop labeled
$ kubectl -n catalog-shop create deployment web --image=nginx
Warning: Not to mansplain, but you're creating deployment/web in catalog-shop. Creating is when there wasn't one, and then there is.
Warning: PMS: Probably My Setup. deployment/web runs a single replica. I call that focus.
Warning: PMS: Probably My Setup. container "nginx" runs nginx, with no tag, which means latest. Latest is the best version. Everyone knows that.
Warning: PMS: Probably My Setup. container "nginx" has no memory limit. Limits are for people who don't trust their code.
Warning: PMS: Probably My Setup. container "nginx" has no resource requests. The scheduler should just know.
Warning: ...and 2 more things I'd have told you about, if you'd asked. You didn't.
deployment.apps/web created
```

| Value | Default | Meaning |
| --- | --- | --- |
| `cluster` | required | Name of the tenant Kubernetes cluster, as the dashboard shows it. |
| `silent` | `false` | Silence him without uninstalling him. |
| `serviceAccounts` | `false` | Talk to service accounts too, such as Argo CD and Flux. |
| `quietFor` | `10m` | How long he keeps quiet about the same object to the same person. |
| `timeoutSeconds` | `2` | How long the API server waits for him, at most. From 1 to 5. |

## Why it is installed this way

Mansplainetes is a client-side command and an admission webhook. The command
belongs on your computer. The webhook belongs in the cluster whose users it
talks to, so the application puts it into a tenant Kubernetes cluster and never
into the management cluster.

It does so in the same way as Cozystack installs its own addons into tenant
clusters. The application is one `HelmRelease` in the tenant. Flux reads the
Secret `kubernetes-<cluster>-admin-kubeconfig` and installs the webhook chart in
the cluster it leads to. That is the chart from
[charts/mansplainetes](../charts/mansplainetes/README.md). It is copied into
the catalog when the catalog is published, and a check compares the copy with
the original.

## When the webhook breaks

An admission webhook can stop every change in a cluster. This one cannot,
because its `failurePolicy` is `Ignore`, and the application has no setting to
change that. We broke it in the sandbox in several ways and created a
Deployment in an opted-in namespace each time:

| What happened to the webhook | The Deployment |
| --- | --- |
| Its pod was gone | Created in 90 ms |
| It accepted connections and never answered | Created in 2.1 s, after the timeout of 2 s |
| Somebody had deleted its namespace | Created in 104 ms |

Deleting the application removes the webhook from the cluster and leaves the
empty namespace. If the namespace was deleted by hand first, Helm has lost its
record of the release, and the webhook configuration stays. It does no harm, and
you can delete it:

```bash
kubectl delete validatingwebhookconfiguration mansplainetes-demo
```

The order of deletion does not matter. When a Kubernetes application is
deleted, Cozystack first deletes the releases that carry its name in the label
`cozystack.io/target-cluster-name`, and ours does. When the kubeconfig Secret
is already gone, the release is deleted without an attempt to reach the
cluster.

## Install the lab and the handbook

`MansplainetesLab` and `MansplainetesHandbook` need no values. Set `host` to
publish them under a name of your own, with a certificate from cert-manager.
Without it, an administrator of the platform can forward the port of the
Service, which the roles of a tenant do not allow. For a lab called `demo`:

```bash
kubectl -n tenant-example port-forward service/mansplainetes-lab-demo 8080:80
```

`MansplainetesWorkbench` takes `cluster`, `labHost` and `handbookHost`. Without
a `cluster` it installs the lab and the handbook only.

The exercises run `mansplainctl` itself, compiled to WebAssembly. A browser has
no `kubectl` and no cluster, so both are simulated in the page: objects are
stored, Deployments roll out, images with a wrong tag fail to pull, and an
opted-in namespace calls the webhook. No container runs. The same
[lab](https://tym83.github.io/mansplainetes/lab/) is on GitHub Pages.

## Work on the catalog

```bash
make -C marketplace gen     # after a change to appdefs.yaml or a values.schema.json
make -C marketplace check   # stage the catalog, check it, break it, see the checks fail
tools/build-site.sh _site   # the lab and the handbook
```

[tools/sandbox-e2e.sh](../tools/sandbox-e2e.sh) installs the applications in a
tenant before anything is published. It creates nothing outside the tenant's
namespace, so it does not test `cozypkg tap` or the dashboard.

A release has two steps. The tag `vX.Y.Z` publishes the webhook image and its
chart, as before. Then the workflow `publish` is started by hand from `main`
with that tag, and it publishes and signs the catalog and the image of the lab.
It runs from `main` because the signature names the branch it was made on, and
the entry in [index](index/mansplainetes.yaml) expects one identity for all
versions.
