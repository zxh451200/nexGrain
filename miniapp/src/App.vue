<script setup lang="ts">
import { onLaunch, onShow, onHide } from "@dcloudio/uni-app";

onLaunch(() => {
  console.log("[nexGrain] App Launch");
});
onShow(() => {
  console.log("[nexGrain] App Show");
});
onHide(() => {
  console.log("[nexGrain] App Hide");
});
</script>

<style lang="scss">
@import "./theme.scss";

/* 令牌以 CSS 自定义属性暴露（供运行期/内联样式使用） */
page,
:root {
  @include theme-css-vars;

  background-color: $color-bg;
  color: $color-text;
  font-size: 28rpx;
  line-height: 1.5;
  font-family: -apple-system, BlinkMacSystemFont, "Helvetica Neue", "PingFang SC",
    "Microsoft YaHei", sans-serif;
}

/* ---------- 布局 ---------- */
.page {
  min-height: 100vh;
  box-sizing: border-box;
  padding: $space-md;
  padding-bottom: calc(#{$space-lg} + env(safe-area-inset-bottom));
}

.row {
  display: flex;
  flex-direction: row;
  align-items: center;
}

.row-between {
  display: flex;
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
}

.grow {
  flex: 1;
  min-width: 0;
}

.grid-2 {
  display: flex;
  flex-direction: row;
  flex-wrap: wrap;
  justify-content: space-between;
}

.grid-2 > .grid-cell {
  width: 48.5%;
  box-sizing: border-box;
  margin-bottom: $space-sm;
}

/* ---------- 卡片 ---------- */
.card {
  background-color: $color-surface;
  border: 2rpx solid $color-border;
  border-radius: $radius-md;
  padding: $space-md;
  margin-bottom: $space-sm;
  box-sizing: border-box;
}

.card-tap {
  transition: opacity 0.15s;
}

.card-tap:active {
  opacity: 0.7;
}

.card-head {
  display: flex;
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
  margin-bottom: $space-sm;
}

.card-title {
  font-size: 30rpx;
  font-weight: 600;
  color: $color-text;
}

.section-title {
  font-size: 28rpx;
  font-weight: 600;
  color: $color-text-secondary;
  margin: $space-md 0 $space-sm;
}

.divider {
  height: 2rpx;
  background-color: $color-divider;
  margin: $space-sm 0;
}

/* ---------- 文本 ---------- */
.muted {
  color: $color-text-muted;
  font-size: 24rpx;
}

.secondary {
  color: $color-text-secondary;
}

.strong {
  font-weight: 600;
}

.metric-value {
  font-size: 40rpx;
  font-weight: 700;
  color: $color-text;
}

.metric-label {
  font-size: 24rpx;
  color: $color-text-muted;
}

/* ---------- 标签 / 徽标 ---------- */
.tag {
  display: inline-flex;
  flex-direction: row;
  align-items: center;
  padding: 4rpx 14rpx;
  border-radius: 999rpx;
  font-size: 22rpx;
  line-height: 1.6;
  border: 2rpx solid transparent;
}

.tag--neutral {
  color: $color-text-secondary;
  background-color: $color-divider;
}

.tag--info,
.tag--acked,
.tag--running,
.tag--in_progress {
  color: $color-info;
  background-color: $color-info-weak;
}

.tag--success,
.tag--normal,
.tag--excellent,
.tag--good,
.tag--resolved,
.tag--done,
.tag--approved {
  color: $color-success;
  background-color: $color-success-weak;
}

.tag--warning,
.tag--watch,
.tag--fair,
.tag--pending,
.tag--open {
  color: $color-warning;
  background-color: $color-warning-weak;
}

.tag--danger,
.tag--poor,
.tag--rejected {
  color: $color-danger;
  background-color: $color-danger-weak;
}

.tag--primary {
  color: $color-primary;
  background-color: $color-primary-weak;
}

/* ---------- 按钮 ---------- */
.btn {
  display: flex;
  flex-direction: row;
  align-items: center;
  justify-content: center;
  min-height: $tap-min;
  padding: 0 $space-md;
  border-radius: $radius-md;
  font-size: 30rpx;
  font-weight: 500;
  border: 2rpx solid $color-border;
  background-color: $color-surface;
  color: $color-text;
  box-sizing: border-box;
}

.btn:active {
  opacity: 0.75;
}

.btn--block {
  width: 100%;
}

.btn--primary {
  background-color: $color-primary;
  border-color: $color-primary;
  color: $color-text-inverse;
}

.btn--danger {
  background-color: $color-danger;
  border-color: $color-danger;
  color: $color-text-inverse;
}

.btn--ghost {
  background-color: $color-surface;
  color: $color-primary;
  border-color: $color-primary;
}

.btn--disabled,
.btn[disabled] {
  opacity: 0.5;
}

.btn-group {
  display: flex;
  flex-direction: row;
  margin-top: $space-sm;
}

.btn-group .btn {
  flex: 1;
}

.btn-group .btn + .btn {
  margin-inline-start: $space-sm;
}

/* ---------- 表单 ---------- */
.field {
  margin-bottom: $space-md;
}

.field-label {
  font-size: 26rpx;
  color: $color-text-secondary;
  margin-bottom: $space-xs;
}

.input,
.textarea,
.picker-box {
  width: 100%;
  box-sizing: border-box;
  min-height: $tap-min;
  padding: $space-sm $space-md;
  background-color: $color-surface;
  border: 2rpx solid $color-border;
  border-radius: $radius-md;
  font-size: 28rpx;
  color: $color-text;
}

.textarea {
  min-height: 180rpx;
}

.picker-box {
  display: flex;
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
}

/* ---------- 状态页 ---------- */
.state {
  padding: $space-lg 0;
  display: flex;
  flex-direction: column;
  align-items: center;
}

.state-title {
  font-size: 28rpx;
  color: $color-text-secondary;
  margin-bottom: $space-sm;
}

.state .btn {
  min-width: 220rpx;
}

/* ---------- 筛选条 ---------- */
.chips {
  display: flex;
  flex-direction: row;
  flex-wrap: wrap;
  margin-bottom: $space-sm;
}

.chip {
  padding: 10rpx 24rpx;
  margin: 0 $space-xs $space-xs 0;
  border-radius: 999rpx;
  font-size: 24rpx;
  background-color: $color-surface;
  border: 2rpx solid $color-border;
  color: $color-text-secondary;
}

.chip--active {
  background-color: $color-primary-weak;
  border-color: $color-primary;
  color: $color-primary;
  font-weight: 600;
}
</style>