<script setup lang="ts">
/** 业务状态码 → 语义标签（颜色来自 App.vue 的 .tag--* 语义类，不写死色值）。 */
import { tagClass } from '@/utils/labels';

const props = withDefaults(defineProps<{ code?: string | null; text?: string }>(), {
  code: '',
  text: '',
});

const cls = () => tagClass(props.code);
</script>

<template>
  <text :class="cls()">{{ text || code || '—' }}</text>
</template>