<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import { searchProducts } from '@/api/client';
import type { Product } from '@/api/types';

interface Props {
  products: readonly Product[];
  displayValue?: string;
  disabled?: boolean;
  placeholder?: string;
}

const props = withDefaults(defineProps<Props>(), {
  displayValue: '',
  disabled: false,
  placeholder: '搜索商品编码 / 名称 / 条码',
});

const emit = defineEmits<{
  select: [product: Product];
  clear: [];
}>();

const query = ref('');
const open = ref(false);
const activeIndex = ref(0);
const remote = ref<Product[]>([]);
const searching = ref(false);
const inputEl = ref<HTMLInputElement | null>(null);
const menuStyle = ref<Record<string, string>>({});
let remoteTimer: ReturnType<typeof setTimeout> | null = null;
let blurTimer: ReturnType<typeof setTimeout> | null = null;

/**
 * The line table scrolls horizontally, so an absolutely positioned menu gets
 * clipped by its overflow. The menu is teleported to <body> and placed with
 * fixed coordinates, flipping above the input when little room is left below.
 */
function positionMenu(): void {
  const el = inputEl.value;
  if (!el) {
    return;
  }
  const rect = el.getBoundingClientRect();
  const gap = 4;
  const below = window.innerHeight - rect.bottom - gap - 8;
  const above = rect.top - gap - 8;
  const width = Math.max(rect.width, 360);
  const left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8));
  const placeBelow = below >= 220 || below >= above;
  menuStyle.value = placeBelow
    ? {
        top: `${rect.bottom + gap}px`,
        left: `${left}px`,
        width: `${width}px`,
        maxHeight: `${Math.min(280, Math.max(120, below))}px`,
      }
    : {
        bottom: `${window.innerHeight - rect.top + gap}px`,
        left: `${left}px`,
        width: `${width}px`,
        maxHeight: `${Math.min(280, Math.max(120, above))}px`,
      };
}

watch(open, (isOpen) => {
  if (isOpen) {
    positionMenu();
    window.addEventListener('scroll', positionMenu, true);
    window.addEventListener('resize', positionMenu);
  } else {
    window.removeEventListener('scroll', positionMenu, true);
    window.removeEventListener('resize', positionMenu);
  }
});

const localMatches = computed<Product[]>(() => {
  const keyword = query.value.trim().toLowerCase();
  if (!keyword) {
    return [...props.products].slice(0, 30);
  }
  return props.products
    .filter((product) => matches(product, keyword))
    .slice(0, 30);
});

const options = computed<Product[]>(() => {
  const merged = [...localMatches.value];
  for (const product of remote.value) {
    if (!merged.some((item) => item.id === product.id)) {
      merged.push(product);
    }
  }
  return merged.slice(0, 40);
});

const inputValue = computed(() => (open.value ? query.value : props.displayValue));

function matches(product: Product, keyword: string): boolean {
  return [product.code, product.name, product.spec, product.barcode_default]
    .filter((value): value is string => Boolean(value))
    .some((value) => value.toLowerCase().includes(keyword));
}

function onFocus(): void {
  if (props.disabled) {
    return;
  }
  open.value = true;
  query.value = '';
  activeIndex.value = 0;
  positionMenu();
}

function onInput(event: Event): void {
  const target = event.target as HTMLInputElement;
  query.value = target.value;
  activeIndex.value = 0;
  open.value = true;
  positionMenu();
  scheduleRemote(target.value);
}

function scheduleRemote(value: string): void {
  if (remoteTimer) {
    clearTimeout(remoteTimer);
    remoteTimer = null;
  }
  const keyword = value.trim();
  if (keyword.length < 2) {
    remote.value = [];
    searching.value = false;
    return;
  }
  remoteTimer = setTimeout(async () => {
    searching.value = true;
    try {
      const results = await searchProducts({ q: keyword });
      if (query.value.trim() === keyword) {
        remote.value = results;
      }
    } catch {
      // The picker still works from the preloaded product page; search failures
      // are non-fatal (the server remains authoritative on save).
      remote.value = [];
    } finally {
      searching.value = false;
    }
  }, 220);
}

function choose(product: Product): void {
  emit('select', product);
  open.value = false;
  query.value = '';
  remote.value = [];
}

function clear(): void {
  emit('clear');
  query.value = '';
  open.value = false;
}

function onBlur(): void {
  if (blurTimer) {
    clearTimeout(blurTimer);
  }
  blurTimer = setTimeout(() => {
    open.value = false;
  }, 140);
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    open.value = false;
    return;
  }
  if (event.key === 'ArrowDown') {
    event.preventDefault();
    activeIndex.value = Math.min(activeIndex.value + 1, options.value.length - 1);
    return;
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault();
    activeIndex.value = Math.max(activeIndex.value - 1, 0);
    return;
  }
  if (event.key === 'Enter') {
    event.preventDefault();
    const product = options.value[activeIndex.value];
    if (product) {
      choose(product);
    }
  }
}

onUnmounted(() => {
  if (remoteTimer) {
    clearTimeout(remoteTimer);
  }
  if (blurTimer) {
    clearTimeout(blurTimer);
  }
  window.removeEventListener('scroll', positionMenu, true);
  window.removeEventListener('resize', positionMenu);
});
</script>

<template>
  <div class="product-picker" :class="{ 'is-disabled': disabled }">
    <div class="picker-input">
      <input
        ref="inputEl"
        :value="inputValue"
        type="text"
        :placeholder="placeholder"
        :disabled="disabled"
        autocomplete="off"
        role="combobox"
        :aria-expanded="open"
        @focus="onFocus"
        @input="onInput"
        @blur="onBlur"
        @keydown="onKeydown"
      />
      <button
        v-if="displayValue && !disabled"
        class="picker-clear"
        type="button"
        aria-label="清除商品"
        @mousedown.prevent="clear"
      >
        ×
      </button>
    </div>

    <Teleport to="body">
      <ul
        v-if="open && (options.length || searching)"
        class="picker-menu"
        role="listbox"
        :style="menuStyle"
      >
        <li v-if="searching && !options.length" class="picker-empty">搜索中…</li>
        <li v-else-if="!options.length" class="picker-empty">没有匹配的商品</li>
        <li
          v-for="(product, index) in options"
          :key="product.id"
          class="picker-option"
          :class="{ 'is-active': index === activeIndex }"
          role="option"
          :aria-selected="index === activeIndex"
          @mousedown.prevent="choose(product)"
          @mouseenter="activeIndex = index"
        >
          <span class="picker-option__code">{{ product.code }}</span>
          <span class="picker-option__name">{{ product.name }}</span>
          <span class="picker-option__meta">
            {{ product.spec || '—' }} · {{ product.base_unit_name }}
          </span>
        </li>
      </ul>
    </Teleport>
  </div>
</template>

<style scoped>
.product-picker {
  position: relative;
  min-width: 0;
}

.picker-input {
  position: relative;
}

.picker-input input {
  width: 100%;
  height: 32px;
  padding: 0 26px 0 9px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  background: var(--surface-raised);
  color: var(--ink);
  font-size: 0.76rem;
}

.picker-input input:focus {
  border-color: var(--forge-orange);
  outline: none;
  box-shadow: 0 0 0 3px rgba(43, 90, 156, 0.1);
}

.product-picker.is-disabled .picker-input input {
  background: var(--surface-muted);
  color: var(--ink-faint);
}

.picker-clear {
  position: absolute;
  top: 50%;
  right: 4px;
  border: 0;
  background: transparent;
  color: var(--ink-faint);
  font-size: 0.9rem;
  cursor: pointer;
  transform: translateY(-50%);
}

.picker-menu {
  position: fixed;
  z-index: 2000;
  margin: 0;
  padding: 4px;
  overflow-y: auto;
  border: 1px solid var(--line-strong);
  border-radius: 8px;
  background: var(--surface-raised);
  box-shadow: var(--shadow-md);
  list-style: none;
}

.picker-option {
  display: grid;
  align-items: baseline;
  gap: 2px 8px;
  padding: 7px 9px;
  border-radius: 5px;
  cursor: pointer;
  grid-template-columns: auto 1fr;
}

.picker-option.is-active,
.picker-option:hover {
  background: var(--forge-orange-wash);
}

.picker-option__code {
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.68rem;
  font-weight: 650;
}

.picker-option__name {
  color: var(--ink-strong);
  font-size: 0.76rem;
  font-weight: 600;
}

.picker-option__meta {
  color: var(--ink-faint);
  font-size: 0.63rem;
  grid-column: 1 / -1;
}

.picker-empty {
  padding: 12px;
  color: var(--ink-faint);
  font-size: 0.72rem;
  text-align: center;
}
</style>
