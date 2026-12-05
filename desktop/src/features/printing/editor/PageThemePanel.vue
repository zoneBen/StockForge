<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { errorMessage } from '@/api/client';
import { listPrintPapers, listPrinters } from '@/api/printing';
import type { ServerPaperForm, ServerPrinter } from '@/api/types';
import { paperFormLabel } from '../printingModel';
import {
  FONT_PRESET_OPTIONS,
  ORIENTATION_OPTIONS,
  PAGE_SIZE_OPTIONS,
  PRINTER_TYPE_OPTIONS,
  isFormPageSize,
  type FontPresetValue,
  type OrientationValue,
  type PrinterTypeValue,
} from './templateCatalog';
import {
  colorError,
  fontFamilyError,
  numberError,
  parseNumber,
  readNumber,
} from './inspector/fieldValidation';

const props = withDefaults(
  defineProps<{
    page: Record<string, unknown>;
    theme: Record<string, unknown>;
    readonly?: boolean;
  }>(),
  { readonly: false },
);

const emit = defineEmits<{
  'update-page': [patch: Record<string, unknown>];
  'update-theme': [patch: Record<string, unknown>];
}>();

const MARGIN_SIDES = [
  { key: 'top', label: '上' },
  { key: 'right', label: '右' },
  { key: 'bottom', label: '下' },
  { key: 'left', label: '左' },
] as const;

function stringOf(record: Record<string, unknown>, key: string, fallback = ''): string {
  const value = record[key];
  return typeof value === 'string' ? value : fallback;
}

function recordOf(record: Record<string, unknown>, key: string): Record<string, unknown> {
  const value = record[key];
  return typeof value === 'object' && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

const margin = computed(() => recordOf(props.page, 'margin'));
const size = computed(() => stringOf(props.page, 'size', 'A4'));
const orientation = computed(() =>
  stringOf(props.page, 'orientation', 'PORTRAIT'),
);
const formPaper = computed(() => isFormPageSize(size.value));
const printerType = computed<PrinterTypeValue>(() => {
  const value = stringOf(props.page, 'printer_type', 'STANDARD').toUpperCase();
  return value === 'DOT_MATRIX' ? 'DOT_MATRIX' : 'STANDARD';
});

const papers = ref<ServerPaperForm[]>([]);
const printers = ref<ServerPrinter[]>([]);
const paperPrinter = ref('');
const papersLoading = ref(false);
const printersLoading = ref(false);
const papersError = ref<string | null>(null);
const paperName = computed(() => stringOf(props.page, 'paper_name', '').trim());
const paperMissing = computed(
  () =>
    Boolean(paperName.value) &&
    !papersLoading.value &&
    papers.value.length > 0 &&
    !papers.value.some(
      (paper) => paper.name.trim().toLowerCase() === paperName.value.toLowerCase(),
    ),
);

async function loadPapers(): Promise<void> {
  papersLoading.value = true;
  papersError.value = null;
  try {
    papers.value = await listPrintPapers(paperPrinter.value || undefined);
  } catch (error: unknown) {
    papers.value = [];
    papersError.value = errorMessage(error);
  } finally {
    papersLoading.value = false;
  }
}

async function loadPrinters(): Promise<void> {
  printersLoading.value = true;
  try {
    printers.value = await listPrinters();
  } catch {
    printers.value = [];
  } finally {
    printersLoading.value = false;
  }
}

function onPaperPrinter(event: Event): void {
  paperPrinter.value = (event.target as HTMLSelectElement).value;
  void loadPapers();
}

onMounted(() => {
  void loadPrinters();
  void loadPapers();
});
const headerHeight = computed(() => readNumber(props.page.header_height, 0));
const footerHeight = computed(() => readNumber(props.page.footer_height, 0));
const printScale = computed(() => readNumber(props.page.print_scale, 1));
const printOffsetX = computed(() => readNumber(props.page.print_offset_x, 0));
const printOffsetY = computed(() => readNumber(props.page.print_offset_y, 0));

const defaultFontFamily = FONT_PRESET_OPTIONS[0]?.fontFamily ?? 'sans-serif';
const fontFamily = computed(() =>
  stringOf(props.theme, 'font_family', defaultFontFamily),
);
const fontSize = computed(() => readNumber(props.theme.font_size, 10.5));
const lineHeight = computed(() => readNumber(props.theme.line_height, 1.5));
const textColor = computed(() => stringOf(props.theme, 'color', '#1f2328'));
const accentColor = computed(() =>
  stringOf(props.theme, 'accent_color', '#1a5fb4'),
);

const customFont = ref(false);

const presetValue = computed<FontPresetValue | 'custom'>(() => {
  if (customFont.value) {
    return 'custom';
  }
  return FONT_PRESET_OPTIONS.find((preset) => preset.fontFamily === fontFamily.value)
    ?.value ?? 'custom';
});

const showCustomFont = computed(() => presetValue.value === 'custom');

const fontSizeError = computed(() =>
  numberError(fontSize.value, { min: 5, max: 72, label: '字号', unit: ' pt' }),
);
const lineHeightError = computed(() =>
  numberError(lineHeight.value, { min: 1, max: 3, label: '行高' }),
);
const fontFamilyIssue = computed(() => fontFamilyError(fontFamily.value));
const textColorError = computed(() =>
  colorError(textColor.value, { label: '正文颜色', required: true }),
);
const accentColorError = computed(() =>
  colorError(accentColor.value, { label: '强调色', required: true }),
);

function marginError(side: string): string | null {
  return numberError(readNumber(margin.value[side], 0), {
    min: 0,
    max: 100,
    label: '页边距',
    unit: ' mm',
  });
}

function reserveError(value: number, label: string): string | null {
  return numberError(value, { min: 0, max: 100, label, unit: ' mm' });
}

const printScaleError = computed(() =>
  numberError(printScale.value, { min: 0.5, max: 2, label: '打印缩放比例' }),
);
const printOffsetXError = computed(() =>
  numberError(printOffsetX.value, { min: -200, max: 200, label: 'X 偏移', unit: ' mm' }),
);
const printOffsetYError = computed(() =>
  numberError(printOffsetY.value, { min: -200, max: 200, label: 'Y 偏移', unit: ' mm' }),
);

function updatePage(patch: Record<string, unknown>): void {
  if (props.readonly) {
    return;
  }
  emit('update-page', patch);
}

function updateTheme(patch: Record<string, unknown>): void {
  if (props.readonly) {
    return;
  }
  emit('update-theme', patch);
}

function eventValue(event: Event): string {
  return (event.target as HTMLInputElement | HTMLSelectElement).value;
}

function onSize(event: Event): void {
  const next = eventValue(event) as string;
  // Fan-fold forms are always fed along their fixed width.
  if (isFormPageSize(next)) {
    updatePage({ size: next, orientation: 'PORTRAIT' });
    return;
  }
  updatePage({ size: next });
}

function onOrientation(event: Event): void {
  updatePage({ orientation: eventValue(event) as OrientationValue });
}

function onPrinterType(event: Event): void {
  updatePage({ printer_type: eventValue(event) as PrinterTypeValue });
}

function onPaperName(event: Event): void {
  updatePage({ paper_name: eventValue(event) });
}

function onMargin(side: string, event: Event): void {
  const parsed = parseNumber(eventValue(event));
  if (parsed !== null) {
    updatePage({ margin: { ...margin.value, [side]: parsed } });
  }
}

function onReserve(field: 'header_height' | 'footer_height', event: Event): void {
  const parsed = parseNumber(eventValue(event));
  if (parsed !== null) {
    updatePage({ [field]: parsed });
  }
}

function onPrintTransform(
  field: 'print_scale' | 'print_offset_x' | 'print_offset_y',
  event: Event,
): void {
  const parsed = parseNumber(eventValue(event));
  if (parsed !== null) {
    updatePage({ [field]: parsed });
  }
}

function onThemeNumber(field: 'font_size' | 'line_height', event: Event): void {
  const parsed = parseNumber(eventValue(event));
  if (parsed !== null) {
    updateTheme({ [field]: parsed });
  }
}

function onThemeColor(field: 'color' | 'accent_color', event: Event): void {
  updateTheme({ [field]: eventValue(event) });
}

function onPreset(event: Event): void {
  const value = eventValue(event);
  if (value === 'custom') {
    customFont.value = true;
    return;
  }
  const preset = FONT_PRESET_OPTIONS.find((entry) => entry.value === value);
  if (preset) {
    customFont.value = false;
    updateTheme({ font_family: preset.fontFamily });
  }
}

function onFontInput(event: Event): void {
  updateTheme({ font_family: eventValue(event) });
}
</script>

<template>
  <section class="page-theme-panel">
    <div class="pt-section">
      <h3>纸张</h3>
      <div class="form-grid">
        <label class="form-field">
          <span>纸张尺寸</span>
          <select :value="size" :disabled="readonly" @change="onSize">
            <option v-for="option in PAGE_SIZE_OPTIONS" :key="option.value" :value="option.value">
              {{ option.label }}
            </option>
          </select>
        </label>
        <label class="form-field">
          <span>方向</span>
          <select
            :value="formPaper ? 'PORTRAIT' : orientation"
            :disabled="readonly || formPaper"
            @change="onOrientation"
          >
            <option v-for="option in ORIENTATION_OPTIONS" :key="option.value" :value="option.value">
              {{ option.label }}
            </option>
          </select>
        </label>
        <label class="form-field pt-full">
          <span>打印机类型</span>
          <select :value="printerType" :disabled="readonly" @change="onPrinterType">
            <option v-for="option in PRINTER_TYPE_OPTIONS" :key="option.value" :value="option.value">
              {{ option.label }}
            </option>
          </select>
        </label>
        <label class="form-field pt-full">
          <span>纸张来源打印机</span>
          <select
            :value="paperPrinter"
            :disabled="readonly || printersLoading"
            @change="onPaperPrinter"
          >
            <option value="">全部 Windows 纸张规格</option>
            <option v-for="printer in printers" :key="printer.name" :value="printer.name">
              {{ printer.name }}{{ printer.is_default ? '（默认）' : '' }}
            </option>
          </select>
          <small class="form-hint">
            标签打印机（如 HPRT）的专用纸张通常只在自身驱动中，选择该打印机后可读取。
          </small>
        </label>
        <label class="form-field pt-full">
          <span>默认打印纸张</span>
          <select
            :value="paperName"
            :disabled="readonly || papersLoading"
            @change="onPaperName"
          >
            <option value="">自动匹配（按纸张尺寸）</option>
            <option v-if="paperMissing" :value="paperName">
              {{ paperName }}（当前电脑不存在）
            </option>
            <option v-for="paper in papers" :key="paper.name" :value="paper.name">
              {{ paperFormLabel(paper) }}
            </option>
          </select>
          <small v-if="papersError" class="form-error">
            纸张列表读取失败：{{ papersError }}
          </small>
          <small v-else-if="paperMissing" class="form-error">
            该纸张已从当前电脑删除或改名，打印时会提示重新选择。
          </small>
          <small v-else class="form-hint">
            打印时优先使用该纸张；留空则按纸张尺寸自动匹配驱动的纸张规格。
          </small>
        </label>
        <div class="form-field pt-full">
          <span>&nbsp;</span>
          <button
            type="button"
            class="ghost-button small-button"
            :disabled="readonly || papersLoading"
            @click="loadPapers"
          >
            {{ papersLoading ? '读取中…' : '刷新纸张列表' }}
          </button>
        </div>
      </div>
      <p v-if="formPaper" class="form-hint">
        241 / 381 型连续纸固定按纵向进纸，方向已锁定。请在打印机原生驱动中创建并选择 241×140 / 241×93 等纸张（通用 IPP/WSD 驱动通常只有 A4，会旋转、缩放并多张走纸）。针式预置默认 X 偏移 -15mm，可在下方「打印校正」中按实际走纸微调。
      </p>
      <p v-else-if="printerType === 'DOT_MATRIX'" class="form-hint">
        针式打印模式会强制纯黑单色、取消表格灰底并放大小字号；如右侧被走纸边界裁掉，请在下方「打印校正」调整 X 偏移或缩放。
      </p>
    </div>

    <div class="pt-section">
      <h3>打印校正</h3>
      <div class="form-grid">
        <label class="form-field">
          <span>缩放比例</span>
          <input
            type="number"
            min="0.5"
            max="2"
            step="0.01"
            :value="printScale"
            :disabled="readonly"
            :aria-invalid="printScaleError ? 'true' : undefined"
            @input="onPrintTransform('print_scale', $event)"
          />
          <small v-if="printScaleError" class="form-error" role="alert">
            {{ printScaleError }}
          </small>
        </label>
        <label class="form-field">
          <span>X 偏移（mm）</span>
          <input
            type="number"
            min="-200"
            max="200"
            step="1"
            :value="printOffsetX"
            :disabled="readonly"
            :aria-invalid="printOffsetXError ? 'true' : undefined"
            @input="onPrintTransform('print_offset_x', $event)"
          />
          <small v-if="printOffsetXError" class="form-error" role="alert">
            {{ printOffsetXError }}
          </small>
        </label>
        <label class="form-field">
          <span>Y 偏移（mm）</span>
          <input
            type="number"
            min="-200"
            max="200"
            step="1"
            :value="printOffsetY"
            :disabled="readonly"
            :aria-invalid="printOffsetYError ? 'true' : undefined"
            @input="onPrintTransform('print_offset_y', $event)"
          />
          <small v-if="printOffsetYError" class="form-error" role="alert">
            {{ printOffsetYError }}
          </small>
        </label>
      </div>
      <p class="form-hint">
        以内容左上角为原点：正数向右/向下，负数向左/向上；缩放与偏移对激光、喷墨和针式打印都生效。主要用于单页模板的打印校正，多页模板建议保持缩放 1、偏移 0；画布按模板边距显示，最终以生成的 PDF 为准。
      </p>
    </div>

    <div class="pt-section">
      <h3>页边距（mm）</h3>
      <div class="form-grid pt-grid-4">
        <label v-for="side in MARGIN_SIDES" :key="side.key" class="form-field">
          <span>{{ side.label }}</span>
          <input
            type="number"
            min="0"
            max="100"
            step="1"
            :value="readNumber(margin[side.key], 0)"
            :disabled="readonly"
            :aria-invalid="marginError(side.key) ? 'true' : undefined"
            @input="onMargin(side.key, $event)"
          />
          <small v-if="marginError(side.key)" class="form-error" role="alert">
            {{ marginError(side.key) }}
          </small>
        </label>
      </div>

      <div class="form-grid">
        <label class="form-field">
          <span>页眉预留参考线（mm）</span>
          <input
            type="number"
            min="0"
            max="100"
            step="1"
            :value="headerHeight"
            :disabled="readonly"
            @input="onReserve('header_height', $event)"
          />
          <small v-if="reserveError(headerHeight, '页眉预留')" class="form-error" role="alert">
            {{ reserveError(headerHeight, '页眉预留') }}
          </small>
        </label>
        <label class="form-field">
          <span>页脚预留参考线（mm）</span>
          <input
            type="number"
            min="0"
            max="100"
            step="1"
            :value="footerHeight"
            :disabled="readonly"
            @input="onReserve('footer_height', $event)"
          />
          <small v-if="reserveError(footerHeight, '页脚预留')" class="form-error" role="alert">
            {{ reserveError(footerHeight, '页脚预留') }}
          </small>
        </label>
      </div>
      <p class="form-hint">预留参考线仅用于画布辅助定位，不改变纸张页边距。</p>
    </div>

    <div class="pt-section">
      <h3>字体与颜色</h3>
      <div class="form-grid">
        <label class="form-field pt-full">
          <span>字体</span>
          <select :value="presetValue" :disabled="readonly" @change="onPreset">
            <option
              v-for="preset in FONT_PRESET_OPTIONS"
              :key="preset.value"
              :value="preset.value"
            >
              {{ preset.label }}
            </option>
            <option value="custom">自定义字体</option>
          </select>
        </label>

        <label v-if="showCustomFont" class="form-field pt-full">
          <span>自定义字体</span>
          <input
            type="text"
            maxlength="160"
            :value="fontFamily"
            :disabled="readonly"
            placeholder="字体名称，如 &quot;Microsoft YaHei&quot;, sans-serif"
            :aria-invalid="fontFamilyIssue ? 'true' : undefined"
            @input="onFontInput"
          />
          <small v-if="fontFamilyIssue" class="form-error" role="alert">
            {{ fontFamilyIssue }}
          </small>
        </label>

        <label class="form-field">
          <span>字号（pt）</span>
          <input
            type="number"
            min="5"
            max="72"
            step="0.5"
            :value="fontSize"
            :disabled="readonly"
            :aria-invalid="fontSizeError ? 'true' : undefined"
            @input="onThemeNumber('font_size', $event)"
          />
          <small v-if="fontSizeError" class="form-error" role="alert">{{ fontSizeError }}</small>
        </label>

        <label class="form-field">
          <span>行高</span>
          <input
            type="number"
            min="1"
            max="3"
            step="0.05"
            :value="lineHeight"
            :disabled="readonly"
            :aria-invalid="lineHeightError ? 'true' : undefined"
            @input="onThemeNumber('line_height', $event)"
          />
          <small v-if="lineHeightError" class="form-error" role="alert">
            {{ lineHeightError }}
          </small>
        </label>

        <label class="form-field">
          <span>正文颜色</span>
          <div class="pt-color">
            <input
              type="color"
              class="pt-color-pick"
              :value="textColor"
              :disabled="readonly"
              aria-label="选择正文颜色"
              @input="onThemeColor('color', $event)"
            />
            <input
              type="text"
              maxlength="9"
              :value="textColor"
              :disabled="readonly"
              placeholder="#1f2328"
              :aria-invalid="textColorError ? 'true' : undefined"
              @input="onThemeColor('color', $event)"
            />
          </div>
          <small v-if="textColorError" class="form-error" role="alert">{{ textColorError }}</small>
        </label>

        <label class="form-field">
          <span>强调色</span>
          <div class="pt-color">
            <input
              type="color"
              class="pt-color-pick"
              :value="accentColor"
              :disabled="readonly"
              aria-label="选择强调色"
              @input="onThemeColor('accent_color', $event)"
            />
            <input
              type="text"
              maxlength="9"
              :value="accentColor"
              :disabled="readonly"
              placeholder="#1a5fb4"
              :aria-invalid="accentColorError ? 'true' : undefined"
              @input="onThemeColor('accent_color', $event)"
            />
          </div>
          <small v-if="accentColorError" class="form-error" role="alert">
            {{ accentColorError }}
          </small>
        </label>
      </div>
    </div>
  </section>
</template>

<style scoped>
.page-theme-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.pt-section {
  display: flex;
  flex-direction: column;
  gap: 9px;
  padding-top: 13px;
  border-top: 1px solid var(--line);
}

.pt-section:first-child {
  padding-top: 0;
  border-top: 0;
}

.pt-section h3 {
  margin: 0;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  font-weight: 700;
  letter-spacing: 0.1em;
  text-transform: uppercase;
}

.pt-grid-4 {
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}

.pt-full {
  grid-column: 1 / -1;
}

.pt-grid-4 .form-field > span {
  font-size: 0.62rem;
}

.pt-grid-4 .form-field input {
  height: 31px;
  font-size: 0.73rem;
}

.pt-color {
  display: flex;
  gap: 6px;
}

.pt-color-pick {
  width: 38px;
  height: 34px;
  flex: 0 0 auto;
  padding: 2px;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background: var(--surface-raised);
  cursor: pointer;
}

.pt-color input[type='text'] {
  flex: 1;
  min-width: 0;
}
</style>
