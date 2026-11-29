<script setup lang="ts">
/** 加载 / 错误 / 空态 统一视图（页面用 v-if 控制，避免小程序动态插槽限制）。 */
withDefaults(
  defineProps<{
    loading?: boolean;
    error?: string;
    empty?: boolean;
    loadingText?: string;
    emptyText?: string;
  }>(),
  {
    loading: false,
    error: '',
    empty: false,
    loadingText: '加载中…',
    emptyText: '暂无数据',
  }
);

const emit = defineEmits<{ (e: 'retry'): void }>();
</script>

<template>
  <view v-if="loading" class="state">
    <view class="spinner" />
    <text class="state-title">{{ loadingText }}</text>
  </view>
  <view v-else-if="error" class="state">
    <text class="state-title state-title--error">{{ error }}</text>
    <view class="btn btn--ghost" @click="emit('retry')">重新加载</view>
  </view>
  <view v-else-if="empty" class="state">
    <text class="state-title">{{ emptyText }}</text>
  </view>
</template>

<style lang="scss" scoped>
.spinner {
  width: 56rpx;
  height: 56rpx;
  margin-bottom: $space-sm;
  border: 6rpx solid $color-border;
  border-top-color: $color-primary;
  border-radius: 50%;
  animation: nx-spin 0.8s linear infinite;
}

@keyframes nx-spin {
  0% {
    transform: rotate(0deg);
  }
  100% {
    transform: rotate(360deg);
  }
}

.state-title--error {
  color: $color-danger;
}

.state .btn {
  margin-top: $space-sm;
  min-width: 220rpx;
}
</style>