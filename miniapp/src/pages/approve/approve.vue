<script setup lang="ts">
/** 审批待办：待办列表（BPMN 实例 /wf-insts）。 */
import { ref } from 'vue';
import { onShow } from '@dcloudio/uni-app';
import StateView from '@/components/StateView.vue';
import { listInsts } from '@/api/approve';
import { WF_STATUS_LABELS, tagClass } from '@/utils/labels';
import { fromNow } from '@/utils/format';
import type { WfInstView } from '@/api/types';

const TABS = [
  { code: 'running', label: '审批中' },
  { code: 'approved', label: '已通过' },
  { code: 'rejected', label: '已驳回' },
  { code: '', label: '全部' },
];

const loading = ref(true);
const error = ref('');
const status = ref('running');
const list = ref<WfInstView[]>([]);

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const res = await listInsts({ status: status.value, page: 1, pageSize: 50 });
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

function openDetail(item: WfInstView) {
  uni.navigateTo({ url: `/pages/approve/detail?id=${item.id}` });
}

function submitterOf(item: WfInstView): string {
  const vars = item.vars || {};
  const v = vars.submitter;
  return v ? String(v) : '—';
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

    <StateView
      :loading="loading"
      :error="error"
      :empty="!loading && !error && list.length === 0"
      empty-text="暂无审批待办"
      @retry="load"
    />

    <template v-if="!loading && !error">
      <view v-for="item in list" :key="item.id" class="card card-tap" @click="openDetail(item)">
        <view class="card-head">
          <text class="card-title">{{ item.title }}</text>
          <text :class="tagClass(item.status)">{{ WF_STATUS_LABELS[item.status] || item.status }}</text>
        </view>
        <view class="row-between">
          <text class="muted">类型：{{ item.bizType || '—' }}</text>
          <text class="muted">发起人：{{ submitterOf(item) }}</text>
        </view>
        <view class="divider" />
        <view class="row-between">
          <text class="muted">当前节点：{{ (item.current && item.current.join('、')) || '—' }}</text>
          <text class="muted">{{ fromNow(item.createdAt) }}</text>
        </view>
      </view>
    </template>
  </view>
</template>