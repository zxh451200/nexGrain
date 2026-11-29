<script setup lang="ts">
/** 审批详情：流程信息 + 变量 + 流转记录；审批中可「通过 / 驳回」（意见必填）。 */
import { computed, ref } from 'vue';
import { onLoad } from '@dcloudio/uni-app';
import StateView from '@/components/StateView.vue';
import { approveInst, getInst, rejectInst } from '@/api/approve';
import { WF_STATUS_LABELS, tagClass } from '@/utils/labels';
import { formatDateTime } from '@/utils/format';
import type { WfInstView } from '@/api/types';

interface InputEvent {
  detail: { value: string };
}

const loading = ref(true);
const error = ref('');
const submitting = ref(false);
const instId = ref('');
const inst = ref<WfInstView | null>(null);
const comment = ref('');

const varRows = computed(() => {
  const vars = (inst.value && inst.value.vars) || {};
  return Object.keys(vars).map((k) => ({ key: k, value: String(vars[k]) }));
});

const canAct = computed(() => !!inst.value && inst.value.status === 'running');

async function load() {
  loading.value = true;
  error.value = '';
  try {
    inst.value = await getInst(instId.value);
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败';
  } finally {
    loading.value = false;
  }
}

function onCommentInput(e: InputEvent) {
  comment.value = e.detail.value || '';
}

async function act(action: 'approve' | 'reject') {
  if (!inst.value) return;
  if (!comment.value.trim()) {
    uni.showToast({ title: '请填写审批意见', icon: 'none' });
    return;
  }
  submitting.value = true;
  try {
    const res = action === 'approve' ? await approveInst(inst.value.id, comment.value.trim()) : await rejectInst(inst.value.id, comment.value.trim());
    inst.value = res;
    uni.showToast({ title: action === 'approve' ? '已通过' : '已驳回', icon: 'success' });
  } catch (e) {
    uni.showToast({ title: e instanceof Error ? e.message : '操作失败', icon: 'none' });
  } finally {
    submitting.value = false;
  }
}

onLoad((options) => {
  instId.value = (options && (options.id as string)) || '';
  load();
});
</script>

<template>
  <view class="page">
    <StateView :loading="loading" :error="error" @retry="load" />

    <template v-if="!loading && !error && inst">
      <view class="card">
        <view class="card-head">
          <text class="card-title">{{ inst.title }}</text>
          <text :class="tagClass(inst.status)">{{ WF_STATUS_LABELS[inst.status] || inst.status }}</text>
        </view>
        <view class="row-between field-row">
          <text class="muted">业务类型</text>
          <text>{{ inst.bizType || '—' }}</text>
        </view>
        <view class="row-between field-row">
          <text class="muted">业务单号</text>
          <text>{{ inst.businessKey || '—' }}</text>
        </view>
        <view class="row-between field-row">
          <text class="muted">流程定义</text>
          <text>{{ inst.defKey || '—' }}</text>
        </view>
        <view class="row-between field-row">
          <text class="muted">当前节点</text>
          <text>{{ (inst.current && inst.current.join('、')) || '—' }}</text>
        </view>
      </view>

      <view v-if="varRows.length" class="card">
        <text class="card-title">申请信息</text>
        <view class="divider" />
        <view v-for="row in varRows" :key="row.key" class="row-between field-row">
          <text class="muted">{{ row.key }}</text>
          <text>{{ row.value }}</text>
        </view>
      </view>

      <view class="card">
        <text class="card-title">流转记录</text>
        <view class="divider" />
        <view v-for="(h, i) in inst.history || []" :key="i" class="history">
          <view class="row-between">
            <text class="strong">{{ h.node || '—' }} · {{ h.actor || '—' }}</text>
            <text class="muted">{{ formatDateTime(h.at) }}</text>
          </view>
          <text class="muted">{{ h.action || '' }}{{ h.comment ? `：${h.comment}` : '' }}</text>
        </view>
        <text v-if="!(inst.history && inst.history.length)" class="muted">暂无流转记录</text>
      </view>

      <view v-if="canAct" class="card">
        <text class="card-title">审批意见</text>
        <view class="field">
          <textarea class="textarea" :value="comment" placeholder="填写审批意见（必填）" maxlength="200" @input="onCommentInput" />
        </view>
        <view class="btn-group">
          <view class="btn btn--danger" :class="{ 'btn--disabled': submitting }" @click="act('reject')">驳回</view>
          <view class="btn btn--primary" :class="{ 'btn--disabled': submitting }" @click="act('approve')">通过</view>
        </view>
      </view>
      <view v-else class="card">
        <text class="muted">该实例已结束（{{ WF_STATUS_LABELS[inst.status] || inst.status }}），无需审批。</text>
      </view>
    </template>
  </view>
</template>

<style lang="scss" scoped>
.field-row {
  padding: 10rpx 0;
}

.history {
  padding: $space-xs 0;
  border-bottom: 2rpx solid $color-divider;
}
</style>