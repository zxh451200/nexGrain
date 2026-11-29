<script setup lang="ts">
/** 指标卡：标签 + 数值 + 单位（可选状态点）。 */
withDefaults(
  defineProps<{
    label: string;
    value: string | number;
    unit?: string;
    status?: string;
    hint?: string;
  }>(),
  { unit: '', status: '', hint: '' }
);
</script>

<template>
  <view class="card metric">
    <view class="row-between metric-head">
      <text class="metric-label">{{ label }}</text>
      <view v-if="status" class="status-dot" :class="`status-dot--${status}`" />
    </view>
    <view class="row metric-body">
      <text class="metric-value">{{ value }}</text>
      <text v-if="unit" class="metric-unit">{{ unit }}</text>
    </view>
    <text v-if="hint" class="muted metric-hint">{{ hint }}</text>
  </view>
</template>

<style lang="scss" scoped>
.metric {
  padding: $space-sm $space-md;
}

.metric-head {
  margin-bottom: 6rpx;
}

.metric-body {
  align-items: baseline;
}

.metric-unit {
  font-size: 24rpx;
  color: $color-text-muted;
  margin-inline-start: 6rpx;
}

.metric-hint {
  margin-top: 6rpx;
}

.status-dot {
  width: 16rpx;
  height: 16rpx;
  border-radius: 50%;
  background-color: $color-text-muted;
}

.status-dot--normal {
  background-color: $color-success;
}

.status-dot--watch {
  background-color: $color-warning;
}

.status-dot--danger {
  background-color: $color-danger;
}
</style>