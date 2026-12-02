import { describe, expect, it } from 'vitest';
import { colorSchemeFor } from './theme';

describe('colorSchemeFor', () => {
  it('pins light and dark', () => {
    expect(colorSchemeFor('light')).toBe('light');
    expect(colorSchemeFor('dark')).toBe('dark');
  });
  it('follows the system otherwise', () => {
    expect(colorSchemeFor('system')).toBe('light dark');
  });
});
