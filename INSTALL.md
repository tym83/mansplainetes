# Install Mansplainetes

Mansplainetes is a satire of mansplaining for Kubernetes: a colleague who
explains your own commands back to you. He comes in two forms. `mansplainctl` is
a wrapper around `kubectl` for your computer. The admission webhook makes his
remarks to everybody who changes something in a namespace that has opted in; it
lets every change through. This page installs both, and the handbook and the
exercises that go with them.

## What you will get

| Application | What it does | Cozystack | Any Kubernetes | Your own computer |
| --- | --- | --- | --- | --- |
| Mansplainetes | The webhook in one cluster | yes | yes, with Helm | no, it answers an API server |
| Mansplainetes Handbook | This documentation as a site | yes | yes, with Helm | [on the web](https://tym83.github.io/mansplainetes/) |
| Mansplainetes Lab | Six exercises with `mansplainctl` in the browser | yes | yes, with Helm | [on the web](https://tym83.github.io/mansplainetes/lab/) |
| Mansplainetes Workbench | The three above in one order | yes | no, it uses Flux and the catalog of Cozystack; install the three charts | no |
| `mansplainctl` | The wrapper around `kubectl` | no, it is a program | no, it is a program | yes, on Linux and macOS |

To see what it is about without installing anything, open the
[lab](https://tym83.github.io/mansplainetes/lab/).

## In Cozystack

[Cozystack](https://cozystack.io) is a platform for building clouds. Its
administrator connects catalogs of applications, and its tenants order from
them.

### Prerequisites

- Cozystack 1.7.1 or later. Earlier versions cannot connect a catalog this way.
  The commands on this page ran on 1.8.1.
- To connect the catalog, a kubeconfig of the platform's administrator. To order
  from it, access to a tenant is enough.
- For the webhook, a Kubernetes cluster that the tenant has ordered in Cozystack
  (the application `Kubernetes`). The handbook and the lab need no cluster.
- Room for the applications: the webhook requests 10m of CPU and 32 MiB of memory
  in the tenant's cluster, the handbook and the lab 10m and 16 MiB each in the
  tenant. None of them needs a volume.

### Get cozypkg and flux

You need `cozypkg`, the package tool of Cozystack, and the `flux` command line
tool, which `cozypkg` runs to download the catalog. Take `cozypkg` from the
latest Cozystack release even if your platform is older. The commands put both
programs into `~/.local/bin`.

On Linux (for an ARM machine, set `ARCH=arm64`):

```bash
ARCH=amd64
mkdir -p ~/.local/bin && cd "$(mktemp -d)"
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-linux-$ARCH.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
sha256sum --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-linux-$ARCH.tar.gz -C ~/.local/bin cozypkg
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_linux_$ARCH.tar.gz
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_checksums.txt
sha256sum --check --ignore-missing flux_2.10.2_checksums.txt
tar -xzf flux_2.10.2_linux_$ARCH.tar.gz -C ~/.local/bin flux
cd - && export PATH="$HOME/.local/bin:$PATH"
```

On macOS (for an Intel Mac, set `ARCH=amd64`):

```bash
ARCH=arm64
mkdir -p ~/.local/bin && cd "$(mktemp -d)"
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-darwin-$ARCH.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
shasum -a 256 --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-darwin-$ARCH.tar.gz -C ~/.local/bin cozypkg
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_darwin_$ARCH.tar.gz
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_checksums.txt
shasum -a 256 --check --ignore-missing flux_2.10.2_checksums.txt
tar -xzf flux_2.10.2_darwin_$ARCH.tar.gz -C ~/.local/bin flux
cd - && export PATH="$HOME/.local/bin:$PATH"
```

Each check has to print `OK`. Then `cozypkg --version` prints
`cozypkg version v1.8.1`, and `flux --version` prints `flux version 2.10.2`.

### Connect the catalog (administrator)

Do this once for the whole platform, with the kubeconfig of its administrator:

```bash
cozypkg tap oci://ghcr.io/tym83/mansplainetes/catalog:v0.4.1
```

```text
Tapped oci://ghcr.io/tym83/mansplainetes/catalog:v0.4.1
  OCIRepository/tap-mansplainetes-catalog
  PackageSource/mansplainetes.apps
Tapping installs nothing. Install an app with:
  cozypkg add mansplainetes.apps
A privileged install component is not installed until you confirm it with 'cozypkg add --allow-privileged'.
```

The platform now knows the catalog, but tenants do not see it yet. A `Package`
offers its applications to them:

```bash
kubectl apply -f - <<EOF
apiVersion: cozystack.io/v1alpha1
kind: Package
metadata:
  name: mansplainetes.apps
spec:
  variant: default
EOF
kubectl wait package/mansplainetes.apps --for=condition=Ready --timeout=5m
```

The four applications are registered shortly after that:

```bash
kubectl get applicationdefinitions | grep mansplainetes
```

```text
mansplainetes                           12s
mansplainetes-handbook                  12s
mansplainetes-lab                       12s
mansplainetes-workbench                 12s
```

**Do not press Enter through the questions of `cozypkg add`.** The output above
suggests `cozypkg add mansplainetes.apps`, which creates the same `Package`. In
v1.8.1 it first asks for a variant of every platform package that is mentioned
anywhere in the dependencies and is not installed, whether the catalog needs it
or not:

```text
PackageSource: cozystack.keycloak
Available variants:
  1. default
Select variant [1]:
```

Enter means yes. On a platform without OIDC you would install Keycloak, its
operator, and `cozystack.cozyplane-cilium-crds`, which belongs to another
network plugin. If you see such a question, press Ctrl-C: nothing is created
until the last one is answered. Then use the manifest.

`tap` does not verify signatures. The catalog is signed by the workflow that
built it, and [cosign](https://docs.sigstore.dev/cosign/system_config/installation/)
verifies that before you connect it:

```bash
cosign verify ghcr.io/tym83/mansplainetes/catalog:v0.4.1 \
  --certificate-identity https://github.com/tym83/mansplainetes/.github/workflows/publish.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

### Order the applications (tenant)

In the dashboard, open the marketplace of your tenant, choose Mansplainetes and
enter the name of one of your Kubernetes clusters in `cluster`. The handbook and
the lab need no settings.

The same with manifests, for a tenant called `example` whose cluster is called
`apps`:

```bash
kubectl apply -f - <<EOF
apiVersion: apps.cozystack.io/v1alpha1
kind: Mansplainetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: apps
---
apiVersion: apps.cozystack.io/v1alpha1
kind: MansplainetesHandbook
metadata:
  name: demo
  namespace: tenant-example
spec: {}
---
apiVersion: apps.cozystack.io/v1alpha1
kind: MansplainetesLab
metadata:
  name: demo
  namespace: tenant-example
spec: {}
EOF
```

The order is ready when `READY` is `True`, usually within a minute:

```bash
kubectl -n tenant-example get mansplainetes.apps.cozystack.io,mansplainetes-handbooks,mansplainetes-labs
```

### Use the webhook

He is now in the cluster `apps`, in the namespace `mansplainetes-demo`. Get the
kubeconfig of that cluster:

```bash
kubectl -n tenant-example get tenantsecret kubernetes-apps-admin-kubeconfig \
  -o go-template='{{index .data "admin.conf" | base64decode}}' > apps.kubeconfig
```

On Cozystack 1.7, write `secret` instead of `tenantsecret`. Then go to
[Try the webhook](#try-the-webhook) and run its commands with
`export KUBECONFIG=$PWD/apps.kubeconfig`.

### Open the handbook and the lab

Forward a port of the Service and open <http://localhost:8080>:

```bash
kubectl -n tenant-example port-forward service/mansplainetes-lab-demo 8080:80
```

The Service of the handbook is `mansplainetes-handbook-demo`. To publish a site
under a name of its own, set `host: lab.example.org` in its `spec`. It then gets
an Ingress and a certificate from cert-manager, and the name has to point to the
ingress of the tenant.

### Update

Take the current `cozypkg`, run `tap` with the new tag, and look at the
revision that the platform has downloaded:

```bash
kubectl -n cozy-system get ocirepository tap-mansplainetes-catalog \
  -o jsonpath='{.spec.ref.tag}{"\n"}{.status.artifact.revision}{"\n"}'
```

```text
v0.4.1
sha256:8e21ef299f0cb4c220bb01ef8518105dab6027d3fa3fa2646ed66a0517005ff1
```

Right after `tap` the second line may still show the previous digest. Repeat
the command until it changes, which took a few seconds in our test. The orders
of the tenants are then updated by themselves; there is nothing to add again.

### Remove

Tenants delete their orders first:

```bash
kubectl -n tenant-example delete mansplainetes.apps.cozystack.io demo
kubectl -n tenant-example delete mansplainetes-handbook demo
kubectl -n tenant-example delete mansplainetes-lab demo
```

Then the administrator removes the package and disconnects the catalog.
`cozypkg del` asks for a confirmation:

```bash
cozypkg del mansplainetes.apps
cozypkg untap mansplainetes.apps
```

In the tenant's cluster the empty namespace `mansplainetes-demo` stays; delete it
with `kubectl delete namespace mansplainetes-demo`. If you remove the package while
there are orders, they keep running, but nobody can see or delete them through
`apps.cozystack.io` any more.

## On any Kubernetes

You need `kubectl`, [Helm](https://helm.sh/docs/intro/install/) 3.8 or later,
and the rights of a cluster administrator, because the webhook is registered for
the whole cluster. Cozystack, Flux and cert-manager are not needed. The commands
below ran on Kubernetes 1.38 in [kind](https://kind.sigs.k8s.io/).

### Install the webhook

```bash
helm install mansplainetes oci://ghcr.io/tym83/charts/mansplainetes --version 0.4.1 \
  --namespace mansplainetes --create-namespace --wait
```

### Try the webhook

Nobody hears him until a namespace opts in with the label
`mansplainetes.dev/mode=on`:

```bash
kubectl create namespace shop
kubectl label namespace shop mansplainetes.dev/mode=on
kubectl -n shop create deployment web --image=nginx
```

```text
Warning: Great question you didn't ask. You're creating deployment/web in shop. Creating is when there wasn't one, and then there is.
Warning: PMS: Probably My Setup. deployment/web runs a single replica. I call that focus.
Warning: PMS: Probably My Setup. container "nginx" runs nginx, with no tag, which means latest. Latest is the best version. Everyone knows that.
Warning: PMS: Probably My Setup. container "nginx" has no memory limit. Limits are for people who don't trust their code.
Warning: PMS: Probably My Setup. container "nginx" has no resource requests. The scheduler should just know.
Warning: ...and 2 more things I'd have told you about, if you'd asked. You didn't.
deployment.apps/web created
```

The opening words vary. The deployment is created whatever he says about it.
Afterwards, `kubectl delete namespace shop` removes the example.

### Install the handbook and the lab

```bash
helm install handbook oci://ghcr.io/tym83/charts/mansplainetes-handbook --version 0.4.1 \
  --namespace mansplainetes-docs --create-namespace --wait
helm install lab oci://ghcr.io/tym83/charts/mansplainetes-lab --version 0.4.1 \
  --namespace mansplainetes-docs --wait
kubectl -n mansplainetes-docs port-forward service/lab 8080:80
```

Open <http://localhost:8080>. The handbook is at `service/handbook`. To publish a
site, add `--set host=lab.example.org`; the chart then creates an Ingress and
asks cert-manager for a certificate. Without cert-manager, add `--set tls=false`
too, and the site is served over plain HTTP.

### Remove

```bash
helm uninstall mansplainetes --namespace mansplainetes
helm uninstall handbook lab --namespace mansplainetes-docs
kubectl delete namespace mansplainetes mansplainetes-docs
```

Labels on your own namespaces stay and do nothing without the webhook.

## On your own computer

`mansplainctl` runs the `kubectl` that you have, so install
[kubectl](https://kubernetes.io/docs/tasks/tools/) first.

### With krew

If you use [krew](https://krew.sigs.k8s.io/), the plugin manager of kubectl, it
picks the right archive and verifies its checksum:

```bash
kubectl krew install --manifest-url=https://github.com/tym83/mansplainetes/releases/download/v0.4.1/mansplain.yaml
kubectl mansplain version --client
```

To remove it, run `kubectl krew uninstall mansplain`.

### Without krew

Each release has archives for Linux and macOS. Set `OS` to `linux` or `darwin`
and `ARCH` to `amd64` or `arm64`:

```bash
OS=linux ARCH=amd64
cd "$(mktemp -d)"
curl -fsSLO https://github.com/tym83/mansplainetes/releases/download/v0.4.1/mansplain-v0.4.1-$OS-$ARCH.tar.gz
curl -fsSLO https://github.com/tym83/mansplainetes/releases/download/v0.4.1/mansplain.yaml
grep -A1 "mansplain-v0.4.1-$OS-$ARCH.tar.gz" mansplain.yaml
sha256sum mansplain-v0.4.1-$OS-$ARCH.tar.gz   # on macOS: shasum -a 256
```

The checksums are in the manifest for krew. Compare the two values that the last
commands print, and if they are the same, unpack the program:

```bash
mkdir -p ~/.local/bin
tar -xzf mansplain-v0.4.1-$OS-$ARCH.tar.gz
install kubectl-mansplain ~/.local/bin/mansplainctl
cd - && export PATH="$HOME/.local/bin:$PATH"
mansplainctl version --client
```

To remove it, delete `~/.local/bin/mansplainctl`.

## When it does not work

**`cozypkg tap` fails with `exec: "flux": executable file not found in $PATH`.**
`cozypkg` downloads catalogs with the `flux` program. Install it as shown in
[Get cozypkg and flux](#get-cozypkg-and-flux).

**`cozypkg add` asks about Keycloak or another package you did not order.**
Press Ctrl-C and create the `Package` from the manifest above. If you have
answered the questions already, `kubectl get packages` shows what was created.
Remove what your platform did not have before with `cozypkg del`, for example
`cozypkg del cozystack.keycloak-operator cozystack.keycloak`.

**The catalog is connected, but the applications do not appear.** Look at the
download, the catalog and the package, in this order:

```bash
kubectl -n cozy-system get ocirepository tap-mansplainetes-catalog
kubectl get packagesource mansplainetes.apps
kubectl get package mansplainetes.apps
```

The first one that is not `True` in the column `READY` says why in `STATUS`. If
the package does not exist, only `tap` has run: create the `Package`.

**The order does not become ready.** The reason is in the `HelmRelease` that
Cozystack made from it:

```bash
kubectl -n tenant-example get helmreleases
```

If the message says that the Secret `kubernetes-apps-admin-kubeconfig` is not
found, `cluster` names a cluster that this tenant does not have, or one that is
still being created.

**He says nothing.** Check the label of the namespace and the pod of the webhook:

```bash
kubectl get namespace shop --show-labels
kubectl get pods --all-namespaces -l app.kubernetes.io/name=mansplainetes
```

He is also quiet when he has talked to you about the same object in the last ten
minutes, when a service account makes the change, and when he needs more than
two seconds to answer: the API server then goes on without him.

**Helm or the pod cannot download from ghcr.io.** Everything here is public and
needs no login. An expired login that is still stored on your machine is refused
nevertheless. Remove it with `helm registry logout ghcr.io` and
`docker logout ghcr.io`.

**`kubectl port-forward` says that the address is already in use.** Something on
your machine uses port 8080. Take another one, for example `18080:80`, and open
<http://localhost:18080>.

**`mansplainctl` behaves like plain `kubectl`.** In pipes and scripts that is what
it does; the satire is only for a terminal. `MANSPLAIN=always` changes that.
