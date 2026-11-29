<script setup lang="ts">
/** 报警详情：指标/阈值/状态与处置留痕；可填写处置意见并按状态机推进（open→acked→resolved）。 */
import { computed, ref } from 'vue';
import { onLoad } from '@dcloudio/uni-app';
import StateView from '@/components/StateView.vue';
import { getAlarm, handleAlarm } from '@/api/alarm';
import { ALARM_LEVEL_LABELS, ALARM_STATUS_LABELS, metricLabel, metricUnit, tagClass } from '@/utils/labels';
import { formatDateTime, num } from '@/utils/format';
import type { AlarmItem } from '@/api/types';

const loading = ref(true);
const error = ref('');
const submitting = ref(false);
const alarmId = ref('');
const remark = ref('');
const alarm = ref<AlarmItem | null>(null);

const nextAction = computed(() => {
  if (!alarm.value) return null;
  if (alarm.value.status === 'open') return { status: 'acked' as const, label: '确认处置' };
  if (alarm.value.status === 'acked') return { status: 'resolved' as const, label: '处置完成并归档' };
  return null;
});

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const res = await getAlarm(alarmId.value);
    alarm.value = res;
    if (res && res.remark) remark.value = res.remark;
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败';
  } finally {
    loading.value = false;
  }
}

interface InputEvent {
  detail: { value: string };
}

function onRemarkInput(e: InputEvent) {
  remark.value = e.detail.value || '';
}

async function submitHandle() {
  if (!alarm.value || !nextAction.value) return;
  if (!remark.value.trim()) {
    uni.showToast({ title: '请填写处置意见', icon: 'none' });
    return;
  }
  submitting.value = true;
  try {
    const res = await handleAlarm(alarm.value.id, { status: nextAction.value.status, remark: remark.value.trim() });
    alarm.value = res;
    uni.showToast({ title: nextAction.value.status === 'acked' ? '已确认处置' : '已归档', icon: 'success' });
  } catch (e) {
    uni.showToast({ title: e instanceof Error ? e.message : '提交失败', icon: 'none' });
  } finally {
    submitting.value = false;
  }
}

onLoad((options) => {
  alarmId.value = (options && (options.id as string)) || '';
  load();
});
</script>

<template>
  <view class="page">
    <StateView :loading="loading" :error="error" @retry="load" />

    <template v-if="!loading && !error && alarm">
      <view class="card">
        <view class="card-head">
          <text class="card-title">{{ alarm.ruleName }}</text>
          <text :class="tagClass(alarm.level)">{{ ALARM_LEVEL_LABELS[alarm.level] || alarm.level }}</text>
        </view>
        <view class="row-between">
          <text class="muted">处置状态</text>
          <text :class="tagClass(alarm.status)">{{ ALARM_STATUS_LABELS[alarm.status] || alarm.status }}</text>
        </view>
      </view>

      <view class="card">
        <view class="row-between field-row">
          <text class="muted">仓房</text>
          <text>{{ alarm.warehouse || '—' }}</text>
        </view>
        <view class="row-between field-row">
          <text class="muted">报警指标</text>
          <text>{{ metricLabel(alarm.metric) }}</text>
        </view>
        <view class="row-between field-row">
          <text class="muted">实测值</text>
          <text class="strong">{{ num(alarm.value, 1) }}{{ alarm.unit || metricUnit(alarm.metric) }}</text>
        </view>
        <view class="row-between field-row">
          <text class="muted">阈值</text>
          <text>{{ num(alarm.threshold, 1) }}{{ alarm.unit || metricUnit(alarm.metric) }}</text>
        </view>
        <view class="row-between field-row">
          <text class="muted">报警时间</text>
          <text>{{ formatDateTime(alarm.createdAt) }}</text>
        </view>
      </view>

      <view v-if="alarm.handledBy || alarm.remark" class="card">
        <text class="card-title">处置留痕</text>
        <view class="divider" />
        <view class="row-between field-row">
          <text class="muted">处置人</text>
          <text>{{ alarm.handledBy || '—' }}</text>
        </view>
        <view class="row-between field-row">
          <text class="muted">处置时间</text>
          <text>{{ formatDateTime(alarm.handledAt) }}</text>
        </view>
        <text class="muted">处置意见：{{ alarm.remark || '—' }}</text>
      </view>

      <view v-if="nextAction" class="card">
        <text class="card-title">处置</text>
        <view class="field">
          <text class="field-label">处置意见（必填）</text>
          <textarea
            class="textarea"
            :value="remark"
            placeholder="填写现场核查情况与采取的措施"
            maxlength="200"
            @input="onRemarkInput"
          />
        </view>
        <view class="btn btn--primary btn--block" :class="{ 'btn--disabled': submitting }" @click="submitHandle">
          {{ submitting ? '提交中…' : nextAction.label }}
        </view>
      </view>

      <view v-else class="card">
        <text class="muted">该报警已归档，无需继续处置。</text>
      </view>
    </template>
  </view>
</template>

<style lang="scss" scoped>
.field-row {
  padding: 10rpx 0;
}
</style>