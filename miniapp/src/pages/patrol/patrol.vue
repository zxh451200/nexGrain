<script setup lang="ts">
/** 巡仓任务：待执行 / 进行中 / 已完成 三态列表，支持开始、上报、完成。 */
import { ref } from 'vue';
import { onShow } from '@dcloudio/uni-app';
import StateView from '@/components/StateView.vue';
import { finishPatrol, listPatrols, startPatrol } from '@/api/patrol';
import { PATROL_STATUS_LABELS, tagClass } from '@/utils/labels';
import { formatDateTime } from '@/utils/format';
import type { PatrolItem } from '@/api/types';

const TABS = [
  { code: '', label: '全部' },
  { code: 'pending', label: '待执行' },
  { code: 'in_progress', label: '进行中' },
  { code: 'done', label: '已完成' },
];

const loading = ref(true);
const error = ref('');
const status = ref('');
const list = ref<PatrolItem[]>([]);
const busyId = ref('');

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const res = await listPatrols({ status: status.value, page: 1, pageSize: 50 });
    list.value = res.list;
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败';
  } finally {
    loading.value = false;
  }
}

function pickTab(code: string) {
  status.value = code;
  load();
}

async function onStart(item: PatrolItem) {
  busyId.value = item.id;
  try {
    await startPatrol(item.id);
    uni.showToast({ title: '已开始巡仓', icon: 'success' });
    await load();
  } catch (e) {
    uni.showToast({ title: e instanceof Error ? e.message : '操作失败', icon: 'none' });
  } finally {
    busyId.value = '';
  }
}

async function onFinish(item: PatrolItem) {
  busyId.value = item.id;
  try {
    await finishPatrol(item.id, { findings: item.findings || '按检查项完成巡检，未发现明显异常' });
    uni.showToast({ title: '巡仓已完成', icon: 'success' });
    await load();
  } catch (e) {
    uni.showToast({ title: e instanceof Error ? e.message : '操作失败', icon: 'none' });
  } finally {
    busyId.value = '';
  }
}

function goReport(item: PatrolItem) {
  uni.navigateTo({ url: `/pages/patrol/report?id=${item.id}&warehouse=${encodeURIComponent(item.warehouse)}` });
}

function goNewReport() {
  uni.navigateTo({ url: '/pages/patrol/report' });
}

onShow(load);
</script>

<template>
  <view class="page">
    <view class="chips">
      <text
        v-for="t in TABS"
        :key="`t-${t.code}`"
        :class="['chip', status === t.code ? 'chip--active' : '']"
        @click="pickTab(t.code)"
      >
        {{ t.label }}
      </text>
    </view>

    <view class="btn btn--primary btn--block new-btn" @click="goNewReport">新建巡仓上报</view>

    <StateView
      :loading="loading"
      :error="error"
      :empty="!loading && !error && list.length === 0"
      empty-text="暂无巡仓任务"
      @retry="load"
    />

    <template v-if="!loading && !error">
      <view v-for="item in list" :key="item.id" class="card">
        <view class="card-head">
          <view class="grow">
            <text class="card-title">{{ item.warehouse }}</text>
            <text class="muted">{{ item.route || '常规巡仓' }}</text>
          </view>
          <text :class="tagClass(item.status)">{{ PATROL_STATUS_LABELS[item.status] || item.status }}</text>
        </view>

        <view class="row-between meta">
          <text class="muted">责任人：{{ item.assignee || '—' }}</text>
          <text class="muted">计划：{{ formatDateTime(item.scheduledAt) }}</text>
        </view>
        <view v-if="item.startedAt" class="row-between meta">
          <text class="muted">开始：{{ formatDateTime(item.startedAt) }}</text>
          <text v-if="item.finishedAt" class="muted">完成：{{ formatDateTime(item.finishedAt) }}</text>
        </view>
        <text v-if="item.findings" class="muted findings">发现：{{ item.findings }}</text>

        <view class="btn-group">
          <view
            v-if="item.status === 'pending'"
            class="btn btn--primary"
            :class="{ 'btn--disabled': busyId === item.id }"
            @click="onStart(item)"
          >
            开始巡仓
          </view>
          <template v-if="item.status === 'in_progress'">
            <view class="btn btn--ghost" @click="goReport(item)">巡仓上报</view>
            <view class="btn btn--primary" :class="{ 'btn--disabled': busyId === item.id }" @click="onFinish(item)">
              完成巡仓
            </view>
          </template>
          <view v-if="item.status === 'done'" class="btn btn--ghost" @click="goReport(item)">查看明细</view>
        </view>
      </view>
    </template>
  </view>
</template>

<style lang="scss" scoped>
.new-btn {
  margin-bottom: $space-sm;
}

.meta {
  padding: 4rpx 0;
}

.findings {
  display: block;
  margin-top: $space-xs;
}
</style>