<script setup lang="ts">
/** 仓房粮情详情：指标卡 + 近 24h 简易趋势（纯 CSS 柱状图）+ 六维健康评分。 */
import { computed, ref } from 'vue';
import { onLoad } from '@dcloudio/uni-app';
import StateView from '@/components/StateView.vue';
import MetricCard from '@/components/MetricCard.vue';
import BarChart from '@/components/BarChart.vue';
import ScoreBar from '@/components/ScoreBar.vue';
import StatusTag from '@/components/StatusTag.vue';
import { getWarehouseDetail } from '@/api/grain';
import { getHealthScore } from '@/api/alarm';
import { GRAIN_STATUS_LABELS, HEALTH_GRADE_LABELS, metricLabel, metricUnit, tagClass } from '@/utils/labels';
import { num } from '@/utils/format';
import type { GrainDetail, HealthScore } from '@/api/types';

const loading = ref(true);
const error = ref('');
const warehouse = ref('');
const detail = ref<GrainDetail | null>(null);
const health = ref<HealthScore | null>(null);
const activeMetric = ref('temperature');

const activeSeries = computed(() => {
  if (!detail.value) return null;
  return detail.value.series.find((s) => s.metric === activeMetric.value) || detail.value.series[0] || null;
});

const summary = computed(() => (detail.value ? detail.value.summary : null));

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const res = await getWarehouseDetail(warehouse.value);
    if (!res) {
      error.value = '未找到该仓房的粮情数据';
      detail.value = null;
      return;
    }
    detail.value = res;
    activeMetric.value = res.series.length ? res.series[0].metric : 'temperature';
    const s = res.summary;
    health.value = await getHealthScore({
      temp: s.temperature === null || s.temperature === undefined ? undefined : s.temperature,
      moisture: s.moisture === null || s.moisture === undefined ? undefined : s.moisture,
      co2: s.co2 === null || s.co2 === undefined ? undefined : s.co2,
      humidity: s.humidity === null || s.humidity === undefined ? undefined : s.humidity,
    });
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败';
  } finally {
    loading.value = false;
  }
}

function switchMetric(metric: string) {
  activeMetric.value = metric;
}

function goReport() {
  uni.navigateTo({ url: `/pages/patrol/report?warehouse=${encodeURIComponent(warehouse.value)}` });
}

onLoad((options) => {
  warehouse.value = (options && (options.warehouse as string)) || '';
  load();
});
</script>

<template>
  <view class="page">
    <StateView :loading="loading" :error="error" @retry="load" />

    <template v-if="!loading && !error && detail && summary">
      <view class="card">
        <view class="card-head">
          <view class="grow">
            <text class="card-title">{{ summary.name }}</text>
            <text class="muted">{{ summary.zone }} · {{ summary.grainType }} · 在库 {{ summary.quantity }}{{ summary.quantityUnit }}</text>
          </view>
          <StatusTag :code="summary.status" :text="GRAIN_STATUS_LABELS[summary.status] || summary.status" />
        </view>
        <text class="muted">最近采集：{{ summary.collectedAt || '—' }}</text>
      </view>

      <view class="grid-2">
        <view class="grid-cell">
          <MetricCard label="仓均粮温" :value="num(summary.temperature, 1)" unit="℃" :status="summary.status" />
        </view>
        <view class="grid-cell">
          <MetricCard label="仓湿" :value="num(summary.humidity, 0)" unit="%" />
        </view>
        <view class="grid-cell">
          <MetricCard label="CO₂ 浓度" :value="num(summary.co2, 0)" unit="ppm" />
        </view>
        <view class="grid-cell">
          <MetricCard label="水分" :value="num(summary.moisture, 1)" unit="%" />
        </view>
      </view>

      <view class="card">
        <view class="card-head">
          <text class="card-title">近 24 小时趋势</text>
        </view>
        <view class="chips">
          <text
            v-for="s in detail.series"
            :key="s.metric"
            :class="['chip', activeMetric === s.metric ? 'chip--active' : '']"
            @click="switchMetric(s.metric)"
          >
            {{ metricLabel(s.metric) }}
          </text>
        </view>
        <BarChart v-if="activeSeries" :series="activeSeries" />
        <text v-else class="muted">暂无趋势数据</text>
      </view>

      <view v-if="health" class="card">
        <view class="card-head">
          <text class="card-title">粮情健康评分</text>
          <text :class="tagClass(health.grade)">{{ HEALTH_GRADE_LABELS[health.grade] || health.grade }} {{ health.score }}</text>
        </view>
        <ScoreBar v-for="d in health.dimensions" :key="d.key" :label="d.label" :score="d.score" />
      </view>

      <view class="row actions">
        <view class="btn btn--ghost" @click="goReport">巡仓上报</view>
      </view>

      <view class="section-title">最新读数</view>
      <view class="card">
        <view v-for="item in detail.items" :key="item.id" class="row-between reading">
          <text>{{ metricLabel(item.metric) }}</text>
          <text class="strong">{{ num(item.value, 1) }}{{ item.unit || metricUnit(item.metric) }}</text>
        </view>
      </view>
    </template>
  </view>
</template>

<style lang="scss" scoped>
.reading {
  padding: 12rpx 0;
}

.actions {
  margin-top: $space-sm;
}

.actions .btn {
  width: 100%;
}
</style>