/**
 * Minimal fixed-point decimal helpers for client-side draft previews.
 *
 * Authoritative money and quantity math stays on the server (`shopspring/decimal`).
 * These helpers only build preview totals for the document editor and are
 * deliberately implemented with BigInt so `0.1 + 0.2` never leaks into the UI.
 */

interface ParsedDecimal {
  value: bigint;
  scale: number;
}

const DECIMAL_PATTERN = /^([+-])?(\d+)(?:\.(\d+))?$/;

export function parseDecimal(
  input: string | number | null | undefined,
): ParsedDecimal | null {
  if (input === null || input === undefined) {
    return null;
  }
  const text = typeof input === 'number' ? String(input) : input.trim();
  if (!text) {
    return null;
  }
  const match = DECIMAL_PATTERN.exec(text);
  if (!match) {
    return null;
  }
  const sign = match[1] === '-' ? -1n : 1n;
  const integerPart = match[2] ?? '0';
  const fractionPart = match[3] ?? '';
  const digits = `${integerPart}${fractionPart}`.replace(/^0+(?=\d)/, '');
  return {
    value: BigInt(digits || '0') * sign,
    scale: fractionPart.length,
  };
}

function pow10(exponent: number): bigint {
  let out = 1n;
  for (let index = 0; index < exponent; index += 1) {
    out *= 10n;
  }
  return out;
}

function rescale(value: bigint, fromScale: number, toScale: number): bigint {
  if (toScale === fromScale) {
    return value;
  }
  if (toScale > fromScale) {
    return value * pow10(toScale - fromScale);
  }
  const factor = pow10(fromScale - toScale);
  const sign = value < 0n ? -1n : 1n;
  const absolute = value < 0n ? -value : value;
  let quotient = absolute / factor;
  const remainder = absolute % factor;
  if (remainder * 2n >= factor) {
    quotient += 1n;
  }
  return quotient * sign;
}

/** Multiplies two decimal strings, rounding half away from zero. */
export function decimalMultiply(
  left: string | number | null | undefined,
  right: string | number | null | undefined,
  scale = 4,
): string {
  const a = parseDecimal(left);
  const b = parseDecimal(right);
  if (!a || !b) {
    return '';
  }
  const product = a.value * b.value;
  return formatScaled(rescale(product, a.scale + b.scale, scale), scale);
}

/** Divides two decimal strings, returning '' when the divisor is zero. */
export function decimalDivide(
  numerator: string | number | null | undefined,
  denominator: string | number | null | undefined,
  scale = 6,
): string {
  const a = parseDecimal(numerator);
  const b = parseDecimal(denominator);
  if (!a || !b || b.value === 0n) {
    return '';
  }
  const workingScale = scale + 6;
  // a/b at `workingScale`: (a.value * 10^(b.scale + workingScale - a.scale)) / b.value
  const exponent = b.scale + workingScale - a.scale;
  let scaledA = a.value;
  let scaledB = b.value;
  if (exponent >= 0) {
    scaledA *= pow10(exponent);
  } else {
    scaledB *= pow10(-exponent);
  }
  const quotient = scaledA / scaledB;
  return formatScaled(rescale(quotient, workingScale, scale), scale);
}

/** Sums decimal strings, rounding half away from zero. */
export function decimalSum(
  values: readonly (string | number | null | undefined)[],
  scale = 4,
): string {
  let workingScale = scale;
  for (const value of values) {
    const parsed = parseDecimal(value);
    if (parsed && parsed.scale > workingScale) {
      workingScale = parsed.scale;
    }
  }
  let aligned = 0n;
  for (const value of values) {
    const parsed = parseDecimal(value);
    if (parsed) {
      aligned += rescale(parsed.value, parsed.scale, workingScale);
    }
  }
  return formatScaled(rescale(aligned, workingScale, scale), scale);
}

export function decimalToFixed(
  input: string | number | null | undefined,
  scale = 4,
): string {
  const parsed = parseDecimal(input);
  if (!parsed) {
    return '';
  }
  return formatScaled(rescale(parsed.value, parsed.scale, scale), scale);
}

/** Subtracts two decimal strings, rounding half away from zero. */
export function decimalSubtract(
  left: string | number | null | undefined,
  right: string | number | null | undefined,
  scale = 6,
): string {
  const a = parseDecimal(left);
  const b = parseDecimal(right);
  if (!a) {
    return '';
  }
  const workingScale = Math.max(scale, a.scale, b?.scale ?? 0);
  const result =
    rescale(a.value, a.scale, workingScale) -
    rescale(b?.value ?? 0n, b?.scale ?? 0, workingScale);
  return formatScaled(rescale(result, workingScale, scale), scale);
}

/** Returns -1, 0 or 1. Missing values are treated as zero. */
export function decimalCompare(
  left: string | number | null | undefined,
  right: string | number | null | undefined,
): number {
  const a = parseDecimal(left);
  const b = parseDecimal(right);
  if (!a && !b) {
    return 0;
  }
  const scale = Math.max(a?.scale ?? 0, b?.scale ?? 0);
  const leftValue = rescale(a?.value ?? 0n, a?.scale ?? 0, scale);
  const rightValue = rescale(b?.value ?? 0n, b?.scale ?? 0, scale);
  if (leftValue === rightValue) {
    return 0;
  }
  return leftValue < rightValue ? -1 : 1;
}

/** Formats a fixed-scale value without trailing fractional zeros. */
export function decimalToTrimmed(
  input: string | number | null | undefined,
  scale = 6,
): string {
  const fixed = decimalToFixed(input, scale);
  if (!fixed) {
    return '';
  }
  if (!fixed.includes('.')) {
    return fixed;
  }
  return fixed.replace(/\.?0+$/, '') || '0';
}

function formatScaled(value: bigint, scale: number): string {
  if (scale === 0) {
    return value.toString();
  }
  const negative = value < 0n;
  const absolute = negative ? -value : value;
  const factor = pow10(scale);
  const integerPart = absolute / factor;
  const fractionPart = absolute % factor;
  const body = `${integerPart.toString()}.${fractionPart
    .toString()
    .padStart(scale, '0')}`;
  return negative ? `-${body}` : body;
}
