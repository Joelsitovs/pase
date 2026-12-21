import { expect, test } from '@playwright/test';
import { loginAs } from './helpers';

async function enableDarkTheme(page: import('@playwright/test').Page): Promise<void> {
  await page.addInitScript(() => {
    localStorage.setItem('pase-theme', 'dark');
  });
}

test.describe('layout móvil compacto', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('la barra superior queda pegada arriba y el menú no estira las secciones', async ({ page }) => {
    await enableDarkTheme(page);
    await loginAs(page, 'Lucía Méndez');
    await expect(page.getByRole('heading', { name: 'Eventos' })).toBeVisible();
    await expect(page.locator('html')).toHaveClass(/dark/);

    const mobileBar = page.locator('.mobile-bar');
    const topbar = page.locator('.topbar');
    await expect(mobileBar).toBeVisible();
    await expect(topbar).toBeVisible();

    const barBox = await mobileBar.boundingBox();
    const crumbBox = await topbar.boundingBox();
    expect(barBox).toBeTruthy();
    expect(crumbBox).toBeTruthy();
    expect(barBox!.y).toBeLessThanOrEqual(1);
    expect(barBox!.height).toBeGreaterThanOrEqual(48);
    expect(barBox!.height).toBeLessThanOrEqual(56);
    expect(crumbBox!.y - (barBox!.y + barBox!.height)).toBeLessThanOrEqual(1);

    await page.getByRole('button', { name: 'Abrir navegación' }).click();
    await expect(page.locator('.shell.nav-open')).toBeVisible();

    const groups = page.locator('.sidebar .nav-group');
    await expect(groups).toHaveCount(3);

    for (let i = 0; i < 3; i += 1) {
      const group = groups.nth(i);
      const label = group.locator('.nav-label');
      const links = group.locator('a');
      const labelBox = await label.boundingBox();
      const firstLinkBox = await links.first().boundingBox();
      expect(labelBox).toBeTruthy();
      expect(firstLinkBox).toBeTruthy();
      expect(labelBox!.height).toBeLessThanOrEqual(22);
      expect(firstLinkBox!.y - (labelBox!.y + labelBox!.height)).toBeLessThanOrEqual(10);

      const linkCount = await links.count();
      for (let j = 0; j < linkCount; j += 1) {
        const itemBox = await links.nth(j).boundingBox();
        expect(itemBox).toBeTruthy();
        expect(itemBox!.height).toBeLessThanOrEqual(40);
        if (j > 0) {
          const prevBox = await links.nth(j - 1).boundingBox();
          expect(itemBox!.y - (prevBox!.y + prevBox!.height)).toBeLessThanOrEqual(8);
        }
      }
    }
  });
});

test.describe('layout escritorio', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('la barra lateral de escritorio mantiene secciones compactas', async ({ page }) => {
    await loginAs(page, 'Lucía Méndez');
    await expect(page.getByRole('heading', { name: 'Eventos' })).toBeVisible();
    await expect(page.locator('.mobile-bar')).toBeHidden();
    await expect(page.locator('.sidebar')).toBeVisible();

    const groups = page.locator('.sidebar .nav-group');
    await expect(groups).toHaveCount(3);
    for (let i = 0; i < 3; i += 1) {
      const group = groups.nth(i);
      const labelBox = await group.locator('.nav-label').boundingBox();
      const firstLinkBox = await group.locator('a').first().boundingBox();
      expect(labelBox).toBeTruthy();
      expect(firstLinkBox).toBeTruthy();
      expect(labelBox!.height).toBeLessThanOrEqual(22);
      expect(firstLinkBox!.y - (labelBox!.y + labelBox!.height)).toBeLessThanOrEqual(10);
    }
  });
});
