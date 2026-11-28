import { describe, expect, it } from 'vitest';
import {
  listPrinters,
  openPdf,
  printPdf,
  savePdf,
} from '@/api/printLocal';

describe('printLocal outside the Tauri runtime', () => {
  it('rejects listPrinters with a clear desktop-only message', async () => {
    await expect(listPrinters()).rejects.toThrow('桌面客户端');
  });

  it('rejects printPdf with a clear desktop-only message', async () => {
    await expect(printPdf('JVBERi0=', 'invoice.pdf')).rejects.toThrow(
      '桌面客户端',
    );
  });

  it('rejects openPdf with a clear desktop-only message', async () => {
    await expect(openPdf('JVBERi0=', 'invoice.pdf')).rejects.toThrow(
      '桌面客户端',
    );
  });

  it('rejects savePdf with a clear desktop-only message', async () => {
    await expect(savePdf('JVBERi0=', 'invoice.pdf')).rejects.toThrow(
      '桌面客户端',
    );
  });
});
