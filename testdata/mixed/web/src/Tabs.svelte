<script lang="ts">
  export let on = false;
  export let half = false;
  const tab = 'px-3 py-1.5';
</script>

<div class="flex {on ? 'justify-between' : 'justify-start'}" class:w-1/2={half} class:hover:bg-slate-50={!on}
	class:border-l-4={on} class:hidden>
  <button class={`${tab} text-sm`} class:font-black={on} on:click={() => (on = !on)}>Toggle</button>
  {#if on}<span class="ml-2 animate-pulse">on</span>{:else}<span class='ml-2 text-slate-400'>off</span>{/if}
</div>

<style lang="postcss">
  div { @apply gap-1.5; }
</style>
