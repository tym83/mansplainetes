# Mansplainetes

`mansplainctl` is `kubectl` with a colleague you did not ask for. He explains
your own commands back to you, takes credit for everything that works, blames
your emotions for everything that doesn't, and runs a PMS detector on every
failure. The detector always fires. PMS stands for *Probably My Setup*,
and the line after it admits that part is true.

The joke is on him.

To install him on your computer, in a cluster or in Cozystack, see
[INSTALL.md](INSTALL.md).

```text
$ mansplainctl get pods -n shop
As a senior engineer, `get` is for getting things. You're getting pods. Think of pods as little boxes, but for the cloud.
By the way, it's pronounced koo-ber-NET-eez. No offense.
NAME                        READY   STATUS    RESTARTS   AGE
api-5d585455bf-44xsx        1/1     Running   0          51m
...
You're welcome.

$ mansplainctl get pods -n shop
...
Glad you finally came around to my idea.

$ mansplainctl delete deploy/nope -n shop
Well, actually, deleting deployments? Bold. When I delete things, I usually think about it first. Just a tip.
Error from server (NotFound): deployments.apps "nope" not found
Have you tried not being so stressed about it?
Running PMS detector... detected: PMS.
PMS: Probably My Setup. Turns out I told you the wrong name. Confidently.
Anyway. Deep breaths.
```

## What he does

- **Explains your command back to you** before it runs, with an opener such as
  "Well, actually," or "Not to mansplain, but".
- **Interrupts** long commands ("Whoa, whoa. One flag at a time, champ.").
- **Corrects your pronunciation** of Kubernetes, which you did not say out loud.
- **Takes credit** when a command works, and when you run something that
  already worked, remembers it as his idea.
- **Is "just being friendly"** now and then, with far too many emoji:
  "hiii 🙈 We should pair on your namespace sometime. Just the two of us. 🥂😏😏☕",
  then "...you there? 🥺👉👈" when you don't answer. Each of these lines ends
  with a way out: a hint to report him.
- **Reviews your YAML, writes his own performance review and explains your own
  objects to you**, if you ask. See [below](#his-own-commands).
- **Blames your emotions** when a command fails, runs the PMS detector, and
  then the real cause comes out: the RBAC he wrote from memory, the token he
  gave you that expired, the kubeconfig he pointed at his laptop.

## His own commands

Four commands are his. What they print on stdout is true and useful by itself;
he comments on stderr, and only at a terminal, so in a pipe you get the facts
without him.

### `review`: he looks at your YAML

```text
$ mansplainctl review -f shop/
Before you apply that, let a professional read it. That's me.
shop/scaling.yaml:5: high: horizontalpodautoscaler/web: scales on CPU utilization, but container "web" of deployment/web (shop/web.yaml:16) has no cpu request, and utilization is a percentage of the request [hpa-no-cpu-request]
    Fix: Set resources.requests.cpu on that container. Until then the autoscaler cannot compute the metric.
    A percentage of nothing. I put one in every slide.
shop/web.yaml:17: medium: deployment/web: container "web" runs nginx, with no tag, which means latest [floating-tag]
    Fix: Pin a version tag or a digest, so that every node runs the same image and a rollback has something to go back to.
    Latest is the best version. Everyone knows that.
shop/web.yaml:32: high: service/web: its selector (app=website) matches no pods defined in these files [service-no-target]
    Fix: Make the selector match the labels in the workload's spec.template.metadata.labels. If the pods are defined elsewhere, check it there.
    It's talking and nobody is listening. That has never happened to me.
...
3 objects in 2 files: 4 high, 4 medium, 3 low.
I'd have caught these before writing them. You're welcome.
```

He reads files, directories (`-R` for subdirectories) and stdin (`-f -`), and
never contacts a cluster. Every finding has a file, a line, a severity, a rule
name and a fix. The condescension is his; the findings are not opinions:

| Severity | Rules |
| --- | --- |
| high | `privileged`, `host-path` (writable), `host-namespace` (PID, IPC), `dangerous-capability`, `plaintext-secret`, `wildcard-rbac`, `removed-api`, `duplicate-object`, `selector-mismatch`, `service-no-target`, `service-port-missing`, `hpa-no-target`, `hpa-no-cpu-request`, `pdb-blocks-drain` |
| medium | `floating-tag`, `no-memory-limit`, `no-requests`, `no-cpu-request`, `no-memory-request`, `runs-as-root`, `host-path` (read-only), `host-namespace` (network), `hpa-fights-replicas`, `ingress-no-service`, `pdb-no-target`, `no-readiness-probe` (behind a Service) |
| low | `single-replica`, `no-disruption-budget`, `no-liveness-probe`, `no-readiness-probe`, `deprecated-api` |

References are checked inside the set you give him: a Service whose selector
matches no pods, an autoscaler or an Ingress that points at nothing. When he
cannot read one of the files, he skips these checks, because the missing
object may be in it. Environment variables that hold a credential are named,
and their values are never printed.

When there is nothing wrong, he finds something anyway, then says that it is
only his taste and that nothing needs to change.

`-o json` prints the findings and nothing of him. The exit code is 0 unless
you ask for more, so in CI use `--fail-on`:

```bash
helm template . | mansplainctl review -f - --fail-on high   # exit code 2 on a high finding
```

Exit code 1 means that something could not be read.

### `brag`: his year

```text
$ mansplainctl brag
MY YEAR, by me.
- Looked at things 2 times. Mostly so nobody else had to.
- Personally delivered `set`, 2 times.
- Shipped 1 change. Single-handedly, if you don't count the hands.
- Described things 1 time. People tell me I'm very descriptive.
- Ran 1 rollout command, and I pretty much invented the word.
- Supported a stressed colleague who typed too emotionally 2 times.
Overall rating: exceeds expectations. Reviewed by: me.
Areas for improvement: other people.
Proposed next step: a title with "principal" in it.
What was counted, 2025-12-30 to 2026-12-29:
  VERB             WORKED   FAILED
  get                   2        1
  set                   2        0
  apply                 1        0
  delete                0        1
  describe              1        0
  rollout               1        0
  scale                 1        0
  total                 8        2
Days in use: 1. Counting since: 2026-12-29. Busiest: 2026-12-29, with 10 commands.
You typed all of them. "Failed" means that kubectl exited with an error code.
```

Commands that worked are his achievements, and commands that failed are your
emotions. Below his self-assessment come the numbers it is made of, for the
last 365 days; `-o json` prints only those. Commands are counted while he is
talking to you, so scripts and pipes are not in there, and neither are
commands you stopped with Ctrl-C.

### `mentor`: he explains your own object to you

```text
$ mansplainctl mentor deployment/web
This may be a bit advanced for you. Whoever set it up clearly had a plan. Take notes.
Not to mansplain, but a Deployment deploys. It's in the name. It keeps copies running, and copies means more than one. Usually.
What it is:    deployment/web in shop, created less than a minute ago
What it runs:  container web, image nginx:1.29-alpin, port 80
Looked after:  Kubernetes itself keeps its pods running; nothing owns the deployment
Traffic from:  service/web
Right now:     3 of 4 replicas ready, 2 on the latest revision
               pod web-556bf4b9ff-spbkz, container web: waiting, ImagePullBackOff
               pod web-556bf4b9ff-w8fsc, container web: waiting, ImagePullBackOff
Interesting, it says here that you changed it yourself. Anyway, as I was explaining:
Changed by:    kubectl-set on 2026-12-29 11:05 UTC (spec.template); kubectl-client-side-apply on 2026-12-29 11:05 UTC (metadata.annotations, metadata.labels, spec.progressDeadlineSeconds and 4 more); kubectl (spec.replicas). You ran `set` that day in a session with him, so the change by kubectl-set is probably yours
Any questions? I'll ask them for you.
```

He runs `kubectl get` and nothing else, with your connection flags
(`--context`, `--as` and so on). The facts are what the object runs, what owns
it, which Services send it traffic, what state it is in and who changed it.
Values of Secrets are never shown.

`managedFields` record the tool that made a change, not the person. He takes a
change for yours when it was made with a kubectl verb that you ran
successfully in a session with him on the same day, and the output says that
this is what the conclusion rests on. Then he explains the object to you as if
you had never seen it.

### `bingo`: a card of his habits

```text
$ mansplainctl bingo
Is this about me? For the record, it's pronounced BEEN-go.
+--------------+--------------+--------------+--------------+--------------+
| [X]          | [X]          | [X]          | [X]          | [ ]          |
| Corrected    | Gave you the | "Not to      | A tip on how | Told you to  |
| how you say  | wrong name   | mansplain,   | to delete    | calm down    |
| Kubernetes   |              | but"         |              |              |
+--------------+--------------+--------------+--------------+--------------+
| [ ]          | [X]          | [X]          | [X]          | [X]          |
| Pointed you  | Your idea    | Took credit  | "Told you."  | Reviewed     |
| at his       | became his   | for your     |              | your YAML    |
| laptop       | idea         | command      |              |              |
+--------------+--------------+--------------+--------------+--------------+
| [X]          | [X]          | [X]          | [X]          | [X]          |
| Put your     | "Well,       | Introduced   | "As a senior | Explained a  |
| work in his  | actually,"   | himself.     | engineer,"   | verb he      |
| review       |              | Nobody asked |              | didn't know  |
+--------------+--------------+--------------+--------------+--------------+
| [ ]          | [X]          | [ ]          | [X]          | [X]          |
| Texted       | "Just being  | Interrupted  | Found fault  | Explained    |
| twice, no    | friendly"    | you          | with nothing | your object  |
| reply        |              |              | wrong        | to you       |
+--------------+--------------+--------------+--------------+--------------+
| [X]          | [ ]          | [X]          | [X]          | [X]          |
| Blamed your  | Wrote the    | Invented     | Ran the PMS  | "You're      |
| mood         | RBAC from    | rollouts     | detector     | welcome."    |
|              | memory       |              |              |              |
+--------------+--------------+--------------+--------------+--------------+
20 of 25 squares closed.
BINGO: the third row, the fourth column, a diagonal.
That is enough for a complaint: mansplainctl report
```

A square closes when he has said the thing to you in a session of yours. The
squares are dealt at random; `--new` deals another card. Once a line is
complete, he suggests the next step: `mansplainctl report`.

## Reporting him

Whenever you have had enough, file a complaint, with or without details:

```text
$ mansplainctl report he asked about my namespace again
HR has received your report. He has been moved to the team that maintains the legacy Jenkins,
and he will not bother you personally again. He will keep explaining things, because HR says
that is "just his style".

$ mansplainctl report
Second report received. HR has let him go. It's quiet now. kubectl will just run.
```

After the first report he stops hitting on you. After the second he is gone,
and `mansplainctl` is plain `kubectl`. If the report cannot be saved, he
says so, exits non-zero, and nothing happens to him.

His own commands outlive him, without him in them. `review` and `mentor` print
the same facts, `review -o json` does not change at all, `brag` shows the
statistics up to the day he left, and `bingo` shows the card as he left it.
Nothing is counted any more.

`report`, `review`, `brag`, `mentor` and `bingo` are his only as the first
argument. That shadows kubectl plugins with these names; reach them with
`MANSPLAIN=off mansplainctl review ...`.

## Install

[INSTALL.md](INSTALL.md) describes every way: `mansplainctl` on your computer, the
webhook on any Kubernetes, and the applications in Cozystack. In short:

As a kubectl plugin, with [krew](https://krew.sigs.k8s.io/):

```bash
kubectl krew install --manifest-url=https://github.com/tym83/mansplainetes/releases/latest/download/mansplain.yaml
kubectl mansplain get pods
```

Every release carries its own `mansplain.yaml` with the checksums filled in;
`plugins/mansplain.yaml` in the repository is the template it is made from.
As a plugin he names himself `kubectl mansplain` in his hints, so the
complaint is `kubectl mansplain report`. The plugin runs the real `kubectl`
from your PATH and behaves exactly like `mansplainctl` below.

Or as a standalone binary:

```bash
go install github.com/tym83/mansplainetes@latest
alias kubectl=mansplainetes   # if you really want the full experience
```

The binary is called `mansplainetes` when installed this way; build it as
`mansplainctl` with `go build -o mansplainctl .`.

## It never breaks anything

- kubectl runs unchanged, with your arguments, stdin and stdout. Exit codes pass through.
- Apart from the answer to `report`, he only ever talks on stderr, and only when stderr is
  a terminal (`2>/dev/null` is not one), so pipes, scripts and CI are untouched. When he is silent,
  kubectl gets your stderr directly, so it and its credential plugins still
  see a terminal.
- SIGINT, SIGTERM and SIGHUP are passed on to kubectl. If kubectl is killed
  by a signal, the exit code is 128 plus the signal number, as in a shell.
- He refuses to run himself: if `kubectl` in your PATH is actually
  `mansplainctl`, he says so and exits instead of looping.
- Calls nested inside him (a plugin that runs kubectl, which is him again)
  are always silent.

## Settings

| Variable | Effect |
| --- | --- |
| `MANSPLAIN=off` | Silences him completely. `mansplainctl` is plain `kubectl`, and his own commands go to kubectl too. |
| `MANSPLAIN=always` | Makes him talk even into a pipe. |
| `MANSPLAIN_ADVANCES=off` | He still explains, but never "just to be friendly". |
| `MANSPLAIN_KUBECTL` | Path or name of the real kubectl. |
| `MANSPLAIN_SEED` | Fixes his random choices, for tests and screenshots. |

The first time he talks, he introduces himself once: that this is satire,
that the joke is on him, and how to report or silence him.

## What he keeps

Everything lives in `mansplainetes/` in your user cache directory
(`$XDG_CACHE_HOME` or `~/.cache` on Linux, `~/Library/Caches` on macOS).
Unless he is talking to you, nothing is written but `hr-reports`, and `bingo`
when you ask for a new card:

- `ideas`: SHA-256 hashes of commands that worked, so he can claim them when
  you run them again. Values of sensitive flags and `KEY=VALUE` arguments
  (tokens, passwords, keys, `--from-literal`) are blanked out before hashing.
  No command text is stored, and only the latest 1000 are kept.
- `hr-reports`: one line per report, with whatever you wrote after
  `mansplainctl report`.
- `counters`: how many commands worked and how many failed, by day and by
  kubectl verb: `{"days":{"2026-12-29":{"get":{"ok":5,"failed":1}}}}`. Anything
  that is not one of kubectl's own verbs, such as a plugin or a typing mistake,
  is counted as `other`. There are no arguments, object names or namespaces in
  it, and days older than 365 days are dropped.
- `bingo`: the number the card was dealt from, and for each of his habits the
  day you first saw it.
- `introduced`: an empty file that means he has introduced himself.

## Server mode

He also comes as an admission webhook, for everyone who changes things in a
namespace, whatever client they use: kubectl, k9s, Lens, Argo CD. He talks
through admission warnings, the `Warning:` lines every client already
shows, and always allows the request, so the cluster behaves exactly as it
would without him:

```text
$ kubectl -n shop apply -f web.yaml
Warning: Well, actually, you're creating deployment/web in shop. Creating is when there wasn't one, and then there is.
Warning: PMS: Probably My Setup. deployment/web runs a single replica. I call that focus.
Warning: PMS: Probably My Setup. container "web" has no memory limit. Limits are for people who don't trust their code.
deployment.apps/web created
```

The PMS detector here goes by facts the object itself shows: no memory
limit, no resource requests, an image with no tag or `:latest` and no
digest, no readiness or liveness probe, a single replica. On an update he
re-narrates which fields changed and takes credit for a new replica count
or image.

```bash
helm install mansplainetes oci://ghcr.io/tym83/charts/mansplainetes \
  --namespace mansplainetes --create-namespace
kubectl label namespace shop mansplainetes.dev/mode=on
```

It is off until a namespace is labelled. Nodes, controllers and service
accounts never hear him (service accounts can be opted in), system
namespaces, leases, events and Secrets are never looked at, and the same
object is mansplained to the same person at most once in 10 minutes. The
webhook has `failurePolicy: Ignore` and no access to the API server. Details
are in the [chart README](charts/mansplainetes/README.md).

## Install in Cozystack

[Cozystack](https://cozystack.io) can install the webhook into the Kubernetes
clusters of its tenants, together with the handbook and a lab with six
exercises. An administrator connects the catalog once, starting with v0.4.0:

```bash
cozypkg tap oci://ghcr.io/tym83/mansplainetes/catalog:v0.4.2
```

and creates a `Package`, as [INSTALL.md](INSTALL.md#connect-the-catalog-administrator)
shows.

A tenant then orders `Mansplainetes` in the dashboard and names one of its
clusters. In that cluster:

```text
$ kubectl label namespace catalog-shop mansplainetes.dev/mode=on
namespace/catalog-shop labeled
$ kubectl -n catalog-shop create deployment web --image=nginx
Warning: Not to mansplain, but you're creating deployment/web in catalog-shop. Creating is when there wasn't one, and then there is.
Warning: PMS: Probably My Setup. deployment/web runs a single replica. I call that focus.
...
deployment.apps/web created
```

The [catalog README](marketplace/README.md) has the settings and what happens
when the webhook breaks. The lab is also
[on GitHub Pages](https://tym83.github.io/mansplainetes/lab/): it runs
`mansplainctl` in your browser on a simulated cluster.

## On a booting node

[kuberoot](https://github.com/kuberoot-dev/kuberoot) builds Kubernetes
distributions that boot straight on hardware, with `kinit` as PID 1. The
Mansplainetes distribution is kuberoot's edge distribution with one more
service, `mansplainetes-boot`, started first on every node. It reads the
node's services from kinit's control socket (only `GET /v1/services`) and
narrates the boot on the console as it happens:

```text
mansplainetes: a satire of mansplaining. He is the joke, not you.
He will now narrate this node's boot from kinit's own service list, and take credit for it.
Well, actually, the service containerd is running now, pid 412. That was my idea.
kubelet is waiting for what it depends on. Patience. I have plenty.
kubelet exited (exit status 1), restart #1. It's just being emotional. Running PMS detector... detected: PMS.
PMS: Probably My Setup. I wrote its flags from memory.
kubelet is back up after 1 restarts. See? I fixed it.
All 6 services are running, 1m14s after power-on. You're welcome.
```

Service names, states, PIDs, restart counts and exit reasons are kinit's;
the credit and the confessions are his. He keeps quiet on installer media,
never exits (kinit would count that as a restart), and `MANSPLAIN=off` in
the service's environment silences him. Nothing in kuberoot's core changes:
`distro/kuberoot/mansplainetes` holds the profile overlay and the image
hook, and `hack/kuberoot.sh` builds it with kuberoot's own `hack/hetzner.sh`
at the commit in `.upstream-version`:

```bash
hack/kuberoot.sh build amd64
hack/kuberoot.sh media amd64
```

## See also

- [Kyvernetria](https://github.com/tym83/kyvernetria), the serious-with-a-wink
  sibling: a Kubernetes distribution built on verified research instead of
  confidence.
- [Misogynetes](https://github.com/tym83/misogynetes): `misogynectl`, kubectl
  that behaves exactly the way misogynists think women behave.

## License

Apache License 2.0.
