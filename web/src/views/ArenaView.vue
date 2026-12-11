<script setup lang="ts">
import { onMounted, onUnmounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'

import AlertBox from '@/components/common/AlertBox.vue'
import { ArenaSession, type ArenaStatus } from '@/game/arenaSession'

const { t } = useI18n()
const canvas = useTemplateRef<HTMLCanvasElement>('canvas')

// Reactive: the template shows a different part for each status.
const status = ref<ArenaStatus>('connecting')

// Deliberately NOT reactive: a plain variable. The session is an engine with
// sockets, listeners and a frame loop; Vue must never wrap or watch it.
let session: ArenaSession | null = null

onMounted(() => {
  if (canvas.value === null) {
    throw new Error('canvas not mounted')
  }
  session = new ArenaSession(canvas.value, (next) => {
    status.value = next // the only thing the engine tells Vue
  })
})

onUnmounted(() => {
  session?.close() // socket closed, keyboard off, no more frames
  session = null
})
</script>

<template>
  <h1>{{ t('arena.title') }}</h1>
  <!-- v-show, not v-if: the canvas must exist from the start, the session draws on it -->
  <canvas
    v-show="status === 'playing'"
    ref="canvas"
    class="w-[480px] [image-rendering:pixelated]"
  />
  <p v-if="status === 'connecting'">{{ t('arena.loading') }}</p>
  <AlertBox v-else-if="status === 'full'" tone="err">{{ t('arena.full') }}</AlertBox>
  <AlertBox v-else-if="status === 'lost'" tone="err">{{ t('arena.lost') }}</AlertBox>
</template>
