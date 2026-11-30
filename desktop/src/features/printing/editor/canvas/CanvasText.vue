<script setup lang="ts">
/**
 * Renders template text without ever evaluating it: literal runs stay escaped
 * text, `{{path | filter}}` runs become labelled chips. Unknown variables and
 * malformed expressions get a warning treatment so the editor shows what the
 * server would reject before saving.
 */

import { computed } from 'vue';
import { FILTER_OPTIONS, filterLabel, variableLabel } from '../templateCatalog';
import {
  expressionLabel,
  splitTemplateText,
  type TextExpressionSegment,
  type TemplateTextSegment,
} from '../templateText';

const props = defineProps<{
  content: string;
  compact?: boolean;
}>();

interface DisplaySegment {
  kind: 'literal' | 'expression';
  text: string;
  label: string;
  title: string;
  warning: boolean;
}

const parsed = computed(() => splitTemplateText(props.content ?? ''));

function isKnownFilter(name: string): boolean {
  return FILTER_OPTIONS.some((filter) => filter.name === name);
}

function describeExpression(segment: TextExpressionSegment): DisplaySegment {
  const known = variableLabel(segment.path) !== null;
  const filters = segment.filters.map((filter) => ({
    label: filterLabel(filter.name),
    known: isKnownFilter(filter.name),
  }));
  const unknownFilter = filters.some((filter) => !filter.known);
  const label = known
    ? [expressionLabel(segment.path), ...filters.map((filter) => filter.label)].join(' · ')
    : `未知变量 ${segment.path}`;
  return {
    kind: 'expression',
    text: '',
    label,
    title: segment.raw,
    warning: !known || unknownFilter,
  };
}

const display = computed<DisplaySegment[]>(() => {
  if (parsed.value.error) {
    // Malformed braces: fall back to the raw text, escaped, plus a warning.
    return [
      {
        kind: 'literal',
        text: props.content ?? '',
        label: '',
        title: parsed.value.error,
        warning: false,
      },
    ];
  }
  return parsed.value.segments.map((segment: TemplateTextSegment): DisplaySegment => {
    if (segment.kind === 'literal') {
      return {
        kind: 'literal',
        text: segment.text,
        label: '',
        title: '',
        warning: false,
      };
    }
    return describeExpression(segment);
  });
});
</script>

<template>
  <span class="canvas-text" :class="{ 'is-compact': compact }">
    <template v-for="(segment, index) in display" :key="index">
      <span v-if="segment.kind === 'literal'">{{ segment.text }}</span>
      <span
        v-else
        class="tpl-chip"
        :class="{ 'tpl-chip--unknown': segment.warning }"
        :title="segment.title"
      >
        {{ segment.label }}
      </span>
    </template>
    <span
      v-if="parsed.error"
      class="tpl-chip tpl-chip--error"
      :title="parsed.error"
    >
      表达式错误
    </span>
  </span>
</template>

<style scoped>
.canvas-text {
  min-width: 0;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.canvas-text.is-compact {
  font-size: 0.85em;
}

.tpl-chip {
  display: inline-flex;
  align-items: baseline;
  max-width: 100%;
  margin: 0 1px;
  padding: 0 5px;
  border: 1px solid var(--forge-orange-soft);
  border-radius: 999px;
  background: var(--forge-orange-wash);
  color: var(--forge-orange-deep);
  font-family: var(--font-mono);
  font-size: 0.86em;
  line-height: 1.55;
  vertical-align: baseline;
  overflow-wrap: anywhere;
}

.tpl-chip--unknown {
  border-color: var(--warning);
  background: var(--warning-wash);
  color: var(--warning);
}

.tpl-chip--error {
  border-color: var(--danger);
  background: var(--danger-wash);
  color: var(--danger);
}
</style>
