import { describe, expect, it } from 'vitest';
import {
  expressionLabel,
  splitTemplateText,
  type TextExpressionSegment,
} from './templateText';

function expressionAt(content: string, index = 0): TextExpressionSegment {
  const result = splitTemplateText(content);
  expect(result.error).toBeNull();
  const segment = result.segments[index];
  expect(segment.kind).toBe('expression');
  return segment as TextExpressionSegment;
}

describe('splitTemplateText', () => {
  it('returns a single literal for plain text', () => {
    expect(splitTemplateText('hello')).toEqual({
      segments: [{ kind: 'literal', text: 'hello' }],
      error: null,
    });
    expect(splitTemplateText('')).toEqual({ segments: [], error: null });
  });

  it('parses a bare expression', () => {
    const segment = expressionAt('{{company.name}}');
    expect(segment).toMatchObject({
      kind: 'expression',
      raw: 'company.name',
      path: 'company.name',
      filters: [],
    });
  });

  it('keeps literals around expressions and trims whitespace', () => {
    const result = splitTemplateText('A {{ document.no }} B');
    expect(result.error).toBeNull();
    expect(result.segments).toEqual([
      { kind: 'literal', text: 'A ' },
      { kind: 'expression', raw: 'document.no', path: 'document.no', filters: [] },
      { kind: 'literal', text: ' B' },
    ]);
  });

  it('strips a leading dot from the path', () => {
    expect(expressionAt('{{.document.no}}').path).toBe('document.no');
  });

  it('parses filters and quoted arguments', () => {
    const segment = expressionAt('{{document.total_amount | money | default("无")}}');
    expect(segment.filters).toEqual([
      { name: 'money', arg: '' },
      { name: 'default', arg: '无' },
    ]);
  });

  it('accepts parenthesised, spaced and unquoted arguments', () => {
    expect(expressionAt('{{document.remark | default( "N/A" )}}').filters).toEqual([
      { name: 'default', arg: 'N/A' },
    ]);
    expect(expressionAt('{{document.remark | default(N/A)}}').filters).toEqual([
      { name: 'default', arg: 'N/A' },
    ]);
    expect(expressionAt("{{document.remark | default('—')}}").filters).toEqual([
      { name: 'default', arg: '—' },
    ]);
  });

  it('parses every segment of mixed content', () => {
    const result = splitTemplateText('{{page.current}}/{{page.total}}');
    expect(result.error).toBeNull();
    expect(result.segments).toHaveLength(3);
    expect(result.segments[1]).toEqual({ kind: 'literal', text: '/' });
    expect((result.segments[2] as TextExpressionSegment).path).toBe('page.total');
  });

  it('reports unclosed and stray braces without throwing', () => {
    expect(splitTemplateText('{{company.name').error).toContain('未闭合');
    expect(splitTemplateText('stray }} here').error).toContain('}}');
    expect(splitTemplateText('{{}}').error).toContain('空');
  });

  it('reports invalid paths and filters without throwing', () => {
    expect(splitTemplateText('{{Company.Name}}').error).toContain('无效');
    expect(splitTemplateText('{{company.name | Bad}}').error).toContain('过滤器');
    expect(splitTemplateText('{{company.name | }}').error).toContain('空过滤器');
  });

  it('treats nested braces as an invalid path', () => {
    const result = splitTemplateText('{{a{{b}}');
    expect(result.error).not.toBeNull();
  });

  it('leaves a single trailing brace as a literal', () => {
    const result = splitTemplateText('{{company.name}} }');
    expect(result.error).toBeNull();
    expect(result.segments[1]).toEqual({ kind: 'literal', text: ' }' });
  });
});

describe('expressionLabel', () => {
  it('uses catalog labels and falls back to the path', () => {
    expect(expressionLabel('company.name')).toBe('公司名称');
    expect(expressionLabel('.document.no')).toBe('单据编号');
    expect(expressionLabel('unknown.path')).toBe('unknown.path');
  });
});
