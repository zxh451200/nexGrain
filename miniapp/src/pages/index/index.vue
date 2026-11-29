<script setup lang="ts">
/** 概览：库区/仓房总数、设备在线率、今日报警分级、在库数量、平均粮温、健康评分卡（六维简版）。 */
import { ref } from 'vue';
import { onShow } from '@dcloudio/uni-app';
import StateView from '@/components/StateView.vue';
import ScoreBar from '@/components/ScoreBar.vue';
import { getOverview } from '@/api/overview';
import { getHealthScore } from '@/api/alarm';
import { ALARM_LEVEL_LABELS, HEALTH_GRADE_LABELS, tagClass } from '@/utils/labels';
import { displayName, isLoggedIn } from '@/store/user';
import { num } from '@/utils/format';
import type { HealthScore, OverviewStats } from '@/api/types';

const loading = ref(true);
const error = ref('');
const stats = ref<OverviewStats | null>(null);
const health = ref<HealthScore | null>(null);

async function load() {
  if (!isLoggedIn()) {
    uni.reLaunch({ url: '/pages/login/login' });
    return;
  }
  loading.value = true;
  error.value = '';
  try {
    const overview = await getOverview();
    stats.value = overview;
    health.value = await getHealthScore({ temp: overview.avgTemperature });
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败';
  } finally {
    loading.value = false;
  }
}

function goTab(url: string) {
  uni.switchTab({ url });
}

function goPage(url: string) {
  uni.navigateTo({ url });
}

onShow(load);
</script>

<template>
  <view class="page">
    <view class="card">
      <view class="row-between">
        <view class="grow">
          <text class="card-title">你好，{{ displayName() }}</text>
          <text class="muted">nexGrain 粮情检测 · 移动端</text>
        </view>
        <view class="tag tag--primary" @click="load">刷新</view>
      </view>
    </view>

    <StateView :loading="loading" :error="error" @retry="load" />

    <template v-if="!loading && !error && stats">
      <view class="grid-2">
        <view class="grid-cell">
          <view class="card">
            <text class="metric-label">库区 / 仓房</text>
            <view class="row metric-body">
              <text class="metric-value">{{ stats.zoneCount }}</text>
              <text class="metric-unit">/ {{ stats.warehouseCount }}</text>
            </view>
          </view>
        </view>
        <view class="grid-cell">
          <view class="card">
            <text class="metric-label">设备在线率</text>
            <view class="row metric-body">
              <text class="metric-value">{{ num(stats.onlineRate, 1) }}</text>
              <text class="metric-unit">%</text>
            </view>
            <text class="muted">{{ stats.deviceOnline }}/{{ stats.deviceTotal }} 在线</text>
          </view>
        </view>
        <view class="grid-cell">
          <view class="card">
            <text class="metric-label">在库数量</text>
            <view class="row metric-body">
              <text class="metric-value">{{ stats.stockQuantity }}</text>
              <text class="metric-unit">{{ stats.stockUnit }}</text>
            </view>
          </view>
        </view>
        <view class="grid-cell">
          <view class="card">
            <text class="metric-label">平均粮温</text>
            <view class="row metric-body">
              <text class="metric-value">{{ num(stats.avgTemperature, 1) }}</text>
              <text class="metric-unit">℃</text>
            </view>
          </view>
        </view>
      </view>

      <view class="card">
        <view class="card-head">
          <text class="card-title">今日报警</text>
          <text class="muted">共 {{ stats.todayAlarmTotal }} 条</text>
        </view>
        <view class="alarm-levels">
          <view class="level-item">
            <text :class="tagClass('danger')">{{ ALARM_LEVEL_LABELS.danger }}</text>
            <text class="level-count">{{ stats.todayAlarmByLevel.danger }}</text>
          </view>
          <view class="level-item">
            <text :class="tagClass('watch')">{{ ALARM_LEVEL_LABELS.watch }}</text>
            <text class="level-count">{{ stats.todayAlarmByLevel.watch }}</text>
          </view>
          <view class="level-item">
            <text :class="tagClass('normal')">{{ ALARM_LEVEL_LABELS.normal }}</text>
            <text class="level-count">{{ stats.todayAlarmByLevel.normal }}</text>
          </view>
        </view>
        <view class="btn btn--ghost btn--block" @click="goTab('/pages/alarm/alarm')">进入报警中心</view>
      </view>

      <view v-if="health" class="card">
        <view class="card-head">
          <text class="card-title">粮情健康评分</text>
          <text :class="tagClass(health.grade)">{{ HEALTH_GRADE_LABELS[health.grade] || health.grade }}</text>
        </view>
        <view class="row health-score">
          <text class="health-score-value">{{ health.score }}</text>
          <text class="metric-unit">/ 100</text>
        </view>
        <view class="divider" />
        <ScoreBar v-for="d in health.dimensions" :key="d.key" :label="d.label" :score="d.score" />
        <text v-if="health.advice.length" class="muted advice">{{ health.advice[0] }}</text>
      </view>

      <view class="section-title">快捷入口</view>
      <view class="row quick">
        <view class="card card-tap quick-item" @click="goPage('/pages/patrol/patrol')">
          <text class="card-title">巡仓任务</text>
          <text class="muted">待执行 / 进行中 / 已完成</text>
        </view>
        <view class="card card-tap quick-item" @click="goPage('/pages/approve/approve')">
          <text class="card-title">审批待办</text>
          <text class="muted">通过 / 驳回</text>
        </view>
      </view>

      <text class="muted foot">数据更新于 {{ stats.updatedAt }}</text>
    </template>
  </view>
</template>

<style lang="scss" scoped>
.metric-body {
  align-items: baseline;
  margin-top: 6rpx;
}

.metric-unit {
  font-size: 24rpx;
  color: $color-text-muted;
  margin-inline-start: 6rpx;
}

.alarm-levels {
  display: flex;
  flex-direction: row;
  justify-content: space-between;
  margin-bottom: $space-sm;
}

.level-item {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
}

.level-count {
  margin-top: 8rpx;
  font-size: 36rpx;
  font-weight: 700;
  color: $color-text;
}

.health-score {
  align-items: baseline;
}

.health-score-value {
  font-size: 72rpx;
  font-weight: 700;
  color: $color-primary;
}

.advice {
  display: block;
  margin-top: $space-sm;
  line-height: 1.6;
}

.quick {
  align-items: stretch;
}

.quick-item {
  flex: 1;
  margin-bottom: 0;
}

.quick-item + .quick-item {
  margin-inline-start: $space-sm;
}

.foot {
  display: block;
  text-align: center;
  margin-top: $space-md;
}
</style>