<script setup lang="ts">
/**
 * 巡仓上报：选择仓房 → 检查项勾选（正常/异常）→ 异常描述 → 拍照占位 → 提交。
 * 带 id 时为任务上报（POST /patrols/:id/finish）；不带 id 时新建任务并完成。
 * 单条异常可用 POST /patrols/:id/report 立即上报。
 */
import { computed, ref } from 'vue';
import { onLoad } from '@dcloudio/uni-app';
import StateView from '@/components/StateView.vue';
import { createPatrol, finishPatrol, getPatrol, getPatrolItems, getPatrolTemplates, reportPatrol } from '@/api/patrol';
import { listWarehouses } from '@/api/grain';
import { PATROL_RESULT_LABELS, PATROL_STATUS_LABELS } from '@/utils/labels';
import { currentUser } from '@/store/user';
import type { PatrolItem, PatrolRecord, PatrolTemplate } from '@/api/types';

interface CheckRow {
  point: string;
  item: string;
  result: string;
  remark: string;
  images: string[];
}

interface InputEvent {
  detail: { value: string };
}

interface PickerEvent {
  detail: { value: string | number };
}

const loading = ref(true);
const error = ref('');
const submitting = ref(false);
const patrolId = ref('');
const task = ref<PatrolItem | null>(null);
const readOnly = ref(false);

const warehouseNames = ref<string[]>([]);
const warehouse = ref('');
const rows = ref<CheckRow[]>([]);
const findings = ref('');
const photos = ref<string[]>([]);
let photoSeq = 0;

const warehouseIndex = computed(() => {
  const idx = warehouseNames.value.indexOf(warehouse.value);
  return idx < 0 ? 0 : idx;
});

const abnormalCount = computed(() => rows.value.filter((r) => r.result === 'abnormal').length);

function buildRows(templates: PatrolTemplate[], existing: PatrolRecord[]): CheckRow[] {
  const result: CheckRow[] = [];
  templates.forEach((t) => {
    t.items.forEach((item) => {
      const found = existing.find((r) => r.item === item);
      result.push({
        point: t.point,
        item,
        result: found ? found.result : 'normal',
        remark: found && found.remark ? found.remark : '',
        images: found && found.images ? found.images.slice() : [],
      });
    });
  });
  return result;
}

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const [whRes, templates] = await Promise.all([
      listWarehouses({ page: 1, pageSize: 50 }),
      getPatrolTemplates(),
    ]);
    warehouseNames.value = whRes.list.map((w) => w.warehouse);

    let existing: PatrolRecord[] = [];
    if (patrolId.value) {
      const found = await getPatrol(patrolId.value);
      if (!found) {
        error.value = '巡仓任务不存在';
        return;
      }
      task.value = found;
      warehouse.value = found.warehouse;
      findings.value = found.findings || '';
      readOnly.value = found.status === 'done';
      existing = await getPatrolItems(patrolId.value);
    }
    if (!warehouse.value && warehouseNames.value.length) warehouse.value = warehouseNames.value[0];
    rows.value = buildRows(templates, existing);
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败';
  } finally {
    loading.value = false;
  }
}

function onWarehouseChange(e: PickerEvent) {
  const idx = Number(e.detail.value);
  warehouse.value = warehouseNames.value[idx] || warehouse.value;
}

function setResult(row: CheckRow, result: string) {
  if (readOnly.value) return;
  row.result = result;
}

function onRowRemark(index: number, e: any) {
  const row = rows.value[index];
  if (row) row.remark = (e && e.detail && e.detail.value) || '';
}

function onFindingsInput(e: InputEvent) {
  findings.value = e.detail.value || '';
}

function addRowPhoto(row: CheckRow) {
  photoSeq += 1;
  row.images.push(`mock://photo/${photoSeq}`);
}

function addPhoto() {
  photoSeq += 1;
  photos.value.push(`mock://photo/${photoSeq}`);
}

function previewPhoto() {
  uni.showToast({ title: '照片占位（mock，接入后走上传接口）', icon: 'none' });
}

async function onReportAbnormal(row: CheckRow) {
  if (!patrolId.value) {
    uni.showToast({ title: '请先在任务页开始巡仓后再单条上报', icon: 'none' });
    return;
  }
  try {
    await reportPatrol(patrolId.value, toRecord(row));
    uni.showToast({ title: '异常已上报', icon: 'success' });
  } catch (e) {
    uni.showToast({ title: e instanceof Error ? e.message : '上报失败', icon: 'none' });
  }
}

function toRecord(row: CheckRow): PatrolRecord {
  return { point: row.point, item: row.item, result: row.result, remark: row.remark, images: row.images.slice() };
}

async function submit() {
  if (!warehouse.value) {
    uni.showToast({ title: '请选择仓房', icon: 'none' });
    return;
  }
  if (abnormalCount.value > 0 && !findings.value.trim()) {
    uni.showToast({ title: '存在异常项，请填写异常描述', icon: 'none' });
    return;
  }
  submitting.value = true;
  try {
    const items = rows.value.map(toRecord);
    let id = patrolId.value;
    if (!id) {
      const user = currentUser();
      const created = await createPatrol({
        warehouse: warehouse.value,
        route: '移动端巡仓',
        assignee: user ? user.nickname || user.username : '移动端用户',
        scheduledAt: new Date().toISOString(),
      });
      id = created.id;
    }
    await finishPatrol(id, { findings: findings.value.trim(), items });
    uni.showToast({ title: '巡仓上报已提交', icon: 'success' });
    setTimeout(() => uni.navigateBack(), 600);
  } catch (e) {
    uni.showToast({ title: e instanceof Error ? e.message : '提交失败', icon: 'none' });
  } finally {
    submitting.value = false;
  }
}

onLoad((options) => {
  patrolId.value = (options && (options.id as string)) || '';
  warehouse.value = (options && (options.warehouse as string)) || '';
  load();
});
</script>

<template>
  <view class="page">
    <StateView :loading="loading" :error="error" @retry="load" />

    <template v-if="!loading && !error">
      <view v-if="task" class="card">
        <view class="card-head">
          <text class="card-title">{{ task.warehouse }} 巡仓任务</text>
          <text class="tag tag--info">{{ PATROL_STATUS_LABELS[task.status] || task.status }}</text>
        </view>
        <text class="muted">{{ task.route || '常规巡仓' }} · 责任人 {{ task.assignee || '—' }}</text>
      </view>

      <view class="field">
        <text class="field-label">选择仓房</text>
        <picker
          mode="selector"
          :range="warehouseNames"
          :value="warehouseIndex"
          :disabled="!!patrolId"
          @change="onWarehouseChange"
        >
          <view class="picker-box">
            <text>{{ warehouse || '请选择仓房' }}</text>
            <text class="muted">{{ patrolId ? '已锁定' : '▾' }}</text>
          </view>
        </picker>
      </view>

      <view class="section-title">检查项（共 {{ rows.length }} 项，异常 {{ abnormalCount }} 项）</view>
      <view v-for="(row, index) in rows" :key="`${row.point}-${row.item}`" class="card">
        <view class="row-between">
          <view class="grow">
            <text class="row-item">{{ row.item }}</text>
            <text class="muted">{{ row.point }}</text>
          </view>
          <view class="row toggles">
            <text
              :class="['chip', row.result === 'normal' ? 'chip--active' : '']"
              @click="setResult(row, 'normal')"
            >
              正常
            </text>
            <text
              :class="['chip', row.result === 'abnormal' ? 'chip--active' : '']"
              @click="setResult(row, 'abnormal')"
            >
              异常
            </text>
          </view>
        </view>

        <template v-if="row.result === 'abnormal'">
          <input
            class="input"
            :value="row.remark"
            placeholder="异常描述（如温度偏高、设备离线）"
            @input="onRowRemark(index, $event)"
          />
          <view class="row-between photo-row">
            <view class="row photos">
              <view v-for="(img, i) in row.images" :key="img" class="photo" @click="previewPhoto">
                <text class="photo-text">照片{{ i + 1 }}</text>
              </view>
              <view class="photo photo--add" @click="addRowPhoto(row)">
                <text class="photo-text">＋拍照</text>
              </view>
            </view>
            <text v-if="patrolId && !readOnly" class="muted" @click="onReportAbnormal(row)">上报此异常</text>
          </view>
        </template>
      </view>

      <view class="field">
        <text class="field-label">异常描述 / 巡仓小结</text>
        <textarea
          class="textarea"
          :value="findings"
          :disabled="readOnly"
          placeholder="填写巡仓发现、处理建议等"
          maxlength="300"
          @input="onFindingsInput"
        />
      </view>

      <view class="field">
        <text class="field-label">现场照片（占位）</text>
        <view class="row photos">
          <view v-for="(img, i) in photos" :key="img" class="photo" @click="previewPhoto">
            <text class="photo-text">照片{{ i + 1 }}</text>
          </view>
          <view v-if="!readOnly" class="photo photo--add" @click="addPhoto">
            <text class="photo-text">＋拍照</text>
          </view>
        </view>
      </view>

      <view
        v-if="!readOnly"
        class="btn btn--primary btn--block"
        :class="{ 'btn--disabled': submitting }"
        @click="submit"
      >
        {{ submitting ? '提交中…' : '提交巡仓上报' }}
      </view>
      <view v-else class="card">
        <text class="muted">该巡仓任务已完成，仅可查看明细。</text>
      </view>
    </template>
  </view>
</template>

<style lang="scss" scoped>
.row-item {
  font-size: 28rpx;
  color: $color-text;
  display: block;
  margin-bottom: 4rpx;
}

.toggles .chip {
  margin: 0 0 0 $space-xs;
}

.photo-row {
  margin-top: $space-xs;
}

.photos {
  flex-wrap: wrap;
}

.photo {
  width: 120rpx;
  height: 120rpx;
  border-radius: $radius-sm;
  background-color: $color-divider;
  border: 2rpx dashed $color-border;
  display: flex;
  align-items: center;
  justify-content: center;
  margin: 0 $space-xs $space-xs 0;
}

.photo--add {
  border-color: $color-primary;
}

.photo-text {
  font-size: 22rpx;
  color: $color-text-muted;
}
</style>