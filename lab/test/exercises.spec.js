// Every check has to fail for the wrong answers and pass for the right one.
import { expect, test } from '@playwright/test';
import { Lab } from './lab.js';

let lab;
test.beforeEach(({ page }) => { lab = new Lab(page); });
test.afterEach(() => { expect(lab.problems).toEqual([]); });

const probes = (port, indent) => `readinessProbe: {httpGet: {path: /, port: ${port}}}
livenessProbe: {httpGet: {path: /, port: ${port}}}
resources: {requests: {cpu: 50m, memory: 64Mi}, limits: {memory: 128Mi}}
`.replace(/^(?=.)/gm, ' '.repeat(indent));

test('review: the findings go away, the objects stay', async () => {
  await lab.open('review');
  await lab.fails(/high/);
  expect(await lab.run('mansplainctl review -f shop')).toContain('[hpa-no-cpu-request]');
  expect(await lab.run('mansplainctl review -f shop --fail-on medium')).toContain('(exit code 2)');

  await lab.edit('shop/web.yaml', (t) => t.replace('image: nginx\n', `image: nginx:1.29-alpine\n${probes(80, 8)}`));
  await lab.fails(/service-no-target|selector/);

  await lab.edit('shop/web.yaml', (t) => t.replace('app: website', 'app: web'));
  await lab.passes();
  expect(await lab.run('mansplainctl review -f shop --fail-on medium')).not.toContain('exit code');

  // Deleting the objects that he complains about is not a fix.
  await lab.edit('shop/scaling.yaml', () => '');
  await lab.fails(/have to stay/);
});

test('remarks: one field changes, nothing else', async () => {
  await lab.open('remarks');
  await lab.fails(/finding is still there/);
  expect(await lab.run('mansplainctl review -f orders/session.yaml')).not.toMatch(/\[[a-z-]+\]/);

  const limit = (t) => t.replace('requests: {cpu: 100m, memory: 64Mi}', 'requests: {cpu: 100m, memory: 64Mi}\n          limits: {memory: 128Mi}');
  await lab.edit('orders/cart.yaml', (t) => limit(t).replace('replicas: 2', 'replicas: 3'));
  await lab.fails(/Something else/);
  await lab.edit('orders/cart.yaml', (t) => t.replace('replicas: 3', 'replicas: 2'));
  await lab.edit('orders/session.yaml', (t) => t.replace('replicas: 2', 'replicas: 3'));
  await lab.fails(/no finding in orders\/session.yaml/);
  await lab.edit('orders/session.yaml', (t) => t.replace('replicas: 3', 'replicas: 2'));
  await lab.passes();
});

test('webhook: the facts in the warnings are fixed in the live object', async () => {
  await lab.open('webhook');
  await lab.fails(/not opted in/);
  expect(await lab.run('kubectl apply -f api.yaml --dry-run=server')).not.toContain('Warning:');
  await lab.run('kubectl label namespace shop mansplainetes.dev/mode=on');
  await lab.fails(/no deployment\/api/);
  expect(await lab.run('kubectl apply -f api.yaml --dry-run=server')).toContain('PMS: Probably My Setup');

  await lab.edit('api.yaml', (t) => t.replace('replicas: 1', 'replicas: 2').replace('api:latest', 'api:1.4.0'));
  await lab.run('kubectl apply -f api.yaml');
  await lab.fails(/still has a point/);

  await lab.edit('api.yaml', (t) => `${t}          limits: {memory: 128Mi}
        readinessProbe: {httpGet: {path: /ready, port: 8080}}
        livenessProbe: {httpGet: {path: /live, port: 8080}}
`);
  await lab.fails(/still has a point/); // the file is right, the cluster is not
  expect(await lab.run('kubectl apply -f api.yaml')).not.toContain('PMS:');
  await lab.passes();
});

test('mentor: the rollout is repaired and explained', async () => {
  await lab.open('mentor');
  await lab.fails(/nginx:1\.29-alpin\b/);
  const lesson = await lab.run('mansplainctl mentor deployment/web');
  expect(lesson).toContain('ImagePullBackOff');
  expect(lesson).toContain('3 of 4 replicas ready');

  await lab.run('mansplainctl set image deployment/web web=nginx:1.30-alpin');
  await lab.fails(/of 4 replicas are ready/);
  await lab.run('mansplainctl set image deployment/web web=nginx:1.29-alpine');
  await lab.fails(/not explained your own change/);
  expect(await lab.run('mansplainctl mentor deployment/web')).toContain('4 of 4 replicas ready');
  await lab.passes();
});

test('bingo: a line wins, a few squares do not', async () => {
  await lab.open('bingo');
  await lab.fails(/still empty/);
  await lab.run('mansplainctl get pods');
  await lab.fails(/No line yet/);
  const provoke = [
    'get pods', 'get pods', 'get deployments', 'review -f web.yaml', 'brag', 'apply -f web.yaml', 'delete pod nope', 'get deployment nope',
    'get secrets -n kube-system', 'get pods --context laptop', 'gte pods', 'mentor deployment/web', 'scale deployment/web --replicas=3',
    'describe deployment web', 'logs deployment/web', 'delete service web', 'get nodes -o wide', 'get pods -A -o wide --show-labels',
  ];
  for (let round = 0; round < 6; round++) {
    for (const line of provoke) await lab.run(`mansplainctl ${line}`);
    if ((await lab.run('mansplainctl bingo')).includes('BINGO')) break;
  }
  await lab.passes();
});

test('report: one report is not enough', async () => {
  await lab.open('report');
  await lab.fails(/no reports/);
  await lab.run('mansplainctl report he explained my own YAML to me');
  await lab.fails(/one report\b/);
  await lab.run('mansplainctl report');
  await lab.passes();
  expect(await lab.run('mansplainctl review -f web.yaml')).toContain('[');
});
