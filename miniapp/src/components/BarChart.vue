<script setup lang="ts">
/** 近 24h 趋势：纯 CSS 柱状图（不引入 echarts 等依赖）。 */
import { computed } from 'vue';
import type { TrendSeries } from '@/api/types';

const props = defineProps<{ series: TrendSeries }>();

const maxValue = computed(() => Math.max(...props.series.points.map((p) => p.value)));
const minValue = computed(() => Math.min(...props.series.points.map((p) => p.value)));
const span = computed(() => Math.max(0.0001, maxValue.value - minValue.value));

interface Bar {
  at: string;
  value: number;
  height: string;
  showLabel: boolean;
}

const bars = computed<Bar[]>(() =>
  props.series.points.map((p, i) => ({
    at: p.at,
    value: p.value,
    // 最低 12% 高度，保证小值可见
    height: `${12 + ((p.value - minValue.value) / span.value) * 88}%`,
    showLabel: i % 6 === 0,
  }))
);
</script>

<template>
  <view class="chart">
    <view class="chart-bars">
      <view v-for="(bar, i) in bars" :key="i" class="chart-col">
        <view class="chart-bar" :style="{ height: bar.height }" />
        <text class="chart-label">{{ bar.showLabel ? bar.at : '' }}</text>
      </view>
    </view>
    <view class="row-between chart-foot">
      <text class="muted">最低 {{ series.min }}{{ series.unit }}</text>
      <text class="muted">平均 {{ series.avg }}{{ series.unit }}</text>
      <text class="muted">最高 {{ series.max }}{{ series.unit }}</text>
    </view>
  </view>
</template>

<style lang="scss" scoped>
.chart {
  width: 100%;
}

.chart-bars {
  display: flex;
  flex-direction: row;
  align-items: flex-end;
  height: 220rpx;
  padding-top: $space-xs;
}

.chart-col {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: flex-end;
  height: 100%;
  position: relative;
}

.chart-bar {
  width: 60%;
  min-height: 12rpx;
  background-color: $color-primary;
  border-radius: 6rpx 6rpx 0 0;
  opacity: 0.85;
}

.chart-label {
  font-size: 18rpx;
  color: $color-text-muted;
  height: 26rpx;
  line-height: 26rpx;
}

.chart-foot {
  margin-top: $space-xs;
}
</style>