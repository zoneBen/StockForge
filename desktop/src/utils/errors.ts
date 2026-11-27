import { toApiError } from '@/api/client';
import type { FieldError } from '@/api/types';

export interface DescribedError {
  message: string;
  fields: FieldError[];
  status: number;
  code: string;
}

/** Normalizes any thrown value into one shape the forms can render. */
export function describeError(error: unknown): DescribedError {
  const apiError = toApiError(error);
  return {
    message: apiError.message,
    fields: apiError.details,
    status: apiError.status,
    code: apiError.code,
  };
}

export function fieldMessage(
  fields: readonly FieldError[],
  field: string,
): string | undefined {
  return fields.find((item) => item.field === field)?.message;
}
