<template>
  <span>
    <template v-for="(block, index) in blocks" :key="index">
      <AgentCodeBlock v-if="block.type === 'code'" :code="block.code" :language="block.language"
        @copy-error="$emit('copy-error', $event)" />
      <span v-else v-html="block.html"></span>
    </template>
  </span>
</template>

<script setup>
import AgentCodeBlock from '@/instances/desktop/components/AgentCodeBlock.vue';

defineProps({ blocks: { type: Array, required: true } });
defineEmits(['copy-error']);
</script>
