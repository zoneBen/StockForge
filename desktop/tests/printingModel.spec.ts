import { describe, expect, it } from 'vitest';
import {
  base64ToBytes,
  bindingTargetLabel,
  blankTemplateModel,
  formatBytes,
  parseTemplateModelJson,
  printDocTypeLabel,
  printResultLabel,
  sanitizeFileName,
  templateBlockCount,
  templatePageLabel,
  templateStatusLabel,
  templateStatusTone,
} from '@/features/printing/printingModel';
import type { PrintBinding } from '@/api/types';

function binding(overrides: Partial<PrintBinding> = {}): PrintBinding {
  return {
    id: '1',
    template_id: '2',
    template_code: 'SALES_ORDER',
    template_name: '销售订单',
    doc_type: 'SALES_ORDER',
    partner_id: null,
    partner_type: null,
    priority: 0,
    is_default: true,
    ...overrides,
  };
}

describe('parseTemplateModelJson', () => {
  it('accepts the blank scaffold', () => {
    const result = parseTemplateModelJson(JSON.stringify(blankTemplateModel()));
    expect(result.ok).toBe(true);
    expect(result.model?.schema_version).toBe(1);
  });

  it('rejects malformed JSON', () => {
    const result = parseTemplateModelJson('{ nope');
    expect(result.ok).toBe(false);
    expect(result.error).toContain('JSON');
  });

  it('rejects arrays and non-objects', () => {
    expect(parseTemplateModelJson('[]').ok).toBe(false);
    expect(parseTemplateModelJson('"text"').ok).toBe(false);
  });

  it('requires schema_version 1', () => {
    const model = { ...blankTemplateModel(), schema_version: 2 };
    const result = parseTemplateModelJson(JSON.stringify(model));
    expect(result.ok).toBe(false);
    expect(result.error).toContain('schema_version');
  });

  it('requires page, theme and blocks', () => {
    expect(parseTemplateModelJson('{"schema_version":1}').ok).toBe(false);
    const withoutBlocks = { ...blankTemplateModel(), blocks: undefined };
    expect(parseTemplateModelJson(JSON.stringify(withoutBlocks)).ok).toBe(false);
  });
});

describe('template presentation', () => {
  it('labels paper size and orientation', () => {
    const model = blankTemplateModel();
    model.page = {
      size: 'a5',
      orientation: 'landscape',
      margin: { top: 10, right: 10, bottom: 10, left: 10 },
    };
    expect(templatePageLabel(model)).toBe('A5 · 横向');
  });

  it('counts top-level blocks', () => {
    expect(templateBlockCount(blankTemplateModel())).toBe(2);
    expect(templateBlockCount(null)).toBe(0);
  });

  it('maps template statuses', () => {
    expect(templateStatusLabel('ACTIVE')).toBe('启用');
    expect(templateStatusLabel('inactive')).toBe('停用');
    expect(templateStatusTone('ACTIVE')).toBe('ok');
    expect(templateStatusTone('DRAFT')).toBe('warn');
  });

  it('maps document and log labels', () => {
    expect(printDocTypeLabel('SALES_DELIVERY')).toBe('销售出库');
    expect(printResultLabel('SUCCESS')).toBe('成功');
    expect(printResultLabel('FAILED')).toBe('失败');
  });
});

describe('binding targets', () => {
  it('describes partner, type and default bindings', () => {
    expect(bindingTargetLabel(binding({ partner_id: '9' }))).toBe('指定往来单位');
    expect(
      bindingTargetLabel(binding({ partner_type: 'CUSTOMER', is_default: false })),
    ).toBe('客户类');
    expect(bindingTargetLabel(binding())).toBe('默认绑定');
    expect(bindingTargetLabel(binding({ is_default: false }))).toBe('通用绑定');
  });
});

describe('PDF helpers', () => {
  it('decodes base64 into bytes', () => {
    // "%PDF-" base64
    expect(Array.from(base64ToBytes('JVBERi0='))).toEqual([
      0x25, 0x50, 0x44, 0x46, 0x2d,
    ]);
  });

  it('sanitizes download names', () => {
    expect(sanitizeFileName('销售/订单:1')).toBe('销售_订单_1.pdf');
    expect(sanitizeFileName(' report.PDF ')).toBe('report.PDF');
    expect(sanitizeFileName('')).toBe('print.pdf');
  });

  it('formats byte counts', () => {
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(2048)).toBe('2.0 KB');
    expect(formatBytes(3 * 1024 * 1024)).toBe('3.00 MB');
    expect(formatBytes(null)).toBe('—');
  });
});
