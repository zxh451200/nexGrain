<script setup lang="ts">
/** 我的：当前用户与角色、切换账号（mock）、关于（版本 / 工程说明）。 */
import { ref } from 'vue';
import { onShow } from '@dcloudio/uni-app';
import { clear, currentUser, isLoggedIn, logout, roleText, switchAccount } from '@/store/user';
import { BASE_URL, USE_MOCK } from '@/api/request';
import { MOCK_USERS } from '@/api/mock';
import type { UserInfo } from '@/api/types';

const APP_VERSION = '0.1.0';
const BASE = 'uni-app (Vue3 + TypeScript)';

const user = ref<UserInfo | null>(null);
const switching = ref(false);

const accounts = MOCK_USERS.map((u) => ({ username: u.username, nickname: u.nickname, roles: u.roles }));

function sync() {
  user.value = currentUser();
}

async function onSwitch(username: string) {
  if (!USE_MOCK) return;
  switching.value = true;
  try {
    await switchAccount(username, '123456');
    sync();
    uni.showToast({ title: '已切换账号', icon: 'success' });
  } catch (e) {
    uni.showToast({ title: e instanceof Error ? e.message : '切换失败', icon: 'none' });
  } finally {
    switching.value = false;
  }
}

function onLogout() {
  uni.showModal({
    title: '退出登录',
    content: '确定要退出当前账号吗？',
    success: async (res) => {
      if (!res.confirm) return;
      await logout();
      clear();
      uni.reLaunch({ url: '/pages/login/login' });
    },
  });
}

onShow(() => {
  if (!isLoggedIn()) {
    uni.reLaunch({ url: '/pages/login/login' });
    return;
  }
  sync();
});
</script>

<template>
  <view class="page">
    <view class="card">
      <view class="row">
        <image class="avatar" src="/static/logo.png" mode="aspectFit" />
        <view class="grow profile">
          <text class="card-title">{{ user ? user.nickname || user.username : '未登录' }}</text>
          <text class="muted">账号：{{ user ? user.username : '—' }}</text>
          <text class="muted">角色：{{ roleText() }}</text>
        </view>
      </view>
    </view>

    <view v-if="USE_MOCK" class="card">
      <text class="card-title">切换账号（mock 演示）</text>
      <view class="divider" />
      <view v-for="a in accounts" :key="a.username" class="row-between account" @click="onSwitch(a.username)">
        <view class="grow">
          <text class="strong">{{ a.nickname }}</text>
          <text class="muted">{{ a.username }} · {{ a.roles.join(' / ') }}</text>
        </view>
        <text :class="['tag', user && user.username === a.username ? 'tag--primary' : 'tag--neutral']">
          {{ user && user.username === a.username ? '当前' : '切换' }}
        </text>
      </view>
      <text class="muted">mock 账号默认密码为 123456。</text>
    </view>

    <view class="section-title">关于</view>
    <view class="card">
      <view class="row-between field-row">
        <text class="muted">应用名称</text>
        <text>nexGrain 粮情检测</text>
      </view>
      <view class="row-between field-row">
        <text class="muted">版本</text>
        <text>v{{ APP_VERSION }}</text>
      </view>
      <view class="row-between field-row">
        <text class="muted">技术栈</text>
        <text>{{ BASE }}</text>
      </view>
      <view class="row-between field-row">
        <text class="muted">数据源</text>
        <text>{{ USE_MOCK ? '本地 Mock（先用 mock 跑通）' : '主工程真实接口' }}</text>
      </view>
      <view class="field-row">
        <text class="muted">接口地址</text>
        <text class="break">{{ BASE_URL }}</text>
      </view>
      <view class="divider" />
      <text class="muted about-text">
        本工程是 NexAdmin（nexGrain 粮情检测）仓库下的独立小程序工程（miniapp/），不在框架清单内，
        nexadmin upgrade 不会覆盖。使用 uni-app 同时覆盖微信小程序 / H5 / App；先以 mock 数据跑通，
        再通过统一请求封装对接主工程 /api/v1。
      </text>
    </view>

    <view class="btn btn--danger btn--block" @click="onLogout">退出登录</view>
  </view>
</template>

<style lang="scss" scoped>
.avatar {
  width: 108rpx;
  height: 108rpx;
  border-radius: 50%;
  background-color: $color-divider;
  margin-inline-end: $space-md;
}

.profile {
  display: flex;
  flex-direction: column;
}

.account {
  padding: $space-sm 0;
  border-bottom: 2rpx solid $color-divider;
}

.field-row {
  padding: 10rpx 0;
}

.break {
  word-break: break-all;
  font-size: 24rpx;
  color: $color-text-secondary;
}

.about-text {
  display: block;
  line-height: 1.7;
  margin-top: $space-xs;
}
</style>