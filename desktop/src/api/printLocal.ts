import { invoke } from '@tauri-apps/api/core';
import { isTauriRuntime } from './transport';

/**
 * Direct printing through the Rust shell. `window.open` on a PDF blob does not
 * work inside a Tauri WebView, so the desktop build hands the rendered PDF to
 * the operating system instead. Browser development cannot print directly and
 * fails with an explicit message so the UI can offer download/open instead.
 */

const BROWSER_PRINT_MESSAGE =
  '直接打印仅在 StockForge 桌面客户端中可用，请先下载 PDF 后手动打印。';
const BROWSER_DESKTOP_MESSAGE = '该操作仅在 StockForge 桌面客户端中可用。';
const PRINT_FAILED_MESSAGE = 'PDF 操作失败';

function describeInvokeError(error: unknown): string {
  if (typeof error === 'string' && error.trim()) {
    return error;
  }
  if (error instanceof Error && error.message) {
    return error.message;
  }
  return PRINT_FAILED_MESSAGE;
}

/** Lists printers installed on this machine. Sorted by the Rust side. */
export async function listPrinters(): Promise<string[]> {
  if (!isTauriRuntime()) {
    throw new Error(BROWSER_PRINT_MESSAGE);
  }
  try {
    const printers = await invoke<string[]>('list_printers');
    if (!Array.isArray(printers)) {
      return [];
    }
    return printers
      .filter((name): name is string => typeof name === 'string')
      .map((name) => name.trim())
      .filter((name) => name.length > 0);
  } catch (error: unknown) {
    throw new Error(describeInvokeError(error));
  }
}

/**
 * Prints an already-rendered PDF. Copies are baked into the PDF by the render
 * API, so this sends it exactly once. `printer` is omitted to use the system
 * default printer.
 */
export async function printPdf(
  base64: string,
  fileName: string,
  printer?: string,
): Promise<void> {
  if (!isTauriRuntime()) {
    throw new Error(BROWSER_PRINT_MESSAGE);
  }
  const target = printer?.trim() ?? '';
  try {
    await invoke('print_pdf', {
      pdfBase64: base64,
      fileName,
      printer: target ? target : null,
    });
  } catch (error: unknown) {
    throw new Error(describeInvokeError(error));
  }
}

/**
 * Opens an already-rendered PDF with the OS viewer. On Windows the Rust side
 * falls back to a bundled SumatraPDF when no PDF handler is registered.
 */
export async function openPdf(base64: string, fileName: string): Promise<void> {
  if (!isTauriRuntime()) {
    throw new Error(BROWSER_DESKTOP_MESSAGE);
  }
  try {
    await invoke('open_pdf', { pdfBase64: base64, fileName });
  } catch (error: unknown) {
    throw new Error(describeInvokeError(error));
  }
}

/**
 * Saves an already-rendered PDF through the OS save dialog. Resolves to the
 * chosen path, or `null` when the user cancels.
 */
export async function savePdf(
  base64: string,
  fileName: string,
): Promise<string | null> {
  if (!isTauriRuntime()) {
    throw new Error(BROWSER_DESKTOP_MESSAGE);
  }
  try {
    const path = await invoke<string | null>('save_pdf', {
      pdfBase64: base64,
      fileName,
    });
    return typeof path === 'string' && path.trim() ? path : null;
  } catch (error: unknown) {
    throw new Error(describeInvokeError(error));
  }
}
