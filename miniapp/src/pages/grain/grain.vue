<script setup lang="ts">
/** 粮情：仓房列表（可搜索），每仓显示温/湿/气体/水分摘要与状态色。 */
import { ref } from 'vue';
import { onShow } from '@dcloudio/uni-app';
import StateView from '@/components/StateView.vue';
import StatusTag from '@/components/StatusTag.vue';
import { listWarehouses } from '@/api/grain';
import { num } from '@/utils/format';
import { GRAIN_STATUS_LABELS } from '@/utils/labels';
import type { WarehouseSummary } from '@/api/types';

const loading = ref(true);
const error = ref('');
const keyword = ref('');
const list = ref<WarehouseSummary[]>([]);
let timer: ReturnType<typeof setTimeout> | null = null;

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const res = await listWarehouses({ keyword: keyword.value, page: 1, pageSize: 50 });
    list.value = res.list;
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败';
  } finally {
    loading.value = false;
  }
}

function onInput(e: { detail: { value: string } }) {
  keyword.value = e.detail.value || '';
  if (timer) clearTimeout(timer);
  timer = setTimeout(load, 300);
}

function openDetail(item: WarehouseSummary) {
  uni.navigateTo({ url: `/pages/grain/detail?warehouse=${encodeURIComponent(item.warehouse)}` });
}

onShow(load);
</script>

<template>
  <view class="page">
    <input class="input search" :value="keyword" placeholder="搜索仓房 / 库区 / 粮种" @input="onInput" />

    <StateView
      :loading="loading"
      :error="error"
      :empty="!loading && !error && list.length === 0"
      empty-text="没有匹配的仓房"
      @retry="load"
    />

    <template v-if="!loading && !error">
      <view v-for="item in list" :key="item.warehouse" class="card card-tap" @click="openDetail(item)">
        <view class="card-head">
          <view class="grow">
            <text class="card-title">{{ item.name }}</text>
            <text class="muted">{{ item.zone }} · {{ item.grainType }} · {{ item.quantity }}{{ item.quantityUnit }}</text>
          </view>
          <StatusTag :code="item.status" :text="GRAIN_STATUS_LABELS[item.status] || item.status" />
        </view>

        <view class="metrics">
          <view class="metric">
            <text class="metric-label">粮温</text>
            <text class="metric-num">{{ num(item.temperature, 1) }}<text class="unit">℃</text></text>
          </view>
          <view class="metric">
            <text class="metric-label">仓湿</text>
            <text class="metric-num">{{ num(item.humidity, 0) }}<text class="unit">%</text></text>
          </view>
          <view class="metric">
            <text class="metric-label">CO₂</text>
            <text class="metric-num">{{ num(item.co2, 0) }}<text class="unit">ppm</text></text>
          </view>
          <view class="metric">
            <text class="metric-label">水分</text>
            <text class="metric-num">{{ num(item.moisture, 1) }}<text class="unit">%</text></text>
          </view>
        </view>

        <view class="row-between">
          <text class="muted">最近采集 {{ item.collectedAt || '—' }}</text>
          <text class="muted">查看趋势 ›</text>
        </view>
      </view>
    </template>
  </view>
</template>

<style lang="scss" scoped>
.search {
  margin-bottom: $space-sm;
}

.metrics {
  display: flex;
  flex-direction: row;
  justify-content: space-between;
  padding: $space-sm 0;
}

.metric {
  flex: 1;
  display: flex;
  flex-direction: column;
}

.metric-num {
  font-size: 32rpx;
  font-weight: 600;
  color: $color-text;
}

.unit {
  font-size: 20rpx;
  color: $color-text-muted;
  margin-inline-start: 4rpx;
}
</style>