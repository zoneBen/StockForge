import { afterEach, describe, expect, it } from 'vitest';
import { setLocale, t } from '@/i18n';

describe('i18n', () => {
  afterEach(() => setLocale('zh-CN'));

  it('switches between Chinese and English', () => {
    setLocale('en-US');
    expect(t('nav.dashboard')).toBe('Business board');
    setLocale('zh-CN');
    expect(t('nav.dashboard')).toBe('经营看板');
  });

  it('interpolates placeholders', () => {
    setLocale('zh-CN');
    expect(t('roles.summary', { count: 8, system: 8 })).toBe('8 个角色 · 8 个内置只读');
    setLocale('en-US');
    expect(t('roles.summary', { count: 8, system: 8 })).toBe('8 roles · 8 built-in read-only');
  });
});
