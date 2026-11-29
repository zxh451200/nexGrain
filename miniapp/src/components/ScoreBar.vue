<script setup lang="ts">
/** 六维评分条（健康评分卡用，纯 CSS）。 */
const props = withDefaults(defineProps<{ label: string; score: number }>(), { score: 0 });

const width = () => `${Math.max(4, Math.min(100, props.score))}%`;

const cls = () => {
  if (props.score >= 85) return 'score-fill score-fill--good';
  if (props.score >= 65) return 'score-fill score-fill--fair';
  return 'score-fill score-fill--poor';
};
</script>

<template>
  <view class="score-row">
    <text class="score-label">{{ label }}</text>
    <view class="score-track">
      <view :class="cls()" :style="{ width: width() }" />
    </view>
    <text class="score-value">{{ score }}</text>
  </view>
</template>

<style lang="scss" scoped>
.score-row {
  display: flex;
  flex-direction: row;
  align-items: center;
  margin-bottom: 10rpx;
}

.score-label {
  width: 90rpx;
  font-size: 24rpx;
  color: $color-text-secondary;
}

.score-track {
  flex: 1;
  height: 14rpx;
  border-radius: 999rpx;
  background-color: $color-divider;
  overflow: hidden;
}

.score-fill {
  height: 100%;
  border-radius: 999rpx;
  background-color: $color-primary;
}

.score-fill--good {
  background-color: $color-success;
}

.score-fill--fair {
  background-color: $color-warning;
}

.score-fill--poor {
  background-color: $color-danger;
}

.score-value {
  width: 60rpx;
  text-align: end;
  font-size: 24rpx;
  color: $color-text;
}
</style>