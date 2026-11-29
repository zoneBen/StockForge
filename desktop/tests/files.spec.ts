import { afterEach, describe, expect, it } from 'vitest';
import {
  absoluteFileUrl,
  formatFileSize,
  signedDownloadUrl,
} from '../src/api/files';
import { getServerUrl, setServerUrl } from '../src/api/transport';

const originalServerUrl = getServerUrl();

afterEach(() => {
  setServerUrl(originalServerUrl);
});

describe('product file helpers', () => {
  it('formats human-readable file sizes', () => {
    expect(formatFileSize(0)).toBe('0 B');
    expect(formatFileSize(512)).toBe('512 B');
    expect(formatFileSize(1536)).toBe('1.5 KB');
    expect(formatFileSize(15 * 1024 * 1024)).toBe('15.0 MB');
    expect(formatFileSize(300 * 1024 * 1024)).toBe('300 MB');
  });

  it('prefixes server-relative signed urls', () => {
    setServerUrl('http://example.test:8080/api/v1/');
    expect(absoluteFileUrl('/api/v1/files/7/content?token=abc')).toBe(
      'http://example.test:8080/api/v1/files/7/content?token=abc',
    );
    expect(absoluteFileUrl('api/v1/files/7/content')).toBe(
      'http://example.test:8080/api/v1/files/7/content',
    );
    expect(absoluteFileUrl('https://cdn.example.test/a.png')).toBe(
      'https://cdn.example.test/a.png',
    );
    expect(absoluteFileUrl('')).toBe('');
  });

  it('adds the download flag without dropping the token', () => {
    expect(signedDownloadUrl('http://example.test/api/v1/files/7/content?token=abc')).toBe(
      'http://example.test/api/v1/files/7/content?token=abc&download=1',
    );
  });
});
