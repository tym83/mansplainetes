// The page itself: the keyboard, a phone, the files, the shell.
import { expect, test } from '@playwright/test';
import { Lab } from './lab.js';

test('works from the keyboard', async ({ page }) => {
  const lab = new Lab(page);
  await lab.open('report');
  const input = page.getByRole('textbox', { name: 'Command' });
  await input.focus();
  await page.keyboard.type('kubectl get po');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('log')).toContainText('1/1');
  await page.keyboard.press('ArrowUp');
  await expect(input).toHaveValue('kubectl get po');
  await page.keyboard.press('Control+A');
  await page.keyboard.type('cat we');
  await page.keyboard.press('Tab');
  await expect(input).toHaveValue('cat web.yaml');
  await input.fill('');
  await page.keyboard.press('Shift+Tab');
  await expect(page.getByRole('log')).toBeFocused();
  expect(lab.problems).toEqual([]);
});

test('keeps what is done, and starts over', async ({ page }) => {
  const lab = new Lab(page);
  await lab.open('report');
  await lab.run('mansplainctl report; mansplainctl report');
  await lab.passes();
  await page.getByRole('button', { name: 'Start over' }).click();
  await expect(page.getByRole('button', { name: 'Check' })).toBeEnabled();
  await lab.fails(/no reports/);
  await page.reload();
  await expect(page.getByRole('button', { name: /Report him, done/ })).toBeVisible();
});

test('fits a phone', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 });
  const lab = new Lab(page);
  await lab.open('review');
  await lab.run('mansplainctl review -f shop');
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(wide).toBe(0);
});

test('asks no other server for anything', async ({ page, baseURL }) => {
  const others = [];
  page.on('request', (r) => { if (!r.url().startsWith(baseURL)) others.push(r.url()); });
  await new Lab(page).open('mentor');
  expect(others).toEqual([]);
});

test('says what the shell cannot do', async ({ page }) => {
  const lab = new Lab(page);
  await lab.open('review');
  expect(await lab.run('kubectl get pods | grep web')).toContain('no "|"');
  expect(await lab.run('vi shop/web.yaml')).toContain('command not found');
  expect(await lab.run('kubectl get nope')).toContain('the server doesn\'t have a resource type "nope"');
  expect(await lab.run("kubectl get pods -l 'app in (web)'")).toContain('KEY=VALUE');
});
