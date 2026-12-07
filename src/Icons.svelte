<script lang="ts">
  export let name:
    | "owl"
    | "refresh"
    | "settings"
    | "plus"
    | "close"
    | "play"
    | "folder"
    | "download"
    | "lock"
    | "unlock"
    | "check"
    | "x"
    | "dot"
    | "pause"
    | "archive"
    | "alert"
    | "flask";
  export let size = 15;
</script>

{#if name === "owl"}
  <svg width={size} height={size} viewBox="0 0 18 18" fill="none" aria-hidden="true">
    <path
      d="M8.7 2.4C9.55 3.0 10.35 3.35 11.25 3.45C13.05 3.65 14.25 4.85 14.35 6.75C14.95 7.35 15.15 8.2 14.8 9.05L13.95 8.45C13.8 11.85 11.65 14.5 8.4 14.95L3.2 15.25L4.95 11.85C5.4 9.25 6.85 7.15 8.75 5.85L8.15 4.45L9.2 4.65L8.7 2.4Z"
      stroke="currentColor"
      stroke-width="1.4"
      stroke-linejoin="round"
      stroke-linecap="round"
    />
    <circle cx="12.2" cy="6.05" r="0.98" fill="currentColor" />
    <path
      d="M6.35 12.2C8.3 11.6 9.9 10.5 11.05 9.05"
      stroke="currentColor"
      stroke-width="1.32"
      stroke-linecap="round"
    />
  </svg>
{:else if name === "refresh"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M12.65 10.1A5.1 5.1 0 1 1 12.0 4.85"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
    />
    <path
      d="M12.45 2.4V5.15H9.7"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "settings"}
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true">
    <path
      d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
    <circle cx="12" cy="12" r="3" stroke="currentColor" stroke-width="2" />
  </svg>
{:else if name === "plus"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path d="M8 3.2V12.8M3.2 8H12.8" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" />
  </svg>
{:else if name === "close"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path d="M4.2 4.2L11.8 11.8M11.8 4.2L4.2 11.8" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" />
  </svg>
{:else if name === "play"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M5.2 3.5L12.4 8L5.2 12.5V3.5Z"
      stroke="currentColor"
      stroke-width="1.45"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "flask"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M6.2 2.5H9.8M6.8 2.5V6.1L3.7 11.7C3.3 12.4 3.8 13.3 4.6 13.3H11.4C12.2 13.3 12.7 12.4 12.3 11.7L9.2 6.1V2.5"
      stroke="currentColor"
      stroke-width="1.4"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "folder"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M2.4 4.4C2.4 3.74 2.94 3.2 3.6 3.2H6.3L7.6 4.6H12.4C13.06 4.6 13.6 5.14 13.6 5.8V11.6C13.6 12.26 13.06 12.8 12.4 12.8H3.6C2.94 12.8 2.4 12.26 2.4 11.6V4.4Z"
      stroke="currentColor"
      stroke-width="1.4"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "download"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M8 2.8V10.2M5.2 7.6L8 10.4L10.8 7.6M3 12.8H13"
      stroke="currentColor"
      stroke-width="1.45"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "lock"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <rect x="3.5" y="7.2" width="9" height="6.2" rx="1.6" stroke="currentColor" stroke-width="1.45" />
    <path d="M5.5 7.2V5.3A2.5 2.5 0 0 1 10.5 5.3V7.2" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" />
  </svg>
{:else if name === "unlock"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <rect x="3.5" y="7.2" width="9" height="6.2" rx="1.6" stroke="currentColor" stroke-width="1.45" />
    <path d="M5.5 7.2V5.3A2.5 2.5 0 0 1 10.3 4.4" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" />
  </svg>
{:else if name === "check"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path d="M3.6 8.3L6.6 11.2L12.5 5" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" />
  </svg>
{:else if name === "x"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path d="M4.5 4.5L11.5 11.5M11.5 4.5L4.5 11.5" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
  </svg>
{:else if name === "dot"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <circle cx="8" cy="8" r="3.2" fill="currentColor" />
  </svg>
{:else if name === "pause"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <circle cx="8" cy="8" r="3.4" stroke="currentColor" stroke-width="1.6" />
  </svg>
{:else if name === "archive"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path d="M4.5 8H11.5" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" />
  </svg>
{:else if name === "alert"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <circle cx="8" cy="8" r="5.8" stroke="currentColor" stroke-width="1.45" />
    <path d="M8 5.2V8.4M8 10.7H8.01" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" />
  </svg>
{/if}
