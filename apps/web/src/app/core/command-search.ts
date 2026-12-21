import Fuse from 'fuse.js';

export interface CommandItem {
  id: string;
  kind: 'evento' | 'zona' | 'puerta' | 'acción';
  title: string;
  subtitle: string;
  route?: string;
  action?: string;
}

export function searchCommands(items: CommandItem[], query: string): CommandItem[] {
  const q = query.trim();
  if (!q) {
    return items.slice(0, 12);
  }
  const fuse = new Fuse(items, {
    keys: ['title', 'subtitle', 'kind'],
    threshold: 0.28,
    ignoreLocation: true,
  });
  return fuse.search(q).map((hit) => hit.item).slice(0, 12);
}
