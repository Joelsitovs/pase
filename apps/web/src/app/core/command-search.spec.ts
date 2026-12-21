import { searchCommands, CommandItem } from './command-search';

describe('searchCommands', () => {
  const items: CommandItem[] = [
    { id: '1', kind: 'evento', title: 'Noche Sonora Madrid 2026', subtitle: 'Madrid' },
    { id: '2', kind: 'zona', title: 'Pista General', subtitle: 'PISTA' },
    { id: '3', kind: 'puerta', title: 'Puerta Pista A', subtitle: 'P-A' },
  ];

  it('returns a short default list when the query is empty', () => {
    expect(searchCommands(items, '').length).toBe(3);
  });

  it('finds events with Fuse.js', () => {
    const hits = searchCommands(items, 'sonora');
    expect(hits[0]?.title).toContain('Noche Sonora');
  });
});
