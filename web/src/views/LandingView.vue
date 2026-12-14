<script setup lang="ts">
import BaseButton from '@/components/common/BaseButton.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

// Sprint 2 has one shared arena, and the game server picks its map.
const playTarget = { name: 'arena', params: { id: 'local' } }
</script>

<template>
  <h1>{{ t('landing.title') }}</h1>
  <p>{{ t('landing.tagline') }}</p>

  <BaseButton variant="primary" size="lg" :to="playTarget">{{ t('landing.play') }}</BaseButton>
</template>
