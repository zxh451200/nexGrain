<script setup lang="ts">
/** 登录页（mock）：账号 / 密码 / 验证码占位；成功后写入本地 token 并跳转概览。 */
import { reactive, ref } from 'vue';
import { onLoad } from '@dcloudio/uni-app';
import { login } from '@/store/user';
import { fetchCaptcha } from '@/api/auth';
import { USE_MOCK } from '@/api/request';

interface InputEvent {
  detail: { value: string };
}

const form = reactive({ username: 'keeper', password: '123456', captcha: '' });
const loading = ref(false);
const statusBarHeight = ref(0);

const MOCK_ACCOUNTS = [
  { username: 'keeper', nickname: '张保管' },
  { username: 'duty', nickname: '李值班' },
  { username: 'master', nickname: '库主任' },
];

function onUsername(e: InputEvent) {
  form.username = e.detail.value || '';
}

function onPassword(e: InputEvent) {
  form.password = e.detail.value || '';
}

function onCaptcha(e: InputEvent) {
  form.captcha = e.detail.value || '';
}

function pickAccount(username: string) {
  form.username = username;
  form.password = '123456';
}

async function onGetCaptcha() {
  try {
    await fetchCaptcha();
    uni.showToast({ title: '验证码已发送（占位）', icon: 'none' });
  } catch (e) {
    uni.showToast({ title: e instanceof Error ? e.message : '获取失败', icon: 'none' });
  }
}

async function submit() {
  if (!form.username.trim()) {
    uni.showToast({ title: '请输入账号', icon: 'none' });
    return;
  }
  if (!form.password) {
    uni.showToast({ title: '请输入密码', icon: 'none' });
    return;
  }
  loading.value = true;
  try {
    await login({ type: 'password', username: form.username.trim(), password: form.password });
    uni.showToast({ title: '登录成功', icon: 'success' });
    setTimeout(() => uni.reLaunch({ url: '/pages/index/index' }), 400);
  } catch (e) {
    uni.showToast({ title: e instanceof Error ? e.message : '登录失败', icon: 'none' });
  } finally {
    loading.value = false;
  }
}

onLoad(() => {
  const info = uni.getSystemInfoSync();
  statusBarHeight.value = (info && info.statusBarHeight) || 0;
});
</script>

<template>
  <view class="login" :style="{ paddingTop: statusBarHeight + 'px' }">
    <view class="brand">
      <image class="brand-logo" src="/static/logo.png" mode="aspectFit" />
      <text class="brand-title">nexGrain 粮情检测</text>
      <text class="brand-sub">巡仓 · 粮情 · 报警 · 审批（移动端）</text>
    </view>

    <view class="form card">
      <view class="field">
        <text class="field-label">账号</text>
        <input class="input" :value="form.username" placeholder="请输入账号" @input="onUsername" />
      </view>
      <view class="field">
        <text class="field-label">密码</text>
        <input class="input" :value="form.password" password placeholder="请输入密码" @input="onPassword" />
      </view>
      <view class="field">
        <text class="field-label">验证码（占位）</text>
        <view class="row captcha-row">
          <input class="input grow" :value="form.captcha" placeholder="图形/短信验证码" @input="onCaptcha" />
          <view class="btn btn--ghost captcha-btn" @click="onGetCaptcha">获取</view>
        </view>
      </view>

      <view class="btn btn--primary btn--block" :class="{ 'btn--disabled': loading }" @click="submit">
        {{ loading ? '登录中…' : '登录' }}
      </view>
    </view>

    <view v-if="USE_MOCK" class="card">
      <text class="muted">mock 账号（默认密码 123456）：轻点填入</text>
      <view class="row mock-accounts">
        <text v-for="a in MOCK_ACCOUNTS" :key="a.username" class="chip" @click="pickAccount(a.username)">
          {{ a.nickname }}
        </text>
      </view>
    </view>

    <text class="muted foot">登录状态保存在本地，退出可在「我的」中操作。</text>
  </view>
</template>

<style lang="scss" scoped>
.login {
  min-height: 100vh;
  box-sizing: border-box;
  padding: $space-lg $space-md;
  background-color: $color-bg;
}

.brand {
  display: flex;
  flex-direction: column;
  align-items: center;
  margin: 60rpx 0 $space-lg;
}

.brand-logo {
  width: 140rpx;
  height: 140rpx;
  margin-bottom: $space-sm;
}

.brand-title {
  font-size: 40rpx;
  font-weight: 700;
  color: $color-primary;
}

.brand-sub {
  font-size: 24rpx;
  color: $color-text-muted;
  margin-top: 8rpx;
}

.captcha-row {
  align-items: stretch;
}

.captcha-btn {
  width: 180rpx;
  margin-inline-start: $space-sm;
}

.mock-accounts {
  flex-wrap: wrap;
  margin-top: $space-sm;
}

.foot {
  display: block;
  text-align: center;
  margin-top: $space-md;
}
</style>