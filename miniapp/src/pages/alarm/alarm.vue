<script setup lang="ts">
/** 报警中心：按级别/状态筛选、列表、进入详情处置。 */
import { ref } from 'vue';
import { onShow } from '@dcloudio/uni-app';
import StateView from '@/components/StateView.vue';
import { listAlarms } from '@/api/alarm';
import { ALARM_LEVEL_LABELS, ALARM_STATUS_LABELS, metricLabel, metricUnit, tagClass } from '@/utils/labels';
import { fromNow, num } from '@/utils/format';
import type { AlarmItem } from '@/api/types';

const LEVEL_FILTERS = [
  { code: '', label: '全部级别' },
  { code: 'danger', label: '危险' },
  { code: 'watch', label: '关注' },
  { code: 'normal', label: '正常' },
];

const STATUS_FILTERS = [
  { code: '', label: '全部状态' },
  { code: 'open', label: '待处置' },
  { code: 'acked', label: '处置中' },
  { code: 'resolved', label: '已归档' },
];

const loading = ref(true);
const error = ref('');
const level = ref('');
const status = ref('');
const list = ref<AlarmItem[]>([]);

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const res = await listAlarms({ level: level.value, status: status.value, page: 1, pageSize: 50 });
    list.value = res.list;
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败';
  } finally {
    loading.value = false;
  }
}

function pickLevel(code: string) {
  level.value = code;
  load();
}

function pickStatus(code: string) {
  status.value = code;
  load();
}

function openDetail(item: AlarmItem) {
  uni.navigateTo({ url: `/pages/alarm/detail?id=${item.id}` });
}

onShow(load);
</script>

<template>
  <view class="page">
    <view class="chips">
      <text
        v-for="f in LEVEL_FILTERS"
        :key="`l-${f.code}`"
        :class="['chip', level === f.code ? 'chip--active' : '']"
        @click="pickLevel(f.code)"
      >
        {{ f.label }}
      </text>
    </view>
    <view class="chips">
      <text
        v-for="f in STATUS_FILTERS"
        :key="`s-${f.code}`"
        :class="['chip', status === f.code ? 'chip--active' : '']"
        @click="pickStatus(f.code)"
      >
        {{ f.label }}
      </text>
    </view>

    <StateView
      :loading="loading"
      :error="error"
      :empty="!loading && !error && list.length === 0"
      empty-text="当前筛选条件下没有报警"
      @retry="load"
    />

    <template v-if="!loading && !error">
      <view v-for="item in list" :key="item.id" class="card card-tap" @click="openDetail(item)">
        <view class="card-head">
          <text class="card-title">{{ item.ruleName }}</text>
          <text :class="tagClass(item.level)">{{ ALARM_LEVEL_LABELS[item.level] || item.level }}</text>
        </view>
        <view class="row-between">
          <text class="muted">{{ item.warehouse || '—' }}</text>
          <text :class="tagClass(item.status)">{{ ALARM_STATUS_LABELS[item.status] || item.status }}</text>
        </view>
        <view class="divider" />
        <view class="row-between">
          <text class="value">
            实测 {{ num(item.value, 1) }}{{ item.unit || metricUnit(item.metric) }}
            <text class="muted"> / 阈值 {{ num(item.threshold, 1) }}{{ item.unit || metricUnit(item.metric) }}</text>
          </text>
          <text class="muted">{{ fromNow(item.createdAt) }}</text>
        </view>
        <text class="muted">指标：{{ metricLabel(item.metric) }}</text>
      </view>
    </template>
  </view>
</template>

<style lang="scss" scoped>
.value {
  font-size: 26rpx;
  color: $color-text;
}
</style>