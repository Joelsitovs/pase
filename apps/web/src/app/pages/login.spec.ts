import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { LucideIconProvider, LUCIDE_ICONS, Radio, ShieldCheck, Ticket } from 'lucide-angular';

import { LoginPage } from './login';

describe('LoginPage', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [LoginPage],
      providers: [
        provideRouter([]),
        {
          provide: LUCIDE_ICONS,
          multi: true,
          useValue: new LucideIconProvider({ Radio, ShieldCheck, Ticket }),
        },
      ],
    }).compileComponents();
  });

  it('shows the three demo accounts', async () => {
    const fixture = TestBed.createComponent(LoginPage);
    await fixture.whenStable();
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('Lucía Méndez');
    expect(text).toContain('Carlos Vega');
    expect(text).toContain('Sofía Ruiz');
  });
});
