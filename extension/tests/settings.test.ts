import { describe, expect, it } from 'vitest';
import { DEFAULT_SETTINGS } from '../src/shared/constants';
import { sanitizeSettings } from '../src/shared/storage';

/** v0.4.0：整页译文显示方式（双语对照 / 仅译文）设置解析。 */
describe('sanitizeSettings pageDisplay', () => {
  it('defaults to bilingual', () => {
    expect(DEFAULT_SETTINGS.pageDisplay).toBe('bilingual');
    expect(sanitizeSettings({}).pageDisplay).toBe('bilingual');
    expect(sanitizeSettings({ pageDisplay: 'unknown' }).pageDisplay).toBe('bilingual');
  });

  it('accepts bilingual and translationOnly', () => {
    expect(sanitizeSettings({ pageDisplay: 'bilingual' }).pageDisplay).toBe('bilingual');
    expect(sanitizeSettings({ pageDisplay: 'translationOnly' }).pageDisplay).toBe('translationOnly');
  });

  it('keeps other settings intact', () => {
    const settings = sanitizeSettings({ pageDisplay: 'translationOnly', bilingualStyle: 'inline' });
    expect(settings.pageDisplay).toBe('translationOnly');
    expect(settings.bilingualStyle).toBe('inline');
  });
});
