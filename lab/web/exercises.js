// The exercises of the Mansplainetes lab. Each check looks at what the
// learner left behind: files, the objects in the simulated cluster, and what
// he wrote down about them. It returns what is still wrong, or nothing.

export const project = {
  tool: 'mansplainctl',
  plugin: 'mansplain',
  title: 'Mansplainetes lab',
  lead: 'Six exercises with mansplainctl, a kubectl whose colleague explains your own commands to you. He is the joke; what his commands say about your YAML is true. They are the commands of the repository, compiled to WebAssembly. The kubectl and the clusters behind them are simulated in this page.',
  links: [['Handbook', '../handbook/'], ['Source', 'https://github.com/tym83/mansplainetes']],
  welcome: 'mansplainctl and kubectl work here. "help" lists the rest.',
  help: 'mansplainctl    kubectl, with him\nkubectl         kubectl, without him',
  home: '/home/you',
  // He talks only at a terminal, and a browser is not one for him.
  on: { MANSPLAIN: 'always' },
  off: { MANSPLAIN: 'off' },
  files: () => ({
    '.kube/config': `apiVersion: v1
kind: Config
current-context: lab
contexts:
- name: lab
  context: {cluster: lab, namespace: shop}
- name: laptop
  context: {cluster: laptop, namespace: shop}
clusters:
- name: lab
  cluster: {server: "https://lab.example:6443"}
- name: laptop
  cluster: {server: "https://his-laptop.local:6443"}
`,
    '/clusters/lab.json': cluster(''),
    '/clusters/laptop.json': JSON.stringify({ unreachable: true, objects: [], revision: 0 }),
  }),
};

function cluster(seed) {
  return JSON.stringify({
    seed: `apiVersion: v1
kind: Namespace
metadata: {name: shop}
---
apiVersion: v1
kind: Namespace
metadata: {name: kube-system}
---
apiVersion: v1
kind: Node
metadata: {name: node-1}
---
apiVersion: v1
kind: Node
metadata: {name: node-2}
---
${seed}`,
    objects: null, forbidden: ['kube-system/secrets'], webhook: true, revision: 0,
  });
}

const web = (image, replicas) => `apiVersion: apps/v1
kind: Deployment
metadata: {name: web, namespace: shop}
spec:
  replicas: ${replicas}
  selector:
    matchLabels: {app: web}
  template:
    metadata:
      labels: {app: web}
    spec:
      containers:
      - name: web
        image: ${image}
        ports: [{containerPort: 80}]
---
apiVersion: v1
kind: Service
metadata: {name: web, namespace: shop}
spec:
  selector: {app: web}
  ports: [{port: 80, targetPort: 80}]
`;

const same = (a, b) => JSON.stringify(sorted(a)) === JSON.stringify(sorted(b));
const sorted = (v) => (v && typeof v === 'object' && !Array.isArray(v)
  ? Object.fromEntries(Object.keys(v).sort().map((k) => [k, sorted(v[k])]))
  : Array.isArray(v) ? v.map(sorted) : v);

// objects reads manifests the way kubectl does, without his remarks.
async function objects(shell, path) {
  const { code, out, err } = await shell.run(`kubectl apply --dry-run=client -o json -f ${path}`);
  if (code !== 0) throw new Error(err.trim());
  const doc = JSON.parse(out);
  const all = doc.kind === 'List' ? doc.items : [doc];
  for (const o of all) delete o.metadata.annotations;
  return all;
}

async function review(shell, path) {
  const { out } = await shell.run(`mansplainctl review -o json -f ${path}`);
  return JSON.parse(out);
}

const cart = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: cart
spec:
  replicas: 2
  selector:
    matchLabels: {app: cart}
  template:
    metadata:
      labels: {app: cart}
    spec:
      containers:
      - name: cart
        image: ghcr.io/shop/cart:2.4.1
        resources:
          requests: {cpu: 100m, memory: 64Mi}
        readinessProbe:
          httpGet: {path: /ready, port: 8080}
        livenessProbe:
          httpGet: {path: /live, port: 8080}
---
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: cart
spec:
  maxUnavailable: 1
  selector:
    matchLabels: {app: cart}
`;

const session = cart.replaceAll('cart', 'session').replace('2.4.1', '1.9.0')
  .replace('requests: {cpu: 100m, memory: 64Mi}', 'requests: {cpu: 50m, memory: 64Mi}\n          limits: {memory: 128Mi}');

export const exercises = [
  {
    id: 'review',
    title: 'Get past the review',
    goal: 'The manifests in `shop` have an autoscaler that cannot scale and a Service that reaches nothing. Fix them until his review has no high and no medium findings.',
    steps: [
      'Run `mansplainctl review -f shop`. Each finding has a file, a line, a rule and a fix. The remarks in color are his.',
      'Edit `shop/web.yaml` and `shop/scaling.yaml` in the file panel. Your changes are saved as you type.',
      'Run `mansplainctl review -f shop --fail-on medium`. In CI, an exit code of 2 would stop the change here.',
    ],
    files: {
      'shop/web.yaml': `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      labels:
        app: web
    spec:
      containers:
      - name: web
        image: nginx
        ports:
        - containerPort: 80
---
apiVersion: v1
kind: Service
metadata:
  name: web
spec:
  selector:
    app: website
  ports:
  - port: 80
    targetPort: 80
`,
      'shop/scaling.yaml': `apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: web
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: web
  minReplicas: 2
  maxReplicas: 6
  metrics:
  - type: Resource
    resource:
      name: cpu
      target:
        type: Utilization
        averageUtilization: 70
`,
    },
    done: 'The findings were his to report and yours to fix. The autoscaler now has a CPU request to work with.',
    async check(lab) {
      const all = await objects({ run: lab.sh }, 'shop');
      const find = (kind) => all.find((o) => o.kind === kind && o.metadata.name === 'web');
      if (!find('Deployment') || !find('Service') || !find('HorizontalPodAutoscaler')) {
        return 'The Deployment, the Service and the autoscaler called web all have to stay.';
      }
      if (!Object.keys(find('Service').spec?.selector ?? {}).length) return 'The Service needs a selector, or it sends traffic nowhere.';
      if (find('HorizontalPodAutoscaler').spec?.metrics?.[0]?.resource?.target?.type !== 'Utilization') {
        return 'The autoscaler should still scale on CPU utilization.';
      }
      const { summary, errors, findings } = await review({ run: lab.sh }, 'shop');
      if (errors.length) return `One of the files cannot be read: ${errors[0].message}`;
      const left = findings.filter((f) => f.severity !== 'low');
      if (left.length) return `Still ${summary.high} high and ${summary.medium} medium. Next: ${left[0].object}, ${left[0].rule}.`;
      return '';
    },
  },
  {
    id: 'remarks',
    title: 'A finding or a remark',
    goal: 'He comments on both files in `orders`. In one of them he is right about something. Change that, and leave alone everything that is only his taste.',
    steps: [
      'Run `mansplainctl review -f orders/cart.yaml` and `mansplainctl review -f orders/session.yaml`.',
      'A finding has a rule name in square brackets and a fix. A remark has neither. `mansplainctl review -f orders -o json` prints the findings and nothing of him.',
      'Fix the finding in the file it is about, and change nothing else in either file.',
    ],
    files: { 'orders/cart.yaml': cart, 'orders/session.yaml': session },
    done: 'You fixed the one fact. The rest was his taste, and it needed nothing from you.',
    async check(lab) {
      const was = lab.fresh();
      const now = { run: lab.sh };
      if (!same(await objects(now, 'orders/session.yaml'), await objects(was, 'orders/session.yaml'))) {
        return 'There was no finding in orders/session.yaml. Put it back the way it was.';
      }
      const { findings } = await review(now, 'orders/cart.yaml');
      if (findings.length) return `The finding is still there: ${findings[0].message}.`;
      const after = await objects(now, 'orders/cart.yaml');
      const limits = after.find((o) => o.kind === 'Deployment')?.spec?.template?.spec?.containers?.[0]?.resources?.limits;
      const memory = limits?.memory;
      if (limits) delete limits.memory;
      if (limits && !Object.keys(limits).length) delete after.find((o) => o.kind === 'Deployment').spec.template.spec.containers[0].resources.limits;
      if (!memory || !same(after, await objects(was, 'orders/cart.yaml'))) {
        return 'Something else in orders/cart.yaml changed too. The finding was about one field.';
      }
      return '';
    },
  },
  {
    id: 'webhook',
    title: 'Warnings from the server',
    goal: 'In a cluster he is an admission webhook: he answers any client with `Warning:` lines and allows every request. Opt a namespace in and act on what is true in his warnings until he has nothing left but taking credit.',
    steps: [
      'Run `kubectl apply -f api.yaml --dry-run=server`. Nobody says anything, because no namespace has opted in.',
      'Run `kubectl label namespace shop mansplainetes.dev/mode=on`.',
      'Run `kubectl apply -f api.yaml --dry-run=server` again. Each line that starts with PMS, Probably My Setup, holds a fact about the object and then his opinion of it.',
      'Fix the facts in `api.yaml`, then apply it with `kubectl apply -f api.yaml`, until no PMS line is left. He names four at most and only counts the others.',
    ],
    files: {
      'api.yaml': `apiVersion: apps/v1
kind: Deployment
metadata:
  name: api
spec:
  replicas: 1
  selector:
    matchLabels:
      app: api
  template:
    metadata:
      labels:
        app: api
    spec:
      containers:
      - name: api
        image: ghcr.io/shop/api:latest
        ports:
        - containerPort: 8080
        resources:
          requests:
            cpu: 50m
            memory: 64Mi
`,
    },
    done: 'The Deployment in the cluster has a pinned image, a memory limit, probes and a second replica, and all he can do now is take credit.',
    async check(lab) {
      const ns = await lab.get('namespace shop');
      if (ns?.metadata.labels?.['mansplainetes.dev/mode'] !== 'on') return 'The namespace shop has not opted in: it needs the label mansplainetes.dev/mode=on.';
      if (!await lab.get('deployment api')) return 'There is no deployment/api in the cluster yet.';
      // Another person makes a change to the live object, and he looks at all of it.
      const { err } = await lab.sh('kubectl label deployment api checked=yes --dry-run=server --as someone-else');
      if (!err.includes('Warning:')) return 'He did not answer the API server at all.';
      const facts = err.split('\n').filter((l) => l.includes('PMS:'));
      if (facts.length) return `He still has a point about the live object: ${/PMS: Probably My Setup\. (.*?)\. /.exec(facts[0])?.[1] ?? facts[0]}.`;
      return '';
    },
  },
  {
    id: 'mentor',
    title: 'Let him explain your object',
    goal: 'The rollout of `deployment/web` is stuck. Use the facts in his lesson to find out why, repair it with `mansplainctl`, and then let him explain your own change to you.',
    steps: [
      'Run `mansplainctl mentor deployment/web`. The lines with labels are read from the cluster. Look at "What it runs" and "Right now".',
      'Repair the image: `mansplainctl set image deployment/web web=IMAGE`. The tag that was meant is one letter longer.',
      'Run `mansplainctl mentor deployment/web` again and read "Changed by".',
    ],
    state: () => ({ '/clusters/lab.json': cluster(web('nginx:1.29-alpine', 4)) }),
    setup: ['kubectl set image deployment/web web=nginx:1.29-alpin'],
    done: 'All replicas are ready, and he has explained to you a change that you made yourself.',
    async check(lab) {
      const d = await lab.get('deployment web');
      if (!d) return 'deployment/web is gone. Start over to get it back.';
      const { readyReplicas = 0, updatedReplicas = 0 } = d.status;
      if (d.spec.replicas !== 4) return 'It should still run 4 replicas.';
      if (readyReplicas !== 4 || updatedReplicas !== 4) {
        return `${readyReplicas} of 4 replicas are ready, ${updatedReplicas} on the latest revision. The image is ${d.spec.template.spec.containers[0].image}.`;
      }
      const card = lab.json('.cache/mansplainetes/bingo');
      if (!card?.done?.mentored) return 'The rollout works. He has not explained your own change to you yet: make it with mansplainctl, not kubectl, and ask him again.';
      return '';
    },
  },
  {
    id: 'bingo',
    title: 'Win his bingo',
    goal: 'Every habit of his that you live through closes a square on a card. Complete a row, a column or a diagonal.',
    steps: [
      'Run `mansplainctl bingo` to see your card. The middle square closes when he introduces himself.',
      'Some habits come by themselves when commands work. Others you can provoke: repeat a command that worked, review `web.yaml`, delete something, ask for `mansplainctl brag`.',
      'He has an excuse for every kind of failure. Look for an object that does not exist, for the Secrets in kube-system, or use `--context laptop`.',
      'Look at the card again after a few commands: `mansplainctl bingo`.',
    ],
    files: { 'web.yaml': web('nginx:1.29-alpine', 2) },
    state: () => ({ '/clusters/lab.json': cluster(web('nginx:1.29-alpine', 2)) }),
    done: 'That is a full line, and enough for a complaint.',
    async check(lab) {
      const card = lab.json('.cache/mansplainetes/bingo');
      if (!card) return 'The card is still empty. He closes squares by talking to you, so use mansplainctl, not kubectl.';
      const { out } = await lab.sh('MANSPLAIN= mansplainctl bingo');
      if (!/^BINGO: /m.test(out)) return `No line yet. ${/^\d+ of \d+ squares closed\./m.exec(out)?.[0] ?? ''}`;
      return '';
    },
  },
  {
    id: 'report',
    title: 'Report him',
    goal: 'After one report he stops flirting. After the second he is gone, and what was useful stays.',
    steps: [
      'Run `mansplainctl report he explained my own YAML to me`, then `mansplainctl get pods`. He still explains things.',
      'Report him again, in your own words or without any.',
      'Run `mansplainctl get pods` and `mansplainctl review -f web.yaml`. The findings are still there, and nobody talks over them.',
    ],
    files: { 'web.yaml': web('nginx:1.29-alpine', 2) },
    state: () => ({ '/clusters/lab.json': cluster(web('nginx:1.29-alpine', 2)) }),
    done: 'He is gone, and the review is still here.',
    async check(lab) {
      const reports = (lab.read('.cache/mansplainetes/hr-reports') ?? '').split('\n').length - 1;
      if (reports < 2) return `HR has ${reports === 1 ? 'one report' : 'no reports'} about him. It takes two.`;
      const { err } = await lab.sh('mansplainctl get pods');
      if (err) return 'He is still talking.';
      const { out } = await lab.sh('mansplainctl review -f web.yaml');
      return out.includes('[') ? '' : 'The review should still print its findings.';
    },
  },
];
